// Package python measures Python files.
package python

import (
	"errors"
	"fmt"
	"unicode/utf8"

	sitter "github.com/tree-sitter/go-tree-sitter"
	grammar "github.com/tree-sitter/tree-sitter-python/bindings/go"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/limits"
	"github.com/NissesSenap/pejla/internal/measure"
	"github.com/NissesSenap/pejla/internal/syntax"
)

// Language is Python 3.
var Language = measure.Language{Parser: "tree-sitter-python", Limits: limits.Python, Copies: copies.Python, Read: read, Continues: continues}

var parser = sitter.NewLanguage(grammar.Language())

// continues is described in measure.Language.
func continues(t copies.Piece, _ int) bool {
	switch t.Text {
	case ")", "]", "}", "elif", "else", "except", "finally":
		return true
	}
	return false
}

func read(file files.File) (*measure.File, error) {
	pieces, err := copies.Python.PiecesOf(file)
	if err != nil {
		return nil, err
	}
	root, err := parse(file.Code, pieces)
	if err != nil {
		return nil, err
	}
	comments := map[int]bool{} // not from the tree, as prepare takes them away
	for _, p := range pieces {
		if isComment(p) {
			comments[p.Line] = true
		}
	}
	_, lines := root.Lines()
	return &measure.File{Functions: functions(root), Comments: comments, Code: lines}, nil
}

func parse(code []byte, pieces []copies.Piece) (*syntax.Node, error) {
	if !utf8.Valid(code) {
		return nil, errors.New("not UTF-8, which is the only encoding that pejla reads")
	}
	prepared, err := prepare(code, pieces)
	if err != nil {
		return nil, err
	}
	root, err := syntax.Parse(parser, code, prepared)
	if err != nil {
		return nil, fmt.Errorf("%w. If Python can run it, it can be a known gap in docs/languages.md", err)
	}
	return root, check(root)
}

// check gives an error for what tree-sitter reads but Python 3 doesn't.
func check(n *syntax.Node) error {
	if isPython2(n) {
		return fmt.Errorf("%d:%d: this is Python 2, and pejla only reads Python 3", n.FirstLine, n.Column())
	}
	if n.Kind == "try_statement" && n.Child("except_clause") == nil && n.Child("finally_clause") == nil {
		return fmt.Errorf("%d:%d: a try without except or finally", n.FirstLine, n.Column())
	}
	for _, c := range n.Children {
		if err := check(c); err != nil {
			return err
		}
	}
	return nil
}

func isPython2(n *syntax.Node) bool {
	switch n.Kind {
	case "print_statement", "exec_statement": // print >>a, b is valid, but does something else
		return n.Child("chevron") == nil
	case "expression_list": // raise A, "b"
		return n.Parent.Kind == "raise_statement"
	case "tuple_pattern": // def f((a, b))
		return n.Parent.Kind == "parameters" || n.Parent.Kind == "lambda_parameters"
	}
	return false
}
