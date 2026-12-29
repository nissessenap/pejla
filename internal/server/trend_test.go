package server

import (
	"strings"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/score"
	"github.com/NissesSenap/pejla/internal/store"
)

var monday = time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)

// at gives a report with 100 functions. Without costs its score is 10, with 20 it's 5.5, and with 5 it's 8.2.
func at(after time.Duration, cost float64) store.Point {
	return store.Point{
		Commit: strings.Repeat("a", 40), Time: monday.Add(after), Linters: []format.Linter{{Name: "revive", Version: "1"}},
		Health: score.Health{Functions: 100, Costs: map[string]float64{format.Complexity: cost}},
	}
}

func TestTrendNeedsTwoScores(t *testing.T) {
	empty := at(time.Hour, 0)
	empty.Health.Functions, empty.Commit = 0, "last"
	for _, history := range [][]store.Point{nil, {at(0, 0)}, {at(0, 0), empty}, {at(0, 0), at(time.Minute, 5), empty}} {
		if got := repoTrend(history); got != nil {
			t.Errorf("%d reports: %+v", len(history), got)
		}
	}
}

func TestTrend(t *testing.T) {
	const day = 24 * time.Hour
	got := repoTrend([]store.Point{at(0, 20), at(day, 5), at(4*day, 0)})
	if got.Line != "M0 90L250 36L1000 0" { // from 10 down to 5
		t.Errorf("line %s", got.Line)
	}
	if got.Change != "+4.5" || got.First.Date != "2026-12-21" || got.Last.Date != "2026-12-25" || got.Points[0] != got.Last || got.Mixed || !got.Few {
		t.Errorf("got %+v", got)
	}
	sameDay := []store.Point{at(0, 20), at(time.Hour, 20)}
	sameDay[1].Linters = []format.Linter{{Name: "pejla", Version: "1"}, {Name: "revive", Version: "2"}}
	if got := repoTrend(sameDay); got.First.Date != "2026-12-21 08:00 UTC" || got.Last.Date != "2026-12-21 09:00 UTC" || got.Change != "No change" || !got.Mixed {
		t.Errorf("got %+v", got)
	}
}

func TestCategoryChanges(t *testing.T) {
	d := details{Categories: []category{{Rule: format.Complexity}, {Rule: format.Nesting}}}
	d.addTrend([]store.Point{at(0, 10), at(time.Hour, 0)})
	if d.Categories[0].Change != "+4.5" || d.Categories[1].Change != "" || len(d.Growth.Points) != 2 {
		t.Errorf("got %+v", d)
	}
}

func TestTicks(t *testing.T) {
	for _, c := range []struct {
		costs []float64
		want  []int
	}{
		{[]float64{0}, []int{10, 9, 8}}, {[]float64{0.1}, []int{10, 9, 8}}, {[]float64{20}, []int{6, 5, 4}}, {[]float64{5, 20}, []int{9, 8, 7, 6, 5}},
		{[]float64{1e9}, []int{3, 2, 1}}, {[]float64{0, 1e9}, []int{10, 7, 4, 1}},
	} {
		var history []measured
		for _, cost := range c.costs {
			total, _ := at(0, cost).Health.Total()
			history = append(history, measured{Score: total})
		}
		ticks := ticksFor(history)
		var got []int
		for _, tick := range ticks {
			got = append(got, tick.Label)
		}
		if len(got) != len(c.want) || got[0] != c.want[0] || got[len(got)-1] != c.want[len(c.want)-1] || ticks[0].Y != 0 || ticks[len(ticks)-1].Y != trendHeight {
			t.Errorf("%v: got %+v, want %v", c.costs, ticks, c.want)
		}
	}
}

func TestChange(t *testing.T) {
	for _, c := range [][3]string{
		{"5.4", "5.6", "+0.2"}, {"10", "9.9", "−0.1"}, {"5.4", "5.4", "No change"}, {"–", "5.4", ""}, {"5.4", "–", ""},
	} {
		if got := change(c[0], c[1]); got != c[2] {
			t.Errorf("from %s to %s: %q", c[0], c[1], got)
		}
	}
}

func TestTrendOnPages(t *testing.T) {
	f := newFixture(t)
	const id = 1 << 40 // GitHub's can be large
	now := time.Now()
	f.saveCommit(t, identity.Run{RepoID: id, Repo: "acme/shop", ID: 1, Attempt: 1}, strings.Repeat("a", 40), now.Add(-time.Hour))
	f.look(t, "/", []string{"No trend yet"}, []string{"<svg"})
	f.look(t, "/repos/1099511627776", []string{"A trend needs scores for at least two commits"}, []string{"<svg height", `class="change"`})

	f.saveCommit(t, identity.Run{RepoID: id, Repo: "acme/shop", ID: 2, Attempt: 1}, strings.Repeat("b", 40), now)
	f.look(t, "/", []string{"<svg", "No change"}, []string{"No trend yet", "<title>2", `style="`})
	f.look(t, "/repos/1099511627776", []string{
		"<svg", "No change since ", "From 2 functions to 2 functions", "commit aaaaaaaaaaaa</title>", "<td><code>bbbbbbbbbbbb</code></td>", `<dd class="change">No change</dd>`,
		"The score in each category", "0 new problems and 0 that went away", "No file is both bad and busy", "No file has a score below 4",
	}, []string{"A trend needs", "different versions", `style="`}) // the policy stops styles in the page
}
