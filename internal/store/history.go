package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/score"
)

// summarize stores what the trends show about one report.
func summarize(ctx context.Context, tx pgx.Tx, repo int64, document *format.Document) error {
	health := score.Of(document.Report)
	_, err := tx.Exec(ctx, "UPDATE reports SET computed = $3, functions = $4, costs = $5, linters = $6 WHERE repo_id = $1 AND commit = $2",
		repo, document.Commit, score.Version, health.Functions, health.Costs, document.Report.Linters)
	return err
}

// recomputeReports is for reports where that comes from an older version of the formulas. Each is done by itself, so that
// a server that is stopped halfway goes on from there.
func (s *Store) recomputeReports(ctx context.Context) error {
	rows, err := s.db.Query(ctx, "SELECT repo_id, commit FROM reports WHERE computed IS DISTINCT FROM $1", score.Version)
	if err != nil {
		return err
	}
	reports, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (r identity.Run, err error) {
		return r, row.Scan(&r.RepoID, &r.Commit)
	})
	if err != nil {
		return err
	}
	for _, r := range reports {
		err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
			var document format.Document
			err := tx.QueryRow(ctx, "SELECT document FROM reports WHERE repo_id = $1 AND commit = $2 FOR UPDATE", r.RepoID, r.Commit).Scan(&document)
			if errors.Is(err, pgx.ErrNoRows) { // someone has removed it
				return nil
			}
			if err != nil {
				return err
			}
			return summarize(ctx, tx, r.RepoID, &document)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// Point is one report in a trend.
type Point struct {
	Commit  string
	Time    time.Time // of the commit
	Health  score.Health
	Linters []format.Linter
}

// AllRepos is for History.
const AllRepos int64 = 0

// History gives the reports of a repo, or of all, with the oldest first. They are from the same 12 months as the commits that
// are counted. Reports of commits that are later than the latest report's are left out, as main no longer has those. A date in the
// future counts as now. At most so many as most are given, and at least 2: always the first and the last. The time between them is
// split into equal parts, and each has only its last report.
func (s *Store) History(ctx context.Context, repo int64, now time.Time, most int) (map[int64][]Point, error) {
	since, err := time.Parse(format.Month, score.Since(now))
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `
		WITH shown AS (
			SELECT repo_id, commit, run_id, run_attempt, least(r.time, $4) AS time, r.functions, r.costs, linters
			FROM reports r JOIN repos ON id = repo_id
			WHERE r.computed IS NOT NULL AND r.time >= $1 AND r.time <= repos.time AND ($2::bigint = 0 OR repo_id = $2)
		), placed AS (
			SELECT *, extract(epoch FROM time - min(time) OVER w) AS after, extract(epoch FROM max(time) OVER w - min(time) OVER w) AS whole
			FROM shown WINDOW w AS (PARTITION BY repo_id)
		), split AS (
			SELECT *, CASE WHEN after = 0 THEN 0 ELSE 1 + floor(after * ($3::int - 2) / whole) END AS part FROM placed
		)
		SELECT DISTINCT ON (repo_id, part) repo_id, commit, time, functions, costs, linters
		FROM split ORDER BY repo_id, part, time DESC, run_id DESC, run_attempt DESC`, since, repo, most, now)
	if err != nil {
		return nil, err
	}
	history := map[int64][]Point{}
	var id int64
	var p Point
	_, err = pgx.ForEachRow(rows, []any{&id, &p.Commit, &p.Time, &p.Health.Functions, &p.Health.Costs, &p.Linters}, func() error {
		history[id] = append(history[id], p)
		p = Point{} // so that the next one gets a map of its own
		return nil
	})
	return history, err
}

// FilePoint is a file in one report.
type FilePoint struct {
	Commit   string
	Time     time.Time // of the commit
	Linters  []format.Linter
	Lines    int              // to the end of the last function or problem
	Problems []format.Problem // that have a place in the file
}

// mostOfFile is fewer reports than for a repo, as all of each must be read.
const mostOfFile = 60

// FileHistory gives one file in the reports that History gives, without those that don't have it. A file that was renamed is
// a new one.
func (s *Store) FileHistory(ctx context.Context, repo int64, file string, now time.Time) ([]FilePoint, error) {
	history, err := s.History(ctx, repo, now, mostOfFile)
	if err != nil {
		return nil, err
	}
	var commits []string
	for _, p := range history[repo] {
		commits = append(commits, p.Commit)
	}
	rows, err := s.db.Query(ctx, `
		SELECT commit, jsonb_path_query_array(document, '$.report.problems[*] ? (@.places[*].file == $file)', name),
			greatest(0,
				(SELECT max(line::bigint) FROM jsonb_path_query(document, '$.report.functions[*] ? (@.file == $file).last_line', name) line),
				(SELECT max(line::bigint) FROM jsonb_path_query(document, '$.report.problems[*].places[*] ? (@.file == $file).last_line', name) line))
		FROM reports, jsonb_build_object('file', $3::text) name WHERE repo_id = $1 AND commit = ANY($2)`, repo, commits, file)
	if err != nil {
		return nil, err
	}
	found := map[string]FilePoint{}
	var p FilePoint
	if _, err := pgx.ForEachRow(rows, []any{&p.Commit, &p.Problems, &p.Lines}, func() error {
		found[p.Commit] = p
		p = FilePoint{} // so that the next one gets problems of its own
		return nil
	}); err != nil {
		return nil, err
	}
	var points []FilePoint
	for _, h := range history[repo] {
		if p := found[h.Commit]; p.Lines > 0 {
			p.Time, p.Linters = h.Time, h.Linters
			points = append(points, p)
		}
	}
	return points, nil
}
