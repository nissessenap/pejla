package store

import (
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
func commits(t *testing.T, s *Store, asked, repo int64, parts int) string {
	t.Helper()
	history, err := s.History(t.Context(), asked, now, parts)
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
		parts       int
		want        string
	}{
		{1, 1, 100, "first second third"},
		{1, 1, 2, "second third"}, // the last has a part of its own
		{AllRepos, 1, 100, "first second third"},
		{1, 2, 100, ""},
		{AllRepos, 2, 100, "kept"},
		{3, 3, 100, "alone"},
		{4, 4, 100, ""},
	} {
		if got := commits(t, s, c.asked, c.repo, c.parts); got != c.want {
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
	again, err := Open(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	check(t, address, numbers, "first 1 0.25 x", "second 2 0.5 x")
}
