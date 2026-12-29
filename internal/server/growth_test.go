package server

import (
	"fmt"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/store"
)

// sized gives a report for each number of functions, all with the same time between them.
func sized(functions ...int) *trend {
	var history []store.Point
	for i, n := range functions {
		p := at(time.Duration(i)*48*time.Hour, 0)
		p.Health.Functions = n
		history = append(history, p)
	}
	return repoTrend(history)
}

func TestGrowth(t *testing.T) {
	g := growthOf(sized(500, 1000, 2000, 1000, 1500))
	// The points are the number of functions, and the shape is closed along the bottom.
	if want := "M0 100L0 75L250 50L500 0L750 50L1000 25L1000 100Z"; g.Shape != want {
		t.Errorf("shape %s, want %s", g.Shape, want)
	}
	got := ""
	for _, p := range append([]grown{g.First, g.Last}, g.Between...) {
		got += fmt.Sprintf("%s at %g%%, %s, middle %t\n", p.Size, p.Percent, p.When, p.Middle)
	}
	if want := `500 functions at 0%, 2026-12-21, middle false
1,500 functions at 100%, 2026-12-29, middle false
1,000 functions at 25%, 2026-12-23, middle false
2,000 functions at 50%, 2026-12-25, middle true
1,000 functions at 75%, 2026-12-27, middle false
`; got != want {
		t.Errorf("got %s", got)
	}
	// Both texts reach in to where there are 1,600 functions, so they must be above that.
	if want := growthTop + growthShape*20/trendHeight - 12; g.First.SizeAt != want || g.Last.SizeAt != want {
		t.Errorf("the texts are at %d and %d", g.First.SizeAt, g.Last.SizeAt)
	}
}

func TestGrowthWithTwoReports(t *testing.T) {
	g := growthOf(sized(1, 1))
	if len(g.Between) != 0 || g.First.Size != "1 function" || g.First.SizeAt != growthTop-12 {
		t.Errorf("got %+v", g)
	}
	sameDay := growthOf(repoTrend([]store.Point{at(0, 0), at(time.Hour, 0)}))
	if sameDay.First.When != "08:00 UTC" || sameDay.Last.When != "09:00 UTC" {
		t.Errorf("from %s to %s", sameDay.First.When, sameDay.Last.When)
	}
}

// The scores have a fixed place, so where there are few functions their number must be written higher up.
func TestGrowthKeepsTextsApart(t *testing.T) {
	small, shrunk := growthOf(sized(100, 130, 3000, 5000)), growthOf(sized(5000, 5000, 300, 300, 200))
	if small.First.SizeAt != aboveFirst || shrunk.Last.SizeAt != aboveLast {
		t.Errorf("at %d and %d", small.First.SizeAt, shrunk.Last.SizeAt)
	}
	// Six reports are 20% from each other, and seven are 17%, which is too close to the ends.
	if six, seven := growthOf(sized(1, 1, 1, 1, 1, 1)), growthOf(sized(1, 1, 1, 1, 1, 1, 1)); len(six.Between) != 2 || len(seven.Between) != 1 {
		t.Errorf("%d and %d between", len(six.Between), len(seven.Between))
	}
}

func TestCountOf(t *testing.T) {
	for n, want := range map[int]string{0: "0 files", 1: "1 file", 999: "999 files", 1000: "1,000 files", 1234567: "1,234,567 files"} {
		if got := countOf(n, "file"); got != want {
			t.Errorf("%d: %s", n, got)
		}
	}
}
