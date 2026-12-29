package server

import (
	"fmt"
	"maps"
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
	SizeName    string
	Mixed       bool // the first and the last were measured with different versions
	OtherLimits bool // or with different limits

	Width, Height int
}

type point struct {
	Date, Commit, Score string
	Size                int
	X, Y                float64
}

type tick struct {
	Label int
	Y     float64
}

// measured is a repo or a file in one commit.
type measured struct {
	Commit  string
	Time    time.Time
	Score   float64
	Size    int // for people to see if the score changed because this did
	Linters []format.Linter
	Limits  []format.Limit
}

// repoTrend gives nil if there is nothing to compare: fewer than two scores, or none for the last report.
func repoTrend(history []store.Point) *trend {
	var all []measured
	for _, p := range scored(history) {
		total, _ := p.Health.Total()
		all = append(all, measured{p.Commit, p.Time, total, p.Health.Functions, p.Linters, p.Limits})
	}
	if len(all) == 0 || all[len(all)-1].Commit != history[len(history)-1].Commit {
		return nil
	}
	return trendOf(all, "Functions")
}

// trendOf gives nil if there are fewer than two.
func trendOf(history []measured, sizeName string) *trend {
	if len(history) < 2 {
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
		Ticks: ticks, Few: len(history) <= fewPoints, Mixed: otherVersion(first.Linters, last.Linters), OtherLimits: otherLimits(first.Limits, last.Limits),
		SizeName: sizeName, Change: change(scoreText(first.Score, true), scoreText(last.Score, true)), Width: trendWidth, Height: trendHeight,
	}
	var line strings.Builder
	for i, h := range history {
		p := point{
			Date: h.Time.UTC().Format(layout), Commit: h.Commit[:12], Score: scoreText(h.Score, true), Size: h.Size,
			X: tenth(trendWidth * float64(h.Time.Sub(first.Time)) / float64(last.Time.Sub(first.Time))),
			Y: tenth(trendHeight * (top - h.Score) / (top - bottom)),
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

// otherLimits doesn't care about languages, as a repo has one value for all. So a new language isn't a change.
func otherLimits(before, after []format.Limit) bool {
	byRule := func(all []format.Limit) map[string]int {
		values := map[string]int{}
		for _, l := range all {
			values[l.Rule] = l.Value
		}
		return values
	}
	return !maps.Equal(byRule(before), byRule(after))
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
func ticksFor(history []measured) []tick {
	lowest, highest := 10.0, 1.0
	for _, p := range history {
		lowest, highest = min(lowest, p.Score), max(highest, p.Score)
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
	d.Trend = repoTrend(history)
	if d.Trend == nil {
		return
	}
	d.Growth = growthOf(d.Trend)
	history = scored(history)
	first, last := history[0].Health, history[len(history)-1].Health
	for i, c := range d.Categories {
		d.Categories[i].Change = change(scoreText(first.Category(c.Rule)), scoreText(last.Category(c.Rule)))
	}
	d.Lines = linesOf(d.Categories, history)
}
