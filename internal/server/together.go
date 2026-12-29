package server

import (
	"math"
	"path"
	"slices"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/score"
)

// Which files belong together is a guess: they did in so many commits, and in so much of the commits to one of them. Without the
// second, two files that change all the time would look connected.
const (
	oftenTogether  = 5
	partTogether   = 30 // percent
	mostlyTogether = 50 // percent, for those that stand out
	mostNames      = 10 // files, as there is no room for more
)

// Where things are in the drawing. Names have a fixed height, and the browser stretches the rest to the sides.
const (
	nameHeight = 36
	arcFrom    = 20 // how far out the control points of the shortest arc are, in percent
	arcTo      = 115
	thickest   = 9 // pixels
)

// together shows the files that change together, as names with arcs between them.
type together struct {
	Names  []connected
	Arcs   []arc
	Height int
}

type connected struct {
	Name, Full, To string
	Y              int // the middle
}

type arc struct {
	One, Other   string
	Commits      int
	Part         int // percent of the commits to the one that changed least
	Mostly       bool
	From, To     int // the middle of both names, from the top
	Out          float64
	Wide         float64
	TextX        float64 // in percent
	TextY        int
	first, other int // places in Names
}

// togetherOf gives nil if the report is too old to know.
func togetherOf(repo int64, document *format.Document, files []score.Measured) *together {
	if document.Report.Format < 4 {
		return nil
	}
	t := &together{}
	pairs := strongest(document.Together, files)
	order := sideBySide(pairs)
	bases := map[string]int{}
	for _, name := range order {
		bases[path.Base(name)]++
	}
	for i, name := range order {
		short := path.Base(name)
		if bases[short] > 1 {
			short = path.Join(path.Base(path.Dir(name)), short)
		}
		t.Names = append(t.Names, connected{short, name, fileLink(repo, name), i*nameHeight + nameHeight/2})
	}
	for _, a := range pairs {
		a.first, a.other = slices.Index(order, a.One), slices.Index(order, a.Other)
		t.Arcs = append(t.Arcs, a)
	}
	t.Height = len(order) * nameHeight
	t.draw()
	return t
}

// strongest gives those that change together most, as long as there is room for their names.
func strongest(all []format.Together, files []score.Measured) []arc {
	commits := map[string]int{}
	for _, f := range files {
		commits[f.Name] = f.Commits
	}
	var arcs []arc
	names := map[string]bool{}
	for _, pair := range all {
		one, other := pair.Files[0], pair.Files[1]
		part := partOf(pair.Commits, min(commits[one], commits[other]))
		if pair.Commits < oftenTogether || part < partTogether || !hasRoom(names, one, other) {
			continue
		}
		names[one], names[other] = true, true
		arcs = append(arcs, arc{One: one, Other: other, Commits: pair.Commits, Part: part, Mostly: part >= mostlyTogether})
	}
	return arcs
}

// partOf is in percent. The report can be from an earlier month than now, and then some of the commits to both no longer count
// for each file, or none of them.
func partOf(both, least int) int {
	if least == 0 {
		return 0
	}
	return min(100, 100*both/least)
}

func hasRoom(names map[string]bool, more ...string) bool {
	room := mostNames - len(names)
	for _, name := range more {
		if !names[name] {
			room--
		}
	}
	return room >= 0
}

// sideBySide orders the names so that those that belong together are near each other, which keeps the arcs short.
func sideBySide(arcs []arc) []string {
	var order []string
	for _, start := range arcs {
		waiting := []string{start.One}
		for len(waiting) > 0 {
			name := waiting[0]
			waiting = waiting[1:]
			if slices.Contains(order, name) {
				continue
			}
			order = append(order, name)
			waiting = append(neighbours(arcs, name), waiting...)
		}
	}
	return order
}

// neighbours are those that it has an arc to, the strongest first.
func neighbours(arcs []arc, name string) []string {
	var all []string
	for _, a := range arcs {
		switch name {
		case a.One:
			all = append(all, a.Other)
		case a.Other:
			all = append(all, a.One)
		}
	}
	return all
}

func (t *together) draw() {
	most, longest := 1, 4 // a short arc doesn't go all the way out, also when it's the only one
	for _, a := range t.Arcs {
		most, longest = max(most, a.Commits), max(longest, distance(a))
	}
	for i := range t.Arcs {
		a := &t.Arcs[i]
		a.From, a.To = t.Names[a.first].Y, t.Names[a.other].Y
		a.Out = tenth(arcFrom + (arcTo-arcFrom)*float64(distance(*a))/float64(longest))
		a.Wide = tenth(math.Max(1.5, thickest*float64(a.Commits)/float64(most)))
		a.TextX, a.TextY = tenth(a.Out*0.75), (a.From+a.To)/2+5 // a curve goes three quarters of the way to its control points
	}
}

func distance(a arc) int { return max(a.first-a.other, a.other-a.first) }
