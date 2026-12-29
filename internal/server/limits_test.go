package server

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/store"
)

func TestOwnLimitsOf(t *testing.T) {
	got := fmt.Sprint(ownLimitsOf([]format.Limit{
		{Rule: format.Length, Language: "Go", Value: 100, Default: 80}, {Rule: format.Conditional, Language: "Go", Value: 4, Default: 3},
		{Rule: format.Length, Language: "Python", Value: 100, Default: 70}, {Rule: format.Length, Language: "Scala", Value: 100, Default: 70},
		{Rule: format.Length, Language: "TypeScript", Value: 100, Default: 70}, {Rule: format.Copy, Value: 20, Default: 10},
		{Rule: format.Arguments, Language: "Go", Value: 5, Default: 5}, {Rule: format.Arguments, Language: "Python", Value: 5, Default: 4},
		{Rule: format.Nesting, Language: "Go", Value: 5, Default: 4}, {Rule: format.Nesting, Language: "Python", Value: 6, Default: 4}, {Rule: format.Similar, Value: 75, Default: 75},
	}))
	if want := "[{length 100 80 in Go and 70 in Python, Scala and TypeScript} {conditional 4 3 in Go} {copy 20 10} {arguments 5 4 in Python} {nesting 5 4 in Go} {nesting 6 4 in Python}]"; got != want {
		t.Errorf("got %s", got)
	}
	if got := ownLimitsOf(nil); got != nil {
		t.Errorf("got %v from nothing", got)
	}
}

func TestOwnLimitsOnPages(t *testing.T) {
	f := newFixture(t)
	send := func(repo int64, name, commit string, at time.Time, fileLength, copied int) {
		t.Helper()
		report := format.NewReport()
		report.Functions = []format.Function{{File: "a.go", Name: "a", FirstLine: 1, LastLine: 2}}
		report.Limits = []format.Limit{{Rule: format.FileLength, Language: "Go", Value: fileLength, Default: 1000}, {Rule: format.Copy, Value: copied, Default: 10}}
		document := &format.Document{Commit: commit + "23456789012345678901234567890123456789", Time: at, Report: report}
		if _, err := f.store.Save(t.Context(), &identity.Run{RepoID: repo, Repo: name, ID: at.Unix(), Attempt: 1}, document); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	send(1, "acme/own", "01", now.Add(-time.Hour), 1000, 10)
	send(1, "acme/own", "02", now, 1200, 20)
	send(2, "acme/back", "01", now.Add(-time.Hour), 1000, 20)
	send(2, "acme/back", "02", now, 1000, 10)
	send(3, "acme/plain", "01", now.Add(-time.Hour), 1000, 10)
	send(3, "acme/plain", "02", now, 1000, 10)

	const changed = "were measured with different limits, so some"
	f.look(t, "/", []string{"Own limits</strong> file length 1200 instead of 1000 in Go, copy 20 instead of 10</p>", "acme/own: score 10, 1 function, own limits<"},
		[]string{"acme/back: score 10, 1 function, own", "acme/plain: score 10, 1 function, own"})
	f.look(t, "/repos/1", []string{
		"Its own limits", `<td>File length</td><td class="number">1200</td><td>1000 in Go</td>`, `<td>Copy</td><td class="number">20</td><td>10</td>`, changed,
	}, nil)
	f.look(t, "/repos/2", []string{changed}, []string{"Its own limits"})
	f.look(t, "/repos/3", nil, []string{changed, "Its own limits"})
	f.look(t, "/repos/1/file?path=a.go", []string{changed}, nil)
	f.look(t, "/repos/3/file?path=a.go", nil, []string{changed})
}

func TestOtherLimits(t *testing.T) {
	length := func(language string, value int) format.Limit {
		return format.Limit{Rule: format.Length, Language: language, Value: value}
	}
	inGo, nested, copied := length("Go", 80), format.Limit{Rule: format.Nesting, Language: "Go", Value: 4}, format.Limit{Rule: format.Copy, Value: 10}
	for name, c := range map[string]struct {
		before, after []format.Limit
		want          bool
	}{
		"the same":             {[]format.Limit{inGo, nested, copied}, []format.Limit{inGo, nested, copied}, false},
		"new language":         {[]format.Limit{inGo}, []format.Limit{inGo, length("Python", 70)}, false},
		"from an older server": {nil, []format.Limit{inGo}, false},
		"higher":               {[]format.Limit{inGo}, []format.Limit{length("Go", 100)}, true},
		"copies":               {[]format.Limit{inGo, copied}, []format.Limit{inGo, {Rule: format.Copy, Value: 20}}, true},
	} {
		if got := otherLimits(c.before, c.after); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// A limit for one language says nothing about a file in another.
func TestFileTrendLimits(t *testing.T) {
	in := func(commit string, at time.Time, python int) store.FilePoint {
		return store.FilePoint{Commit: strings.Repeat(commit, 40), Time: at, Lines: 1, Limits: []format.Limit{
			{Rule: format.Length, Language: "Go", Value: 80}, {Rule: format.Length, Language: "Python", Value: python},
		}}
	}
	history := []store.FilePoint{in("a", monday, 70), in("b", monday.Add(time.Hour), 100)}
	for file, want := range map[string]bool{"a.go": false, "a.py": true} {
		if got := fileTrend(file, history, history[1].Commit); got.OtherLimits != want {
			t.Errorf("%s: %v", file, got.OtherLimits)
		}
	}
}

func TestLimitsFor(t *testing.T) {
	var all []format.Limit
	for _, language := range append([]string{""}, format.Languages...) {
		all = append(all, format.Limit{Language: language})
	}
	for file, language := range map[string]string{"a.go": "Go", "a/b.py": "Python", "a.scala": "Scala", "a.ts": "TypeScript", "a.tsx": "TypeScript", "a.mts": "TypeScript"} {
		if got := limitsFor(file, all); len(got) != 2 || got[0].Language != "" || got[1].Language != language {
			t.Errorf("%s: %v", file, got)
		}
	}
}

func TestMixed(t *testing.T) {
	for want, c := range map[string]trend{
		"with different versions of pejla or its linters, so":                       {Mixed: true},
		"with different limits, so":                                                 {OtherLimits: true},
		"with different versions of pejla or its linters, and different limits, so": {Mixed: true, OtherLimits: true},
	} {
		var b strings.Builder
		if err := templates.ExecuteTemplate(&b, "mixed", c); err != nil || !strings.Contains(b.String(), want) {
			t.Errorf("no %q in %q, %v", want, b.String(), err)
		}
	}
}
