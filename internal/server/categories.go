package server

import (
	"fmt"
	"strings"

	"github.com/NissesSenap/pejla/internal/store"
)

// categoryLine is how the score of one category has changed. All of them have the same scale.
type categoryLine struct {
	category
	Line   string // for the d of an SVG path
	First  string
	Bottom int // of the scale, which goes up to 10
	Worse  bool

	Width, Height int
}

// linesOf leaves out a category that is new, as there is nothing to compare. Each line has the same time and scale.
func linesOf(categories []category, history []store.Point) []categoryLine {
	scores := make([][]measured, len(categories))
	lowest := measured{Score: 10}
	for i, c := range categories {
		for _, p := range history {
			if s, ok := p.Health.Category(c.Rule); ok {
				scores[i] = append(scores[i], measured{Time: p.Time, Score: s})
				lowest.Score = min(lowest.Score, s)
			}
		}
	}
	bottom := min(8, int(lowest.Score))
	first, last := history[0].Time, history[len(history)-1].Time
	var lines []categoryLine
	for i, c := range categories {
		if c.Change == "" {
			continue
		}
		l := categoryLine{category: c, First: scoreText(scores[i][0].Score, true), Bottom: bottom, Worse: strings.HasPrefix(c.Change, "−"), Width: trendWidth, Height: trendHeight}
		var line strings.Builder
		for j, s := range scores[i] {
			command := "L"
			if j == 0 {
				command = "M"
			}
			fmt.Fprintf(&line, "%s%g %g", command,
				tenth(trendWidth*float64(s.Time.Sub(first))/float64(last.Sub(first))), tenth(trendHeight*(10-s.Score)/float64(10-bottom)))
		}
		l.Line = line.String()
		lines = append(lines, l)
	}
	return lines
}
