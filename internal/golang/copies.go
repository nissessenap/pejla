package golang

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"

	"github.com/NissesSenap/pejla/internal/accept"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
)

// Generated says if the file has the comment that Go's generators write. It only reads the start of the file, and code
// that Go can't parse is not generated.
func Generated(code []byte) bool {
	tree, _ := parser.ParseFile(token.NewFileSet(), "", code, parser.PackageClauseOnly|parser.ParseComments)
	return tree != nil && ast.IsGenerated(tree)
}

// AcceptsCopies gives a function that says why lines, which are a copy of others or similar to them, are accepted. It gives nil if they aren't.
// When they go through several declarations, there must be a comment for each. That way a comment for one function
// doesn't hide the next one. Imports before them don't need any.
func AcceptsCopies(file files.File) (func(rule string, first, last int) *format.Accepted, error) {
	if !bytes.Contains(file.Code, []byte(accept.Word)) {
		return func(string, int, int) *format.Accepted { return nil }, nil
	}
	s, err := parse(file.Name, file.Code)
	if err != nil {
		return nil, err
	}
	if s.generated {
		return nil, errors.New("generated")
	}
	return func(rule string, first, last int) *format.Accepted {
		parts := copyIn(s.declarations, rule, first, last)
		if len(parts) == 0 {
			parts = copyIn(s.imports, rule, first, last)
		}
		return allAccepted(parts, s.acceptedByUs)
	}, nil
}

// lines are the first and last line of something.
type lines struct{ first, last int }

// copyIn gives the part of the copy that is in each of the declarations.
func copyIn(declarations []lines, rule string, first, last int) []hit {
	var parts []hit
	for _, d := range declarations {
		if d.first <= last && first <= d.last {
			parts = append(parts, hit{rule: rule, line: max(first, d.first), endLine: min(last, d.last)})
		}
	}
	return parts
}
