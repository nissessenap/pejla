package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/score"
)

// compute stores what the first page shows about a repo.
func compute(ctx context.Context, tx pgx.Tx, repo int64, document *format.Document) error {
	health := score.Of(document.Report)
	if _, err := tx.Exec(ctx, "UPDATE repos SET computed = $2, time = $3, functions = $4, costs = $5, limits = $6 WHERE id = $1",
		repo, score.Version, document.Time, health.Functions, health.Costs, document.Report.Limits); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM files WHERE repo_id = $1", repo); err != nil {
		return err
	}
	commits := map[string]map[string]int{}
	for _, c := range document.Churn {
		commits[c.File] = c.Commits
	}
	files := score.ToFix(document, time.Now())
	_, err := tx.CopyFrom(ctx, pgx.Identifier{"files"}, []string{"repo_id", "name", "cost", "commits"},
		pgx.CopyFromSlice(len(files), func(i int) ([]any, error) {
			byMonth := commits[files[i].Name]
			if byMonth == nil {
				byMonth = map[string]int{}
			}
			return []any{repo, files[i].Name, files[i].Cost, byMonth}, nil
		}))
	return err
}

// recompute is for repos where that comes from an older version of the formulas.
func (s *Store) recompute(ctx context.Context) error {
	rows, err := s.db.Query(ctx, "SELECT id FROM repos WHERE computed IS DISTINCT FROM $1", score.Version)
	if err != nil {
		return err
	}
	repos, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, repo := range repos {
		err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SELECT FROM repos WHERE id = $1 FOR UPDATE", repo); err != nil {
				return err
			}
			document, err := latest(ctx, tx, repo)
			if errors.Is(err, pgx.ErrNoRows) { // someone is removing it
				return nil
			}
			if err != nil {
				return err
			}
			return compute(ctx, tx, repo, document)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func latest(ctx context.Context, db querier, repo int64) (*format.Document, error) {
	var document format.Document
	err := db.QueryRow(ctx, "SELECT document FROM reports WHERE repo_id = $1 ORDER BY run_id DESC, run_attempt DESC LIMIT 1", repo).Scan(&document)
	return &document, err
}

// Repo is one line on the first page.
type Repo struct {
	ID     int64
	Name   string // empty if another repo has it now
	Commit string
	Time   time.Time
	Health score.Health
	Limits []format.Limit // those that were used
	Start  []string       // the files to start with, at most three
}

// Repos gives all of them, and first those where bad code changes most.
func (s *Store) Repos(ctx context.Context, now time.Time) ([]Repo, error) {
	rows, err := s.db.Query(ctx, `
		WITH weighted AS (
			SELECT repo_id, name, cost, cost * (SELECT coalesce(sum(value::bigint), 0) FROM jsonb_each_text(commits) WHERE key >= $1) AS weight
			FROM files
		), ranked AS (
			SELECT *, row_number() OVER (PARTITION BY repo_id ORDER BY weight DESC, cost DESC, name) AS place FROM weighted WHERE weight > 0
		), summed AS (
			SELECT repo_id, sum(weight) AS weight, array_agg(name ORDER BY place) FILTER (WHERE place <= 3) AS start FROM ranked GROUP BY repo_id
		)
		SELECT id, coalesce(name, ''), (SELECT commit FROM reports WHERE repo_id = id ORDER BY run_id DESC, run_attempt DESC LIMIT 1), time, functions, costs, limits, coalesce(start, '{}')
		FROM repos LEFT JOIN summed ON repo_id = id
		WHERE computed IS NOT NULL -- as when an older server took the first report
		ORDER BY coalesce(weight, 0) DESC, name, id`, score.Since(now))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Repo, error) {
		var r Repo
		err := row.Scan(&r.ID, &r.Name, &r.Commit, &r.Time, &r.Health.Functions, &r.Health.Costs, &r.Limits, &r.Start)
		return r, err
	})
}

// Find gives the ID of the repo that has the name now. As on GitHub, it makes no difference if letters are large or small. Repos
// from --local can differ in only that, and then the one that is written the same comes first.
func (s *Store) Find(ctx context.Context, name string) (int64, error) {
	var id int64
	err := s.db.QueryRow(ctx, "SELECT id FROM repos WHERE lower(name) = lower($1) AND computed IS NOT NULL ORDER BY name = $1 DESC, id LIMIT 1", name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNoRepo
	}
	return id, err
}

// ErrNoRepo is for one that has not sent anything.
var ErrNoRepo = errors.New("there is no such repo")

// Latest gives a repo's name and its latest report.
func (s *Store) Latest(ctx context.Context, repo int64) (name string, document *format.Document, err error) {
	// Both in one transaction, so that they belong together.
	err = pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, "SELECT coalesce(name, '') FROM repos WHERE id = $1", repo).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoRepo
		}
		if err != nil {
			return err
		}
		document, err = latest(ctx, tx, repo)
		return err
	})
	return name, document, err
}
