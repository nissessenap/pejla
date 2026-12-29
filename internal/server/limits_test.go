package server

import (
	"fmt"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
)

func TestOwnLimitsOf(t *testing.T) {
	got := fmt.Sprint(ownLimitsOf([]format.Limit{
		{Rule: format.Length, Language: "Go", Value: 100, Default: 80}, {Rule: format.Conditional, Language: "Go", Value: 4, Default: 3},
		{Rule: format.Length, Language: "Python", Value: 100, Default: 70}, {Rule: format.Length, Language: "Scala", Value: 100, Default: 70},
		{Rule: format.Length, Language: "TypeScript", Value: 100, Default: 70}, {Rule: format.Copy, Value: 20, Default: 10},
	}))
	if want := "[{length 100 80 in Go and 70 in Python, Scala and TypeScript} {conditional 4 3 in Go} {copy 20 10}]"; got != want {
		t.Errorf("got %s", got)
	}
	if got := ownLimitsOf(nil); got != nil {
		t.Errorf("got %v from nothing", got)
	}
}

func TestOwnLimitsOnPages(t *testing.T) {
	f := newFixture(t)
	send := func(repo int64, name, commit string, at time.Time, limits ...format.Limit) {
		t.Helper()
		report := format.NewReport()
		report.Functions = []format.Function{{File: "a.go", Name: "a", FirstLine: 1, LastLine: 2}}
		report.Limits = append(report.Limits, limits...)
		document := &format.Document{Commit: commit + "23456789012345678901234567890123456789", Time: at, Report: report}
		if _, err := f.store.Save(t.Context(), &identity.Run{RepoID: repo, Repo: name, ID: at.Unix(), Attempt: 1}, document); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	send(1, "acme/own", "01", now.Add(-time.Hour))
	send(1, "acme/own", "02", now, format.Limit{Rule: format.FileLength, Language: "Go", Value: 1200, Default: 1000}, format.Limit{Rule: format.Copy, Value: 20, Default: 10})
	send(2, "acme/back", "01", now.Add(-time.Hour), format.Limit{Rule: format.Copy, Value: 20, Default: 10})
	send(2, "acme/back", "02", now)
	send(3, "acme/plain", "01", now.Add(-time.Hour))
	send(3, "acme/plain", "02", now)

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

// A repo has one value for all languages, so a new language is not a change.
func TestOtherLimits(t *testing.T) {
	inGo, inPython := format.Limit{Rule: format.Length, Language: "Go", Value: 100, Default: 80}, format.Limit{Rule: format.Length, Language: "Python", Value: 100, Default: 70}
	higher := inGo
	higher.Value = 120
	for _, c := range []struct {
		before, after []format.Limit
		want          bool
	}{
		{nil, nil, false}, {nil, []format.Limit{}, false}, {[]format.Limit{inGo}, []format.Limit{inGo, inPython}, false},
		{nil, []format.Limit{inGo}, true}, {[]format.Limit{inGo}, nil, true}, {[]format.Limit{inGo}, []format.Limit{higher}, true},
	} {
		if got := otherLimits(c.before, c.after); got != c.want {
			t.Errorf("%v and %v: %v", c.before, c.after, got)
		}
	}
}
