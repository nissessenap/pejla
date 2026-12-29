package server

import (
	"cmp"
	"slices"

	"github.com/NissesSenap/pejla/internal/format"
)

// mostFunctions is how many of a file's functions are shown.
const mostFunctions = 5

// functions shows which parts of a file change most.
type functions struct {
	Top  []functionSpot
	Rest int // how many more there are
	Most int // commits to any of those
}

type functionSpot struct {
	Name, Link string
	Complexity int
	Measured   bool // if it has a complexity
	Commits    int
	Bad        bool // it has a problem that nobody accepted
	Width      float64
}

// widestFunction leaves room for the number after the bar, in percent.
const widestFunction = 85

// functionsOf gives nil if the report is too old to know, or if none of them changed.
func functionsOf(report *format.Report, file string, link func(file string, line int) string) *functions {
	if report.Format < 5 {
		return nil
	}
	all := functionsIn(report, file)
	changed := 0
	for _, f := range all {
		if f.Commits > 0 {
			changed++
		}
	}
	if changed == 0 {
		return nil
	}
	bad := badIn(report, file)
	top := min(mostFunctions, changed)
	shown := &functions{Rest: len(all) - top}
	for _, f := range all[:top] {
		at := format.Place{Function: &f.Name, Column: f.Column}
		s := functionSpot{Name: at.FunctionName(), Link: link(file, f.FirstLine), Commits: f.Commits, Bad: bad[start{f.FirstLine, f.Column}]}
		s.Complexity, s.Measured = f.Values[format.Complexity]
		s.Width = tenth(widestFunction * float64(f.Commits) / float64(all[0].Commits))
		shown.Top = append(shown.Top, s)
	}
	if shown.Rest > 0 {
		shown.Most = all[top].Commits
	}
	return shown
}

// functionsIn gives those in the file, and first those that change most.
func functionsIn(report *format.Report, file string) []format.Function {
	var all []format.Function
	for _, f := range report.Functions {
		if f.File == file {
			all = append(all, f)
		}
	}
	slices.SortStableFunc(all, func(a, b format.Function) int { return cmp.Compare(b.Commits, a.Commits) })
	return all
}

// start is where a function starts in its file, which no other one does.
type start struct{ line, column int }

func badIn(report *format.Report, file string) map[start]bool {
	bad := map[start]bool{}
	for _, p := range report.Problems {
		accepted, _ := p.Accepted()
		for _, at := range p.Places {
			if !accepted && at.File == file && at.Function != nil {
				bad[start{at.FirstLine, at.Column}] = true
			}
		}
	}
	return bad
}
