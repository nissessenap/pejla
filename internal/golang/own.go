package golang

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/NissesSenap/pejla/internal/format"
)

// addOwn adds the values that revive doesn't give.
func (s *source) addOwn(tree *ast.File, pos position) {
	for _, sp := range s.spans {
		if !sp.declared {
			continue
		}
		at := hit{offset: sp.start, line: sp.firstLine, endLine: sp.firstLine, last: sp.lastLine, ours: true}
		if sp.length == 1 { // to get a 1 the limit would have to be 0, which turns the rule off
			at.rule, at.value = format.Length, 1
			sp.hits = append(sp.hits, at)
		}
		if sp.unnamed { // revive counts parameters without names as 0
			at.rule, at.value = format.Arguments, len(sp.parameters)
			sp.hits = append(sp.hits, at)
		}
	}
	s.addConditionals(tree, pos)
}

// addConditionals counts the && and || in each whole condition, also those in parentheses or in the
// arguments of a call. A function inside a condition has its own.
func (s *source) addConditionals(root ast.Node, pos position) {
	ast.Inspect(root, func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok || !isLogic(e) {
			return true
		}
		start := pos(e.Pos())
		h := hit{rule: format.Conditional, offset: start.Offset, line: start.Line, endLine: start.Line, last: start.Line, ours: true}
		h.value = s.countLogic(e, pos)
		sp := s.spanAt(start.Offset)
		if sp == nil {
			sp = s.whole
		}
		sp.hits = append(sp.hits, h)
		return false
	})
}

func (s *source) countLogic(condition ast.Expr, pos position) int {
	count := 0
	ast.Inspect(condition, func(n ast.Node) bool {
		if f, ok := n.(*ast.FuncLit); ok {
			s.addConditionals(f.Body, pos)
			return false
		}
		if e, ok := n.(ast.Expr); ok && isLogic(e) {
			count++
		}
		return true
	})
	return count
}

func isLogic(e ast.Expr) bool {
	b, ok := e.(*ast.BinaryExpr)
	return ok && slices.Contains([]token.Token{token.LAND, token.LOR}, b.Op)
}
