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

// AcceptsFewerCopies says if a comment in the old version accepted copies in code that no comment covers now. A change
// to that code can also be the reason, so it's sometimes true when nothing is lost.
func AcceptsFewerCopies(old, now files.File) bool {
	if !CanHide(old.Code) {
		return false
	}
	was, err := parse(old.Name, old.Code)
	if err != nil || was.generated {
		return true
	}
	is, err := parse(now.Name, now.Code)
	if err != nil {
		return true
	}
	covered := is.coveredForCopies()
	return slices.ContainsFunc(was.coveredForCopies(), func(code string) bool { return !slices.Contains(covered, code) })
}

// coveredForCopies gives the code that each comment accepts copies in, without the comment.
func (s *source) coveredForCopies() []string {
	all := strings.SplitAfter(string(s.code), "\n")
	var covered []string
	for _, n := range s.nolints {
		if n.accepts(format.Copy) == nil {
			continue
		}
		covered = append(covered, strings.Join(all[n.from-1:min(n.to, len(all))], ""))
	}
	return covered
}
