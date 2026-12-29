package server

import (
	"fmt"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/bubbles"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/score"
	"github.com/NissesSenap/pejla/internal/store"
)

func TestBand(t *testing.T) {
	for shown, want := range map[float64]int{10: 0, 9.99: 1, 9: 1, 8.96: 1, 8.9: 2, 7: 2, 6.9: 3, 5: 3, 4.9: 4, 3: 4, 2.9: 5, 1: 5} {
		if got := band(shown, true); got != want {
			t.Errorf("%v: band %d, want %d", shown, got, want)
		}
	}
	if len(bandNames) != len(bands.Lowest)+1 {
		t.Error("a colour without a name")
	}
}

func repoWith(id int64, name string, functions int, cost float64) store.Repo {
	return store.Repo{ID: id, Name: name, Health: score.Health{Functions: functions, Costs: map[string]float64{format.Complexity: cost}}}
}

func TestOverviewOf(t *testing.T) {
	empty := repoWith(3, "acme/docs", 0, 0)
	if o := overviewOf([]store.Repo{repoWith(1, "acme/shop", 100, 20), empty}); o != nil {
		t.Errorf("one repo has a score, but got %+v", o)
	}
	o := overviewOf([]store.Repo{repoWith(1, "acme/shop", 100, 20), empty, repoWith(2, "acme/tools", 400, 0), repoWith(4, "", 100, 0)})
	got := fmt.Sprintf("%d owner", len(o.Owners))
	for _, r := range o.Repos {
		got += fmt.Sprintf("\n%s to %s: score %s, level %d, %d functions", r.Name, r.To, r.Score, r.Level, r.Functions)
	}
	if want := `1 owner
acme/tools to /repos/2: score 10, level 0, 400 functions
acme/shop to /repos/1: score 5.5, level 3, 100 functions
Repo 4, whose name another repo has now to /repos/4: score 10, level 0, 100 functions`; got != want {
		t.Errorf("got %s", got)
	}
}

func TestOverviewOfTooManyRepos(t *testing.T) {
	var repos []store.Repo
	for i := range mostOnMap + 2 {
		repos = append(repos, repoWith(int64(i+1), fmt.Sprintf("acme/%d", i), 1, 0))
	}
	if o := overviewOf(repos); len(o.Repos) != mostOnMap || o.Hidden != 2 {
		t.Errorf("%d repos, %d hidden", len(o.Repos), o.Hidden)
	}
}

func TestFrameOf(t *testing.T) {
	root := &bubbles.Bubble{Inside: []*bubbles.Bubble{{Circle: bubbles.Circle{X: 200, Y: 500, R: 200}}, {Circle: bubbles.Circle{X: 700, Y: 450, R: 300}}}}
	if got := frameOf(root); got != (frame{1000, 130, 640}) {
		t.Errorf("got %+v", got)
	}
}

func TestOverviewOnPage(t *testing.T) {
	f := newFixture(t)
	f.save(t, identity.Run{RepoID: 7, Repo: "acme/shop", ID: 1, Attempt: 1}, time.Now())
	f.look(t, "/", nil, []string{"Map of the repos", `class="sides`})
	f.save(t, identity.Run{RepoID: 8, Repo: "acme/<b>", ID: 1, Attempt: 1}, time.Now())
	f.look(t, "/", []string{"Map of the repos", `<a href="/repos/8" tabindex="-1">`, "<title>acme/&lt;b&gt;: score "}, []string{`style="`})
}
