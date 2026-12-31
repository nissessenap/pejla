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
	_, err := tx.Exec(ctx, "UPDATE reports SET computed = $3, functions = $4, costs = $5, linters = $6, limits = $7 WHERE repo_id = $1 AND commit = $2",
		repo, document.Commit, score.Version, health.Functions, health.Costs, document.Report.Linters, document.Report.Limits)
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
	Limits  []format.Limit // those that were used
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
	return s.between(ctx, repo, span{since, now}, most)
}

type span struct{ since, now time.Time }

// between is History from another time.
func (s *Store) between(ctx context.Context, repo int64, during span, most int) (map[int64][]Point, error) {
	rows, err := s.db.Query(ctx, `
		WITH shown AS (
			SELECT repo_id, commit, run_id, run_attempt, least(r.time, $4) AS time, r.functions, r.costs, linters, r.limits
			FROM reports r JOIN repos ON id = repo_id
			WHERE r.computed IS NOT NULL AND r.time >= $1 AND r.time <= repos.time AND ($2::bigint = 0 OR repo_id = $2)
		), placed AS (
			SELECT *, extract(epoch FROM time - min(time) OVER w) AS after, extract(epoch FROM max(time) OVER w - min(time) OVER w) AS whole
			FROM shown WINDOW w AS (PARTITION BY repo_id)
		), split AS (
			SELECT *, CASE WHEN after = 0 THEN 0 ELSE 1 + floor(after * ($3::int - 2) / whole) END AS part FROM placed
		)
		SELECT DISTINCT ON (repo_id, part) repo_id, commit, time, functions, costs, linters, limits
		FROM split ORDER BY repo_id, part, time DESC, run_id DESC, run_attempt DESC`, during.since, repo, most, during.now)
	if err != nil {
		return nil, err
	}
	history := map[int64][]Point{}
	var id int64
	var p Point
	_, err = pgx.ForEachRow(rows, []any{&id, &p.Commit, &p.Time, &p.Health.Functions, &p.Health.Costs, &p.Linters, &p.Limits}, func() error {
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
	Limits   []format.Limit
	Lines    int              // to the end of the last function or problem
	Problems []format.Problem // that have a place in the file
}

// MostOfFile is fewer reports than for a repo, as all of each must be read.
const MostOfFile = 60

// All is more reports than a repo has, for History.
const All = 1 << 30

// File is one file in a repo.
type File struct {
	Repo int64
	Name string
}

// FileHistory gives one file in the reports that History gives from the first one that has it. Those without it are left out.
// A file that was renamed is a new one. At most so many as most are read, and never more than MostOfFile.
func (s *Store) FileHistory(ctx context.Context, file File, now time.Time, most int) ([]FilePoint, error) {
	history, err := s.History(ctx, file.Repo, now, All)
	if err != nil {
		return nil, err
	}
	start, err := s.firstWith(ctx, file.Repo, file.Name, history[file.Repo])
	if err != nil || start == nil {
		return nil, err
	}
	history, err = s.between(ctx, file.Repo, span{start.Time, now}, min(most, MostOfFile))
	if err != nil {
		return nil, err
	}
	found, err := s.fileIn(ctx, file.Repo, file.Name, history[file.Repo])
	if err != nil {
		return nil, err
	}
	var points []FilePoint
	for _, h := range history[file.Repo] {
		if p := found[h.Commit]; p.Lines > 0 {
			p.Time, p.Linters, p.Limits = h.Time, h.Linters, h.Limits
			points = append(points, p)
		}
	}
	return points, nil
}

// fileIn gives the lines and problems of a file for each commit. Without the file, both are empty.
func (s *Store) fileIn(ctx context.Context, repo int64, file string, history []Point) (map[string]FilePoint, error) {
	var commits []string
	for _, p := range history {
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
	_, err = pgx.ForEachRow(rows, []any{&p.Commit, &p.Problems, &p.Lines}, func() error {
		found[p.Commit] = p
		p = FilePoint{} // so that the next one gets problems of its own
		return nil
	})
	return found, err
}

// firstWith gives the first report that has the file, or nil if the last one doesn't. It halves what is left each time, as
// reading them all is slow. If the file was gone for a while, it can give the first one after that.
func (s *Store) firstWith(ctx context.Context, repo int64, file string, history []Point) (*Point, error) {
	if len(history) == 0 {
		return nil, nil
	}
	without, with := -1, len(history) // the last one found without the file, and the first one with it
	for next := len(history) - 1; without+1 < with; next = (without + with) / 2 {
		found, err := s.hasFile(ctx, repo, history[next].Commit, file)
		if err != nil {
			return nil, err
		}
		if found {
			with = next
		} else {
			without = next
		}
	}
	if with == len(history) {
		return nil, nil
	}
	return &history[with], nil
}

func (s *Store) hasFile(ctx context.Context, repo int64, commit, file string) (found bool, err error) {
	err = s.db.QueryRow(ctx, `
		SELECT jsonb_path_exists(document, '$.report.functions[*].file ? (@ == $file)', name)
			OR jsonb_path_exists(document, '$.report.problems[*].places[*].file ? (@ == $file)', name)
		FROM reports, jsonb_build_object('file', $3::text) name WHERE repo_id = $1 AND commit = $2`, repo, commit, file).Scan(&found)
	return found, err
}

// Month is a report with its problems.
type Month struct {
	Time     time.Time // of the commit
	Problems []format.Problem
}

// Months gives the last report from each of the months that History has, and before them the first report of all, to compare
// with. That one is left out if it is also the last from its month.
func (s *Store) Months(ctx context.Context, repo int64, now time.Time) ([]Month, error) {
	history, err := s.History(ctx, repo, now, All)
	if err != nil {
		return nil, err
	}
	var commits []string
	reports := history[repo]
	for i, p := range reports {
		lastOfMonth := i == len(reports)-1 || monthOf(p) != monthOf(reports[i+1])
		if i == 0 || lastOfMonth {
			commits = append(commits, p.Commit)
		}
	}
	rows, err := s.db.Query(ctx, `
		SELECT least(time, $3), document->'report'->'problems' FROM reports
		WHERE repo_id = $1 AND commit = ANY($2) ORDER BY array_position($2, commit)`, repo, commits, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Month, error) {
		var m Month
		err := row.Scan(&m.Time, &m.Problems)
		return m, err
	})
}

func monthOf(p Point) string { return p.Time.UTC().Format(format.Month) }
