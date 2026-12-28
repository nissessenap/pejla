package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/NissesSenap/pejla/internal/format"
)

// savePeople replaces the names from the report before.
func savePeople(ctx context.Context, tx pgx.Tx, repo int64, people []format.People) error {
	if _, err := tx.Exec(ctx, "DELETE FROM people WHERE repo_id = $1", repo); err != nil {
		return err
	}
	var rows [][]any
	for _, p := range people {
		for name, commits := range p.Commits {
			rows = append(rows, []any{repo, p.File, name, commits})
		}
	}
	_, err := tx.CopyFrom(ctx, pgx.Identifier{"people"}, []string{"repo_id", "file", "name", "commits"}, pgx.CopyFromRows(rows))
	return err
}

// People gives how many commits each person made to each file, from the latest report. It is empty if that had no names.
func (s *Store) People(ctx context.Context, repo int64) (map[string]map[string]int, error) {
	rows, err := s.db.Query(ctx, "SELECT file, name, commits FROM people WHERE repo_id = $1", repo)
	if err != nil {
		return nil, err
	}
	people := map[string]map[string]int{}
	var file, name string
	var commits int
	_, err = pgx.ForEachRow(rows, []any{&file, &name, &commits}, func() error {
		if people[file] == nil {
			people[file] = map[string]int{}
		}
		people[file][name] = commits
		return nil
	})
	return people, err
}
