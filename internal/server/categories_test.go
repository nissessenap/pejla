package server

import (
	"fmt"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/store"
)

func TestLinesOf(t *testing.T) {
	const day = 24 * time.Hour
	history := []store.Point{at(0, 0), at(day, 10), at(4*day, 5)} // 10, 5.5 and 7
	for i := range history {
		history[i].Health.Costs[format.Copy] = 0
	}
	history[2].Health.Costs[format.Nesting] = 0
	d := details{Categories: []category{{Rule: format.Complexity, Score: "7.0"}, {Rule: format.Nesting, Score: "10"}, {Rule: format.Copy, Score: "10"}}}
	d.addTrend(history)
	got := ""
	for _, l := range d.Lines {
		got += fmt.Sprintf("%s from %s to %s, down to %d, worse %t: %s\n", l.Rule, l.First, l.Score, l.Bottom, l.Worse, l.Line)
	}
	// Nesting is new, so it has no line.
	if want := `complexity from 10 to 7.0, down to 5, worse true: M0 0L250 90L1000 60
copy from 10 to 10, down to 5, worse false: M0 0L250 0L1000 0
`; got != want {
		t.Errorf("got %s", got)
	}
}
