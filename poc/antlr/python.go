package main

import (
	"errors"
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	"antlrgo/pypar"
)

// Python, with ANTLR's public grammar for Python 3.15, and ruff's rule for complexity.

type stopAtFirst struct {
	*antlr.DefaultErrorListener
	err error
}

func (s *stopAtFirst) SyntaxError(_ antlr.Recognizer, _ any, line, _ int, msg string, _ antlr.RecognitionException) {
	if s.err == nil {
		s.err = fmt.Errorf("syntax error, line %d: %s", line, msg)
	}
}

func parsePython(code []byte) (tree antlr.Tree, err error) {
	defer func() { // the grammar's own Go code can panic on broken code
		if r := recover(); r != nil {
			tree, err = nil, fmt.Errorf("syntax error: %v", r)
		}
	}()
	errs := &stopAtFirst{}
	lexer := pypar.NewPythonLexer(antlr.NewInputStream(string(code)))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := pypar.NewPythonParser(antlr.NewCommonTokenStream(lexer, 0))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	t := p.File_input()
	if t == nil {
		return nil, errors.New("no tree")
	}
	return t, errs.err
}

func pythonNode(t antlr.Tree, lastCase bool) *node {
	n := &node{}
	switch t := t.(type) {
	case *pypar.Function_def_rawContext:
		name := t.Name().GetStart()
		n.fn = &function{Name: name.GetText(), First: name.GetLine(), Column: name.GetColumn() + 1, Last: t.GetStop().GetLine()}
		n.adds, n.joins = 1, true
	case *pypar.If_stmtContext, *pypar.For_stmtContext, *pypar.While_stmtContext:
		n.adds, n.level = 1, true
	case *pypar.Elif_stmtContext, *pypar.Except_blockContext, *pypar.Except_star_blockContext:
		n.adds = 1
	case *pypar.Try_stmtContext, *pypar.Match_stmtContext:
		n.level = true
	case *pypar.Else_blockContext:
		if _, ok := t.GetParent().(*pypar.Try_stmtContext); ok {
			n.adds = 1
		}
	case *pypar.Case_blockContext:
		if !lastCase || t.Guard() != nil || !matchesAll(t.Patterns()) {
			n.adds = 1
		}
	}
	for i, c := range t.GetChildren() {
		last := i == t.GetChildCount()-2 // before the DEDENT
		n.in = append(n.in, pythonNode(c, last))
	}
	return n
}

// matchesAll is for `case _` and `case x`. The grammar wraps a pattern in many rules with one thing in each.
func matchesAll(t antlr.Tree) bool {
	for t.GetChildCount() == 1 {
		switch t.(type) {
		case *pypar.Wildcard_patternContext, *pypar.Pattern_capture_targetContext:
			return true
		}
		t = t.GetChild(0)
	}
	return false
}
