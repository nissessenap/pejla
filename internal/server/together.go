package server

import (
	"math"
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/format"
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

func togetherOf(repo int64, document *format.Document) *together {
	t := &together{}
	pairs := strongest(document)
	order := sideBySide(pairs)
	short := shortNames(order)
	for i, name := range order {
		t.Names = append(t.Names, connected{short[i], name, fileLink(repo, name), i*nameHeight + nameHeight/2})
	}
	for _, a := range pairs {
		a.first, a.other = slices.Index(order, a.One), slices.Index(order, a.Other)
		t.Arcs = append(t.Arcs, a)
	}
	t.Height = len(order) * nameHeight
	t.draw()
	return t
}

// shortNames leaves out the folders that aren't needed to tell the files apart.
func shortNames(files []string) []string {
	short := make([]string, len(files))
	for i, file := range files {
		from := strings.LastIndex(file, "/") + 1
		for from > 0 && slices.ContainsFunc(files, func(other string) bool { return other != file && strings.HasSuffix("/"+other, "/"+file[from:]) }) {
			from = strings.LastIndex(file[:from-1], "/") + 1
		}
		short[i] = file[from:]
	}
	return short
}

// pairsOf gives all that belong together, and first those that change together most.
func pairsOf(document *format.Document) []arc {
	commits := map[string]int{} // from all months in the report, as for the pairs, and not only those that still count
	for _, c := range document.Churn {
		for _, n := range c.Commits {
			commits[c.File] += n
		}
	}
	var pairs []arc
	for _, pair := range document.Together {
		one, other := pair.Files[0], pair.Files[1]
		part := partOf(pair.Commits, min(commits[one], commits[other]))
		if pair.Commits >= oftenTogether && part >= partTogether {
			pairs = append(pairs, arc{One: one, Other: other, Commits: pair.Commits, Part: part, Mostly: part >= mostlyTogether})
		}
	}
	return pairs
}

// strongest gives the first of them, as long as there is room for their names.
func strongest(document *format.Document) []arc {
	var arcs []arc
	names := map[string]bool{}
	for _, pair := range pairsOf(document) {
		if hasRoom(names, pair.One, pair.Other) {
			names[pair.One], names[pair.Other] = true, true
			arcs = append(arcs, pair)
		}
	}
	return arcs
}

// partOf is in percent.
func partOf(both, least int) int {
	return min(100, 100*both/max(1, least))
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
