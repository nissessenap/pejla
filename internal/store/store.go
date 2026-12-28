// Package store keeps the reports in Postgres.
package store

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
)

type Store struct{ db *pgxpool.Pool }

// Open also makes the tables, or changes those from an older version.
func Open(ctx context.Context, address string) (*Store, error) {
	db, err := pgxpool.New(ctx, address)
	if err != nil {
		return nil, fmt.Errorf("the address of the database: %w", err)
	}
	if err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return migrate(ctx, tx) }); err != nil {
		db.Close()
		return nil, fmt.Errorf("preparing the database: %w", err)
	}
	s := &Store{db}
	if err := errors.Join(s.recompute(ctx), s.recomputeReports(ctx)); err != nil {
		db.Close()
		return nil, fmt.Errorf("working out the scores again: %w", err)
	}
	return s, nil
}

// CheckLocal gives an error if the database has repos from the other kind of server: one that believes what is sent (local), or
// one that takes only what GitHub has signed. The first gives repos IDs below zero.
func (s *Store) CheckLocal(ctx context.Context, local bool) error {
	var other bool
	if err := s.db.QueryRow(ctx, "SELECT EXISTS (SELECT FROM repos WHERE (id < 0) <> $1)", local).Scan(&other); err != nil {
		return err
	}
	if other && local {
		return errors.New("the database has reports from a real server. Give pejla serve --local one of its own")
	}
	if other {
		return errors.New("the database has reports that pejla serve --local took without checking them. Give this server one of its own")
	}
	return nil
}

func (s *Store) Close() { s.db.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.db.Ping(ctx) }

// migrations are numbered from 1 in the order of their names. One that has been released must never change.
//
//go:embed migrations/*.sql
var migrations embed.FS

func migrate(ctx context.Context, tx pgx.Tx) error {
	// Another server that starts at the same time waits here.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(7065746)"); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS migrations (number int PRIMARY KEY)"); err != nil {
		return err
	}
	var done int
	if err := tx.QueryRow(ctx, "SELECT coalesce(max(number), 0) FROM migrations").Scan(&done); err != nil {
		return err
	}
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	if done > len(files) {
		return errors.New("a newer pejla has changed it. Update the server")
	}
	for i, file := range files[done:] {
		if err := apply(ctx, tx, done+i+1, file.Name()); err != nil {
			return fmt.Errorf("%s: %w", file.Name(), err)
		}
	}
	return nil
}

func apply(ctx context.Context, tx pgx.Tx, number int, name string) error {
	sql, err := migrations.ReadFile("migrations/" + name)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, string(sql)); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO migrations VALUES ($1)", number)
	return err
}

// saveTimeout is so that a database that hangs doesn't hold on to requests.
const saveTimeout = 30 * time.Second

// Save stores the report completely or not at all. If the commit has one already, it is replaced, but not by an older run.
// Then stored is false.
func (s *Store) Save(ctx context.Context, run *identity.Run, document *format.Document) (stored bool, err error) {
	text, err := json.Marshal(document)
	if err != nil {
		return false, err
	}
	ctx, stop := context.WithTimeout(ctx, saveTimeout)
	defer stop()
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// This also locks the row, so that there is only one report at a time for each repo.
		if _, err := tx.Exec(ctx, "INSERT INTO repos (id) VALUES ($1) ON CONFLICT (id) DO UPDATE SET id = excluded.id", run.RepoID); err != nil {
			return err
		}
		done, err := tx.Exec(ctx, `
			INSERT INTO reports (repo_id, commit, run_id, run_attempt, time, document) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (repo_id, commit) DO UPDATE
			SET run_id = excluded.run_id, run_attempt = excluded.run_attempt, time = excluded.time, document = excluded.document
			WHERE (reports.run_id, reports.run_attempt) <= (excluded.run_id, excluded.run_attempt)`,
			run.RepoID, document.Commit, run.ID, run.Attempt, document.Time, text)
		if err != nil {
			return err
		}
		if stored = done.RowsAffected() > 0; stored {
			if err := summarize(ctx, tx, run.RepoID, document); err != nil {
				return err
			}
		}
		return showLatest(ctx, tx, run, document)
	})
	return stored && err == nil, err
}

// showLatest updates what the pages show, unless a later run has already sent.
func showLatest(ctx context.Context, tx pgx.Tx, run *identity.Run, document *format.Document) error {
	var later bool
	err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM reports WHERE repo_id = $1 AND (run_id, run_attempt) > ($2, $3))",
		run.RepoID, run.ID, run.Attempt).Scan(&later)
	if err != nil || later {
		return err
	}
	// A repo that was renamed or removed can have had the name before.
	if _, err := tx.Exec(ctx, "UPDATE repos SET name = NULL WHERE name = $2 AND id <> $1", run.RepoID, run.Repo); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE repos SET name = $2 WHERE id = $1", run.RepoID, run.Repo); err != nil {
		return err
	}
	return compute(ctx, tx, run.RepoID, document)
}
