package typescript

import (
	"slices"

	tsc "github.com/microsoft/TypeScript/tsc/pejla"
)

// How to count is described in docs/reference/counting-rules.md.

// parts gives the children that belong to the same function as n. What is outside a function in it, such as its decorators, does too. The value
// of a property in a class, and a static block, are like functions of their own.
func parts(n *tsc.Node) []*tsc.Node {
	var all []*tsc.Node
	for _, c := range children(n) {
		switch {
		case isFunction(c) || tsc.IsPropertyDeclaration(c):
			all = append(all, outside(c)...)
		case !tsc.IsClassStaticBlockDeclaration(c):
			all = append(all, c)
		}
	}
	return all
}

// outside gives the parts of a function or a property that are read where it is declared.
func outside(n *tsc.Node) []*tsc.Node {
	all := slices.Clone(n.Decorators())
	if name := n.Name(); name != nil {
		all = append(all, name)
	}
	return all
}

// inside gives the others.
func (f function) inside() []*tsc.Node {
	out := outside(f.Node)
	return slices.DeleteFunc(parts(f.Node), func(c *tsc.Node) bool { return slices.Contains(out, c) })
}

func (f function) complexity() int {
	total := 1
	for _, c := range f.inside() {
		total += branches(c)
	}
	return total
}

func branches(n *tsc.Node) int {
	total := 0
	if isBranch(n) {
		total++
	}
	for _, c := range parts(n) {
		total += branches(c)
	}
	return total
}

func isBranch(n *tsc.Node) bool {
	switch n.Kind {
	case tsc.KindIfStatement, tsc.KindWhileStatement, tsc.KindDoStatement, tsc.KindForStatement, tsc.KindForInStatement, tsc.KindForOfStatement,
		tsc.KindCaseClause, tsc.KindCatchClause, tsc.KindConditionalExpression:
		return true
	case tsc.KindPropertyAccessExpression, tsc.KindElementAccessExpression, tsc.KindCallExpression:
		return n.QuestionDotToken() != nil
	case tsc.KindBinaryExpression:
		sign := n.AsBinaryExpression().OperatorToken.Kind
		return tsc.IsLogicalOrCoalescingBinaryOperator(sign) || tsc.IsLogicalOrCoalescingAssignmentOperator(sign) || isDefault(n)
	case tsc.KindParameter, tsc.KindBindingElement:
		return n.Initializer() != nil // a default value
	case tsc.KindShorthandPropertyAssignment:
		return n.AsShorthandPropertyAssignment().ObjectAssignmentInitializer != nil
	}
	return false
}

// isDefault is for the a = 1 in [a = 1] = b, which only is a value if there is no other.
func isDefault(n *tsc.Node) bool {
	if n.AsBinaryExpression().OperatorToken.Kind != tsc.KindEqualsToken {
		return false
	}
	in := n.Parent
	if in.Kind == tsc.KindPropertyAssignment {
		in = in.Parent
	}
	return (in.Kind == tsc.KindArrayLiteralExpression || in.Kind == tsc.KindObjectLiteralExpression) && tsc.IsAssignmentTarget(in)
}

// nesting gives the depth, and the first line that is that deep.
func (f function) nesting() (deepest, line int) {
	var visit func(n *tsc.Node, depth int)
	visit = func(n *tsc.Node, depth int) {
		if isLevel(n) {
			depth++
			if depth > deepest {
				deepest, line = depth, f.source.line(start(f.source.code, n))
			}
		}
		for _, c := range parts(n) {
			visit(c, depth)
		}
	}
	for _, c := range f.inside() {
		visit(c, 0)
	}
	return deepest, line
}

// isLevel is not for an else if, which is as deep as its if.
func isLevel(n *tsc.Node) bool {
	switch n.Kind {
	case tsc.KindIfStatement:
		return n.Parent.Kind != tsc.KindIfStatement || n.Parent.AsIfStatement().ElseStatement != n
	case tsc.KindWhileStatement, tsc.KindDoStatement, tsc.KindForStatement, tsc.KindForInStatement, tsc.KindForOfStatement,
		tsc.KindSwitchStatement, tsc.KindTryStatement, tsc.KindWithStatement:
		return true
	}
	return false
}

// conditional gives the most && and || in one expression, also in the arguments of a call, and the first line that has that many.
func (f function) conditional() (longest, line int) {
	for _, c := range f.inside() {
		if _, most, at := f.logicIn(c); most > longest {
			longest, line = most, at
		}
	}
	return longest, line
}

// logicIn gives the signs in the expression that n is a part of, and the most in any expression inside n.
func (f function) logicIn(n *tsc.Node) (signs, longest, line int) {
	for _, c := range parts(n) {
		inside, most, at := f.logicIn(c)
		if !standsAlone(c) {
			signs += inside
		}
		if most > longest {
			longest, line = most, at
		}
	}
	if tsc.IsBinaryExpression(n) && tsc.IsLogicalBinaryOperator(n.AsBinaryExpression().OperatorToken.Kind) {
		signs++
		if signs >= longest {
			longest, line = signs, f.source.line(start(f.source.code, n))
		}
	}
	return signs, longest, line
}

// standsAlone is for what Go would have in a statement of its own, so it's not a part of the expression around it.
func standsAlone(n *tsc.Node) bool {
	switch n.Kind {
	case tsc.KindConditionalExpression, tsc.KindClassExpression, tsc.KindJsxElement, tsc.KindJsxSelfClosingElement, tsc.KindJsxFragment, tsc.KindJsxExpression:
		return true
	}
	return false
}

// length is the number of lines with code in the body, without its own braces or parentheses.
func (f function) length() int {
	body := f.Body()
	for tsc.IsParenthesizedExpression(body) {
		body = body.Expression()
	}
	first, last := start(f.source.code, body), body.End()
	if tsc.IsBlock(body) {
		first, last = first+1, last-1
	}
	lines := map[int]bool{}
	for _, p := range f.source.piecesFrom(first) {
		if p.Offset >= last {
			break
		}
		if p.IsToken {
			addLines(lines, p)
		}
	}
	return len(lines)
}
