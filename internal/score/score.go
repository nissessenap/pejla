// Package score turns a report into what the pages show: how healthy the code is, and which files to start with.
// The formulas are in docs/server.md.
package score

import (
	"cmp"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
)

// Version goes up when the same report gives other numbers. The server then works them out again.
const Version = 2

// These say how fast a score falls. They are guesses, see docs/server.md.
const (
	categoryScale = 10
	totalScale    = 20
	fileScale     = 4
)

// Categories are in the order that they are shown.
var Categories = []string{
	format.Complexity, format.Cognitive, format.Nesting, format.Arguments, format.Length, format.Conditional, format.FileLength, format.Copy, format.Similar,
}

// Health is what the score comes from. Tests are left out, and accepted problems are not.
type Health struct {
	Functions int
	Costs     map[string]float64 // for each category that was measured, also if it's 0
}

// Of gives the health of all code in the report.
func Of(report *format.Report) Health {
	h := Health{Costs: map[string]float64{}}
	for _, f := range report.Functions {
		if IsTest(f.File) {
			continue
		}
		h.Functions++
		h.Costs[format.Copy] += 0
		h.Costs[format.Similar] += 0
		if path.Ext(f.File) != ".scala" {
			h.Costs[format.FileLength] += 0 // measured in the other languages
		}
		for rule := range f.Values {
			if rule != format.Cognitive { // it has no limit yet, so it would always look healthy
				h.Costs[rule] += 0
			}
		}
	}
	for _, p := range report.Problems {
		if slices.ContainsFunc(p.Places, notTest) {
			h.Costs[p.Rule] += cost(p)
		}
	}
	return h
}

// Total is from 1 to 10, where 10 is no problems. Without functions there is no score.
func (h Health) Total() (score float64, ok bool) {
	sum := 0.0
	for _, c := range h.Costs {
		sum += c
	}
	return h.score(sum, totalScale), h.Functions > 0
}

// Category is like Total, for the problems of one kind. It is not ok if that wasn't measured.
func (h Health) Category(rule string) (score float64, ok bool) {
	c, measured := h.Costs[rule]
	return h.score(c, categoryScale), measured && h.Functions > 0
}

// Worst gives the category with the lowest score, or "" if there are no problems.
func (h Health) Worst() string {
	worst, highest := "", 0.0
	for _, rule := range Categories {
		if h.Costs[rule] > highest {
			worst, highest = rule, h.Costs[rule]
		}
	}
	return worst
}

func (h Health) score(cost, scale float64) float64 {
	per100 := 100 * cost / math.Max(1, float64(h.Functions))
	return 1 + 9/(1+per100/scale)
}

// cost is a little for being a problem at all, and more the further it is over the limit.
func cost(p format.Problem) float64 {
	return 0.25 + float64(p.Value-p.Limit)/float64(p.Limit)
}

// testInTypeScript has what Jest and Vitest look for, and Playwright and Cypress.
var testInTypeScript = regexp.MustCompile(`(?:\.(?:test|spec|cy)|(?:^|/)__tests__/.*)\.[cm]?tsx?$`)

// IsTest says if the file only has tests. For all but Go it is a guess from what is usual, as it is up to the tool that runs them.
func IsTest(file string) bool {
	switch path.Ext(file) {
	case ".py":
		return isPythonTest.MatchString(file)
	case ".scala":
		return strings.Contains("/"+file, "/src/test/")
	}
	return strings.HasSuffix(file, "_test.go") || testInTypeScript.MatchString(file)
}

// isPythonTest is for the names that pytest looks for, and folders for tests.
var isPythonTest = regexp.MustCompile(`(^|/)(tests?/.*|test_[^/]*|[^/]*_test|conftest)\.py$`)

func notTest(p format.Place) bool { return !IsTest(p.File) }

// File is one with something to fix: problems that nobody accepted. It isn't a test.
type File struct {
	Name     string
	Cost     float64
	Commits  int // in the last 12 months
	Problems []format.Problem
}

// Weight is what the files are ordered by. Bad code that nobody changes gets 0.
func (f File) Weight() float64 { return f.Cost * float64(f.Commits) }

// ToFix gives the files with something to fix, and first those where it matters most. A copy is in only one of its files: the
// one that changes most.
func ToFix(document *format.Document, now time.Time) []File { return ToFixIn(document, "", now) }

// ToFixIn is ToFix for only the files in a folder, such as internal/server/, or all if it's empty.
func ToFixIn(document *format.Document, folder string, now time.Time) []File {
	commits := commitsSince(document.Churn, Since(now))
	byName := map[string]*File{}
	for _, p := range document.Report.Problems {
		accepted, _ := p.Accepted()
		name := mostChanged(p.Places, folder, commits)
		if accepted || name == "" {
			continue
		}
		if byName[name] == nil {
			byName[name] = &File{Name: name, Commits: commits[name]}
		}
		byName[name].Cost += cost(p)
		byName[name].Problems = append(byName[name].Problems, p)
	}
	files := make([]File, 0, len(byName))
	for _, f := range byName {
		files = append(files, *f)
	}
	slices.SortFunc(files, func(a, b File) int {
		return cmp.Or(cmp.Compare(b.Weight(), a.Weight()), cmp.Compare(b.Cost, a.Cost), strings.Compare(a.Name, b.Name))
	})
	return files
}

func commitsSince(churn []format.Churn, since string) map[string]int {
	commits := map[string]int{}
	for _, c := range churn {
		for month, n := range c.Commits {
			if month >= since {
				commits[c.File] += n
			}
		}
	}
	return commits
}

// Since is the first of the months that count, as it is written in Churn.
func Since(now time.Time) string { return format.FirstMonth(now).Format(format.Month) }

// mostChanged gives the first of those in the folder with the most commits, or "" if there are only tests.
func mostChanged(places []format.Place, folder string, commits map[string]int) string {
	name := ""
	for _, p := range places {
		if IsTest(p.File) || !strings.HasPrefix(p.File, folder) {
			continue
		}
		if name == "" || commits[p.File] > commits[name] {
			name = p.File
		}
	}
	return name
}

// Measured is a file with code that pejla measured. It isn't a test.
type Measured struct {
	Name    string
	Lines   int // to the end of the last function or problem, as the report doesn't have the length of the file
	Commits int // in the last 12 months
	// Problems are those that nobody accepted. A copy counts in all of its files, unlike in ToFix.
	Problems int
	Score    float64 // as OfFile gives it, so also from the accepted ones
}

// OfFile is from 1 to 10, like that of a repo, but the size of the file doesn't matter. The problems are all in it, also accepted ones.
func OfFile(problems []format.Problem) float64 {
	sum := 0.0
	for _, p := range problems {
		sum += cost(p)
	}
	return fileScore(sum)
}

func fileScore(cost float64) float64 { return 1 + 9/(1+cost/fileScale) }

// Files gives all of them, and first those that change most.
func Files(document *format.Document, now time.Time) []Measured {
	lines, problems, costs := map[string]int{}, map[string]int{}, map[string]float64{}
	for _, f := range document.Report.Functions {
		lines[f.File] = max(lines[f.File], f.LastLine)
	}
	for _, p := range document.Report.Problems {
		accepted, _ := p.Accepted()
		in := map[string]bool{}
		for _, place := range p.Places {
			lines[place.File] = max(lines[place.File], place.LastLine)
			in[place.File] = true
		}
		for name := range in {
			costs[name] += cost(p)
			if !accepted {
				problems[name]++
			}
		}
	}
	commits := commitsSince(document.Churn, Since(now))
	files := make([]Measured, 0, len(lines))
	for name, n := range lines {
		if !IsTest(name) {
			files = append(files, Measured{name, n, commits[name], problems[name], fileScore(costs[name])})
		}
	}
	slices.SortFunc(files, func(a, b Measured) int {
		return cmp.Or(cmp.Compare(b.Commits, a.Commits), cmp.Compare(b.Lines, a.Lines), strings.Compare(a.Name, b.Name))
	})
	return files
}
