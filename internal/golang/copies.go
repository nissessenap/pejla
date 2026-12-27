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

// CopyFile answers questions about the copies in a file, and only parses it once.
type CopyFile struct {
	source    *source  // nil if nothing in the file can hide a copy, or if it doesn't parse
	unchecked bool     // it doesn't parse, or it's generated
	code      []string // its lines
}

func NewCopyFile(file files.File) *CopyFile {
	f := &CopyFile{code: strings.Split(strings.ReplaceAll(string(file.Code), "\r\n", "\n"), "\n")}
	if CanHide(file.Code) {
		s, err := parse(file.Name, file.Code)
		f.source, f.unchecked = s, err != nil || s.generated
	}
	return f
}

// Accepted says why the lines, which are a copy of others, are accepted, or gives nil if they aren't. When they go
// through several declarations, there must be a comment for each. That way a comment for one function doesn't hide the
// next one. Imports before them don't need any.
func (f *CopyFile) Accepted(first, last int) *format.Accepted {
	if f.source == nil {
		return nil
	}
	parts := copyIn(f.source.declarations, first, last)
	if len(parts) == 0 {
		parts = copyIn(f.source.imports, first, last)
	}
	return allAccepted(parts, f.source.acceptedByNolint) // revive says nothing about copies
}

// lines are the first and last line of something.
type lines struct{ first, last int }

// copyIn gives the part of the copy that is in each of the declarations.
func copyIn(declarations []lines, first, last int) []hit {
	var parts []hit
	for _, d := range declarations {
		if d.first <= last && first <= d.last {
			parts = append(parts, hit{rule: format.Copy, line: max(first, d.first), endLine: min(last, d.last)})
		}
	}
	return parts
}

// Hid says if the file, which is an old version, kept a copy from being listed. No line in the copy has changed since. now
// is the file that it is in.
func (f *CopyFile) Hid(at format.Place, now *CopyFile) bool {
	if f.unchecked {
		return true
	}
	if at.Accepted != nil {
		return false
	}
	code := now.code[at.FirstLine-1 : at.LastLine]
	before, after := placesOf(code, f.code), placesOf(code, now.code)
	accepted := func(first int) bool { return f.Accepted(first, first+len(code)-1) != nil }
	if len(before) != len(after) { // it can't be known which one it was, so show too much
		return len(before) == 0 || slices.ContainsFunc(before, accepted)
	}
	return accepted(before[slices.Index(after, at.FirstLine)])
}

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
