package store

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/pgtest"
)

var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

// saveAt stores a report of a commit that is so many days old. It has a function for each file.
func saveAt(t *testing.T, s *Store, repo, run int64, commit string, days int, files ...string) {
	t.Helper()
	commits := map[string]int{}
	for _, file := range files {
		commits[file] = 1
	}
	d := withFiles(commit, commits)
	d.Time = now.AddDate(0, 0, -days)
	save(t, s, identity.Run{RepoID: repo, Repo: string(rune('a' + repo)), ID: run, Attempt: 1}, d)
}

// commits gives the commits of a repo's history.
func commits(t *testing.T, s *Store, asked, repo int64, most int) string {
	t.Helper()
	history, err := s.History(t.Context(), asked, now, most)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, p := range history[repo] {
		all = append(all, p.Commit)
	}
	return strings.Join(all, " ")
}

func TestHistory(t *testing.T) {
	s, _ := open(t)
	saveAt(t, s, 1, 1, "too-old", 400, "a.go")
	saveAt(t, s, 1, 3, "third", 10, "a.go")
	saveAt(t, s, 1, 2, "second", 11, "a.go") // CI can finish in the wrong order
	saveAt(t, s, 1, 1, "first", 100, "a.go")
	saveAt(t, s, 2, 1, "dropped", 1, "a.go") // main was rewritten to before it
	saveAt(t, s, 2, 2, "kept", 5, "a.go", "b.go")
	saveAt(t, s, 3, 1, "alone", 5, "a.go")
	for _, c := range []struct {
		asked, repo int64
		most        int
		want        string
	}{
		{1, 1, 100, "first second third"},
		{1, 1, 3, "first second third"},
		{1, 1, 2, "first third"}, // always those two
		{AllRepos, 1, 100, "first second third"},
		{1, 2, 100, ""},
		{AllRepos, 2, 100, "kept"},
		{3, 3, 100, "alone"},
		{4, 4, 100, ""},
	} {
		if got := commits(t, s, c.asked, c.repo, c.most); got != c.want {
			t.Errorf("%+v: got %s", c, got)
		}
	}
	history, err := s.History(t.Context(), 2, now, 100)
	if err != nil {
		t.Fatal(err)
	}
	if p := history[2][0]; p.Health.Functions != 2 || p.Health.Costs[format.Complexity] != 0.5 || len(p.Linters) != 1 || !p.Time.Equal(now.AddDate(0, 0, -5)) {
		t.Errorf("got %+v", p)
	}
}

// The reports from before 0003, or from older formulas, get their numbers when the server starts.
func TestHistoryIsRecomputed(t *testing.T) {
	s, address := open(t)
	saveAt(t, s, 1, 1, "first", 10, "a.go")
	saveAt(t, s, 1, 2, "second", 5, "a.go", "b.go")
	const numbers = "SELECT concat_ws(' ', commit, functions, costs->>'complexity', linters->0->>'version') FROM reports ORDER BY commit"
	pgtest.Exec(t, address, "UPDATE reports SET computed = NULL, functions = NULL, costs = NULL, linters = NULL WHERE commit = 'first'")
	pgtest.Exec(t, address, "UPDATE reports SET computed = 0, functions = 9 WHERE commit = 'second'")
	if got := commits(t, s, 1, 1, 100); got != "second" {
		t.Errorf("without numbers: %s", got)
	}
	again, err := Open(t.Context(), address, false)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	check(t, address, numbers, "first 1 0.25 x", "second 2 0.5 x")
}

// However many are asked for, the first and the last are there, so the pages agree on the change.
func TestHistoryHasFirstAndLast(t *testing.T) {
	s, _ := open(t)
	for run := range int64(50) {
		saveAt(t, s, 1, run+1, fmt.Sprintf("c%02d", run), 200-int(run), "a.go")
	}
	for _, most := range []int{2, 5, 40, 200} {
		got := strings.Fields(commits(t, s, 1, 1, most))
		if len(got) > most || len(got) < min(most, 50)/2 || got[0] != "c00" || got[len(got)-1] != "c49" {
			t.Errorf("at most %d: %v", most, got)
		}
	}
}

func TestHistoryWithOddDates(t *testing.T) {
	s, _ := open(t)
	saveAt(t, s, 1, 1, "normal", 30, "a.go")
	saveAt(t, s, 1, 3, "future", -9999, "a.go")
	saveAt(t, s, 2, 2, "later-run", 5, "a.go")
	saveAt(t, s, 2, 1, "same-time", 5, "a.go", "b.go")
	saveAt(t, s, 2, 1, "later-run", 5, "a.go", "b.go") // refused, as it's an older run
	history, err := s.History(t.Context(), AllRepos, now, 100)
	if err != nil {
		t.Fatal(err)
	}
	if got := history[1]; len(got) != 2 || got[1].Commit != "future" || !got[1].Time.Equal(now) {
		t.Errorf("a date in the future: %+v", got)
	}
	if got := history[2]; len(got) != 1 || got[0].Commit != "later-run" || got[0].Health.Functions != 1 {
		t.Errorf("two at the same time: %+v", got)
	}
}

func TestFileHistory(t *testing.T) {
	s, _ := open(t)
	saveAt(t, s, 1, 1, "first", 30, "a.go")
	saveAt(t, s, 1, 2, "without", 20, "b.go")
	saveAt(t, s, 1, 3, "last", 10, "a.go", "b.go")
	saveAt(t, s, 2, 1, "other", 5, "a.go")
	points, err := s.FileHistory(t.Context(), File{1, "a.go"}, now, MostOfFile)
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, p := range points {
		got += fmt.Sprintf("%s: %d problems, %d lines, %d linters\n", p.Commit, len(p.Problems), p.Lines, len(p.Linters))
	}
	if want := "first: 1 problems, 90 lines, 1 linters\nlast: 1 problems, 90 lines, 1 linters\n"; got != want {
		t.Errorf("got %s", got)
	}
	if points, err := s.FileHistory(t.Context(), File{1, `"nope`}, now, MostOfFile); err != nil || len(points) != 0 {
		t.Errorf("%v %v", points, err)
	}
}

// A file that is new has all of its reports, also when the repo has many older ones.
func TestFileHistoryOfNewFile(t *testing.T) {
	s, _ := open(t)
	for run := range 80 {
		files := []string{"a.go"}
		if run >= 70 {
			files = append(files, "new.go")
		}
		saveAt(t, s, 1, int64(run+1), fmt.Sprint("commit", run), 300-3*run, files...)
	}
	saveAt(t, s, 2, 1, "x", 1, "a.go")
	for file, want := range map[string]string{"new.go": "10 from commit70", "a.go": "60 from commit0"} {
		points, err := s.FileHistory(t.Context(), File{1, file}, now, MostOfFile)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%d from %s", len(points), points[0].Commit); got != want {
			t.Errorf("%s: %s, want %s", file, got, want)
		}
	}
}

// A long file can have a problem and no functions.
func TestFileHistoryWithoutFunctions(t *testing.T) {
	s, _ := open(t)
	d := withFiles("first", map[string]int{"a.go": 1})
	d.Time = now
	d.Report.Problems = append(d.Report.Problems, format.Problem{Rule: format.FileLength, Value: 1200, Limit: 1000, Places: []format.Place{{File: "table.go", LastLine: 1200}}})
	save(t, s, identity.Run{RepoID: 1, Repo: "a", ID: 1, Attempt: 1}, d)
	points, err := s.FileHistory(t.Context(), File{1, "table.go"}, now, MostOfFile)
	if got := fmt.Sprintf("%d %v", len(points), err); got != "1 <nil>" {
		t.Fatal(got)
	}
	if got := points[0].Lines; got != 1200 {
		t.Errorf("%d lines", got)
	}
}

func TestMonths(t *testing.T) {
	s, _ := open(t) // now is 2026-12-28
	saveAt(t, s, 1, 1, "too-old", 400, "old.go")
	saveAt(t, s, 1, 2, "first", 70, "oct-a.go")
	saveAt(t, s, 1, 3, "middle", 65, "oct-b.go")
	saveAt(t, s, 1, 4, "october", 60, "oct-c.go")
	saveAt(t, s, 1, 5, "earlier", 10, "dec-a.go")
	saveAt(t, s, 1, 6, "december", 1, "dec-b.go", "dec-c.go")
	saveAt(t, s, 2, 7, "alone", 1, "a.go")
	for repo, want := range map[int64]string{
		1: "2026-10-19 [oct-a.go] 2026-10-29 [oct-c.go] 2026-12-27 [dec-b.go dec-c.go] ",
		2: "2026-12-27 [a.go] ", 3: "",
	} {
		months, err := s.Months(t.Context(), repo, now)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, m := range months {
			var files []string
			for _, p := range m.Problems {
				files = append(files, p.Places[0].File)
			}
			slices.Sort(files)
			got += fmt.Sprintf("%s %v ", m.Time.UTC().Format(time.DateOnly), files)
		}
		if got != want {
			t.Errorf("repo %d: got %s", repo, got)
		}
	}
}
