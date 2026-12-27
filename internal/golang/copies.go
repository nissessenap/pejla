package golang

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
)

// Generated says if the file has the comment that Go's generators write. It only reads the start of the file, and code
// that Go can't parse is not generated.
func Generated(code []byte) bool {
	tree, _ := parser.ParseFile(token.NewFileSet(), "", code, parser.PackageClauseOnly|parser.ParseComments)
	return tree != nil && ast.IsGenerated(tree)
}

// AcceptCopy says why the lines, which are a copy of others, are accepted, or gives nil if they aren't. When they go
// through several declarations, there must be a comment for each. That way a comment for one function doesn't hide the
// next one.
func AcceptCopy(file files.File, first, last int) *format.Accepted {
	if !CanHide(file.Code) {
		return nil
	}
	s, err := parse(file.Name, file.Code)
	if err != nil {
		return nil
	}
	var parts []hit
	for _, d := range s.declarations {
		if d.first <= last && first <= d.last {
			parts = append(parts, hit{rule: format.Copy, line: max(first, d.first), endLine: min(last, d.last)})
		}
	}
	return s.accepted(parts)
}

// lines are the first and last line of something.
type lines struct{ first, last int }

// HidCopy says if the old version of a file kept a copy from being listed, though no line in it has changed. now is the
// file that the copy is in.
func HidCopy(old, now files.File, at format.Place) bool {
	was, err := parse(old.Name, old.Code)
	if err != nil || was.generated {
		return true
	}
	if at.Accepted != nil {
		return false
	}
	code := linesOf(now.Code)[at.FirstLine-1 : at.LastLine]
	before, after := placesOf(code, linesOf(old.Code)), placesOf(code, linesOf(now.Code))
	accepted := func(first int) bool { return AcceptCopy(old, first, first+len(code)-1) != nil }
	if len(before) != len(after) { // it can't be known which one it was, so show too much
		return slices.ContainsFunc(before, accepted)
	}
	return accepted(before[slices.Index(after, at.FirstLine)])
}

func linesOf(code []byte) []string { return strings.Split(string(code), "\n") }

// placesOf gives the first line of each place that has the code.
func placesOf(code, all []string) []int {
	var places []int
	for i := range len(all) - len(code) + 1 {
		if slices.Equal(all[i:i+len(code)], code) {
			places = append(places, i+1)
		}
	}
	return places
}
