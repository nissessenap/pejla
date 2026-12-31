package store

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/pgtest"
)

// withFiles gives a report where each file has a function that is just at the limit, and so many commits this month.
func withFiles(commit string, commits map[string]int) *format.Document {
	d := sent(commit, "x")
	for file, n := range commits {
		d.Report.Functions = append(d.Report.Functions, format.Function{File: file, LastLine: 90, Values: map[string]int{format.Complexity: 9}})
		d.Report.Problems = append(d.Report.Problems, format.Problem{Rule: format.Complexity, Value: 9, Limit: 9, Places: []format.Place{{File: file}}})
		if n > 0 {
			d.Churn = append(d.Churn, format.Churn{File: file, Commits: map[string]int{time.Now().UTC().Format(format.Month): n, "2001-01": 1000}})
		}
	}
	return d
}

func list(t *testing.T, s *Store, now time.Time) string {
	t.Helper()
	repos, err := s.Repos(t.Context(), now)
	if err != nil {
		t.Fatal(err)
	}
	text := ""
	for _, r := range repos {
		score, _ := r.Health.Total()
		text += fmt.Sprintf("%d %q %s %d %.1f %v\n", r.ID, r.Name, r.Time.UTC().Format(time.DateOnly), r.Health.Functions, score, r.Start)
	}
	return text
}

func TestFind(t *testing.T) {
	s, _ := open(t)
	save(t, s, identity.Run{RepoID: 1, Repo: "acme/Shop", ID: 1, Attempt: 1}, sent("a", "x"))
	save(t, s, identity.Run{RepoID: 2, Repo: "acme/shop", ID: 1, Attempt: 1}, sent("a", "x"))
	save(t, s, identity.Run{RepoID: 3, Repo: "acme/moved", ID: 1, Attempt: 1}, sent("a", "x"))
	save(t, s, identity.Run{RepoID: 4, Repo: "acme/moved", ID: 1, Attempt: 1}, sent("a", "x")) // takes the name
	for name, want := range map[string]int64{"acme/Shop": 1, "acme/shop": 2, "ACME/SHOP": 1, "Acme/Moved": 4} {
		if got, err := s.Find(t.Context(), name); err != nil || got != want {
			t.Errorf("%s: %d %v", name, got, err)
		}
	}
	for _, name := range []string{"", "acme", "acme/%"} {
		if got, err := s.Find(t.Context(), name); !errors.Is(err, ErrNoRepo) {
			t.Errorf("%q: %d %v", name, got, err)
		}
	}
}

func TestRepos(t *testing.T) {
	s, address := open(t)
	if got := list(t, s, time.Now()); got != "" {
		t.Errorf("no repos, but got %s", got)
	}
	save(t, s, identity.Run{RepoID: 1, Repo: "acme/quiet", ID: 1, Attempt: 1}, withFiles("a", map[string]int{"a.go": 0}))
	save(t, s, identity.Run{RepoID: 2, Repo: "acme/healthy", ID: 1, Attempt: 1}, sent("a", "x"))
	save(t, s, identity.Run{RepoID: 3, Repo: "acme/some", ID: 1, Attempt: 1}, withFiles("a", map[string]int{"a.go": 3, "b.go": 0}))
	save(t, s, identity.Run{RepoID: 4, Repo: "acme/busy", ID: 2, Attempt: 1}, withFiles("b", map[string]int{"a.go": 1, "b.go": 4, "c.go": 2, "d.go": 3, "d_test.go": 9}))
	save(t, s, identity.Run{RepoID: 4, Repo: "acme/busy", ID: 1, Attempt: 1}, withFiles("a", map[string]int{"old.go": 99})) // an older run
	const want = `4 "acme/busy" 2026-12-27 4 5.0 [b.go d.go c.go]
3 "acme/some" 2026-12-27 2 5.0 [a.go]
2 "acme/healthy" 2026-12-27 0 10.0 []
1 "acme/quiet" 2026-12-27 1 5.0 []
`
	if got := list(t, s, time.Now()); got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
	if got := list(t, s, time.Now().AddDate(2, 0, 0)); strings.Count(got, "[]") != 4 {
		t.Errorf("after two years without a commit:\n%s", got)
	}

	// A newer version of the formulas works out the same numbers from the reports.
	pgtest.Exec(t, address, "UPDATE repos SET computed = 0, functions = 0, costs = '{}', time = now()")
	pgtest.Exec(t, address, "UPDATE repos SET computed = NULL, functions = NULL, costs = NULL, time = NULL WHERE id = 4") // from before 0002
	pgtest.Exec(t, address, "DELETE FROM files")
	again, err := Open(t.Context(), address, false)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if got := list(t, again, time.Now()); got != want {
		t.Errorf("worked out again:\n%swant\n%s", got, want)
	}
}

// Only the latest report counts, and the attempt says which one that is when the run is the same.
func TestReposAfterNewReport(t *testing.T) {
	s, address := open(t)
	save(t, s, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 1, Attempt: 1}, withFiles("a", map[string]int{"a.go": 3, "gone.go": 9}))
	save(t, s, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 2, Attempt: 2}, withFiles("c", map[string]int{"b.go": 1, "a.go": 1, "c.go": 1, "d.go": 1}))
	save(t, s, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 2, Attempt: 1}, withFiles("b", map[string]int{"wrong.go": 9}))
	const want = "1 \"acme/shop\" 2026-12-27 4 5.0 [a.go b.go c.go]\n" // by name, as the rest is equal
	if got := list(t, s, time.Now()); got != want {
		t.Errorf("got  %swant %s", got, want)
	}
	if _, document, err := s.Latest(t.Context(), 1); err != nil || document.Commit != "c" {
		t.Errorf("latest: %+v %v", document, err)
	}

	month := time.Now().UTC() // the last one where commits from now count
	if got := list(t, s, time.Date(month.Year(), month.Month()+11, 1, 0, 0, 0, 0, time.UTC)); got != want {
		t.Errorf("11 months later: %s", got)
	}
	if got := list(t, s, time.Date(month.Year(), month.Month()+12, 1, 0, 0, 0, 0, time.UTC)); !strings.Contains(got, "[]") {
		t.Errorf("a year later: %s", got)
	}

	pgtest.Exec(t, address, "INSERT INTO repos (id) VALUES (2)") // without reports
	again, err := Open(t.Context(), address, false)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if got := list(t, again, time.Now()); got != want {
		t.Errorf("with a repo that has no reports: %s", got)
	}
}

func TestLatest(t *testing.T) {
	s, _ := open(t)
	save(t, s, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 2, Attempt: 1}, sent("new", "x"))
	save(t, s, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 1, Attempt: 1}, sent("old", "x"))
	name, document, err := s.Latest(t.Context(), 1)
	if err != nil || name != "acme/shop" || document.Commit != "new" {
		t.Errorf("%s %+v %v", name, document, err)
	}
	if _, _, err := s.Latest(t.Context(), 2); !errors.Is(err, ErrNoRepo) {
		t.Errorf("a repo that is not there: %v", err)
	}
}
