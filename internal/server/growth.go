package server

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Where things are in the drawing of the growth, in pixels from its top. The browser only stretches it to the sides.
const (
	growthTop    = 40 // room for the number of functions above the highest point
	growthShape  = 224
	growthFigure = growthTop + growthShape - 16
	aboveFirst   = growthFigure - 34 // over the first score, so that the number of functions isn't written on it
	aboveLast    = growthFigure - 64 // the last one is larger
	growthWhen   = growthTop + growthShape + 24
	growthHeight = growthWhen + 8
)

// growth shows how the number of functions has changed, with the score written in it.
type growth struct {
	Trend       *trend
	Shape       string // for the d of an SVG path
	Points      []grown
	First, Last grown
	Between     []grown // the few others that have their score written

	Top, ShapeHeight, FigureAt, WhenAt, Height int
}

type grown struct {
	point
	Size    string // such as 1,462 functions
	SizeY   float64
	SizeAt  int // where that is written, for the first and the last
	Percent float64
	When    string
	Middle  bool // also shown on a phone
}

func growthOf(t *trend) *growth {
	g := &growth{Trend: t, Top: growthTop, ShapeHeight: growthShape, FigureAt: growthFigure, WhenAt: growthWhen, Height: growthHeight}
	most := 1
	for _, p := range t.Points {
		most = max(most, p.Size)
	}
	var line strings.Builder
	for _, p := range slices.Backward(t.Points) {
		at := grown{point: p, Size: countOf(p.Size, "function"), SizeY: tenth(trendHeight * (1 - float64(p.Size)/float64(most))), Percent: tenth(p.X / trendWidth * 100), When: p.Date}
		if _, hour, sameDay := strings.Cut(p.Date, " "); sameDay {
			at.When = hour
		}
		g.Points = append(g.Points, at)
		fmt.Fprintf(&line, "L%g %g", at.X, at.SizeY)
	}
	g.Shape = fmt.Sprintf("M0 %d%sL%d %dZ", trendHeight, line.String(), trendWidth, trendHeight)
	g.Between = between(g.Points)
	g.First, g.Last = g.Points[0], g.Points[len(g.Points)-1]
	g.First.SizeAt, g.Last.SizeAt = min(aboveFirst, above(g.Points, 0, 0.4*trendWidth)), min(aboveLast, above(g.Points, 0.6*trendWidth, trendWidth))
	return g
}

// above is where a text fits over the shape between two places.
func above(points []grown, from, to float64) int {
	highest := min(sizeAt(points, from), sizeAt(points, to))
	for _, p := range points {
		if from <= p.X && p.X <= to {
			highest = min(highest, p.SizeY)
		}
	}
	return growthTop + int(highest*growthShape/trendHeight) - 12
}

// sizeAt gives how high the shape is at x, which can be between two points. There are always points at both ends.
func sizeAt(points []grown, x float64) float64 {
	i := slices.IndexFunc(points, func(p grown) bool { return p.X >= x })
	b := points[i]
	if b.X == x || i == 0 {
		return b.SizeY
	}
	a := points[i-1]
	return a.SizeY + (b.SizeY-a.SizeY)*(x-a.X)/(b.X-a.X)
}

// between takes the points closest to each quarter of the time, if there is room for their scores.
func between(points []grown) []grown {
	var chosen []grown
	for _, quarter := range []float64{25, 50, 75} {
		p := slices.MinFunc(points, func(a, b grown) int {
			return cmp.Compare(math.Abs(a.Percent-quarter), math.Abs(b.Percent-quarter))
		})
		if math.Abs(p.Percent-quarter) <= 5 {
			p.Middle = quarter == 50
			chosen = append(chosen, p)
		}
	}
	return chosen
}

func countOf(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	digits := fmt.Sprint(n)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits + " " + what + "s"
}
