package server

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/store"
)

// The size that a trend is drawn in. The browser stretches it to fit, but not the lines or dots.
const (
	trendWidth  = 1000
	trendHeight = 100
	fewPoints   = 40 // up to so many have a dot of their own
)

// trend is how the total score has changed.
type trend struct {
	Points      []point // the newest first
	Dots        []point // the same, to point at. Not on the first page, which would be large with many repos
	First, Last point   // in time
	Change      string
	Line        string // for the d of an SVG path
	Ticks       []tick // from the top
	Few         bool
	Mixed       bool // the first and the last were measured with different versions

	Width, Height int
}

type point struct {
	Date, Commit, Score string
	Functions           int
	X, Y                float64
}

type tick struct {
	Label int
	Y     float64
}

// trendOf gives nil if there is nothing to compare: fewer than two scores, or none for the last report.
func trendOf(history []store.Point) *trend {
	all := history
	history = scored(all)
	if len(history) < 2 || history[len(history)-1].Commit != all[len(all)-1].Commit {
		return nil
	}
	first, last := history[0], history[len(history)-1]
	ticks := ticksFor(history)
	top, bottom := float64(ticks[0].Label), float64(ticks[len(ticks)-1].Label)
	layout := time.DateOnly
	if first.Time.UTC().Format(layout) == last.Time.UTC().Format(layout) {
		layout = "2006-01-02 15:04 UTC"
	}
	t := &trend{
		Ticks: ticks, Few: len(history) <= fewPoints, Mixed: otherVersion(first.Linters, last.Linters),
		Change: change(text(first.Health.Total()), text(last.Health.Total())), Width: trendWidth, Height: trendHeight,
	}
	var line strings.Builder
	for i, h := range history {
		total, ok := h.Health.Total()
		p := point{
			Date: h.Time.UTC().Format(layout), Commit: h.Commit[:12], Score: text(total, ok), Functions: h.Health.Functions,
			X: tenth(trendWidth * float64(h.Time.Sub(first.Time)) / float64(last.Time.Sub(first.Time))),
			Y: tenth(trendHeight * (top - total) / (top - bottom)),
		}
		command := "L"
		if i == 0 {
			command = "M"
		}
		fmt.Fprintf(&line, "%s%g %g", command, p.X, p.Y)
		t.Points = append(t.Points, p)
	}
	t.Line, t.First, t.Last = line.String(), t.Points[0], t.Points[len(t.Points)-1]
	slices.Reverse(t.Points)
	return t
}

// otherVersion is only about the linters that are in both, as a new language in the repo brings a new linter.
func otherVersion(before, after []format.Linter) bool {
	return slices.ContainsFunc(before, func(b format.Linter) bool {
		return slices.ContainsFunc(after, func(a format.Linter) bool { return a.Name == b.Name && a.Version != b.Version })
	})
}

func scored(history []store.Point) []store.Point {
	var with []store.Point
	for _, p := range history {
		if _, ok := p.Health.Total(); ok {
			with = append(with, p)
		}
	}
	return with
}

// ticksFor covers all the scores, but at least two steps of the scale, so that a small change doesn't look like a large one.
func ticksFor(history []store.Point) []tick {
	lowest, highest := 10.0, 1.0
	for _, p := range history {
		total, _ := p.Health.Total()
		lowest, highest = min(lowest, total), max(highest, total)
	}
	bottom, top, step := int(math.Floor(lowest)), int(math.Ceil(highest)), 1
	if top-bottom < 2 {
		bottom = min(max(1, bottom-1), 8)
		top = bottom + 2
	}
	if top-bottom > 5 {
		bottom, top, step = 1, 10, 3
	}
	var ticks []tick
	for label := top; label >= bottom; label -= step {
		ticks = append(ticks, tick{label, tenth(trendHeight * float64(top-label) / float64(top-bottom))})
	}
	return ticks
}

func tenth(x float64) float64 { return math.Round(10*x) / 10 }

// change is between the scores as they are shown, so that the numbers add up. It is empty if one of them wasn't measured.
func change(before, after string) string {
	from, err := strconv.ParseFloat(before, 64)
	to, err2 := strconv.ParseFloat(after, 64)
	if err != nil || err2 != nil {
		return ""
	}
	switch difference := math.Round(10 * (to - from)); {
	case difference > 0:
		return fmt.Sprintf("+%.1f", difference/10)
	case difference < 0:
		return fmt.Sprintf("−%.1f", -difference/10)
	}
	return "No change"
}

// addTrend also says how much each category has changed.
func (d *details) addTrend(history []store.Point) {
	d.Trend = trendOf(history)
	if d.Trend == nil {
		return
	}
	d.Trend.Dots = d.Trend.Points
	history = scored(history)
	first, last := history[0].Health, history[len(history)-1].Health
	for i, c := range d.Categories {
		d.Categories[i].Change = change(text(first.Category(c.Rule)), text(last.Category(c.Rule)))
	}
}
