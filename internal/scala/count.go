package scala

import (
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/NissesSenap/pejla/internal/syntax"
)

// How to count is described in docs/reference/counting-rules.md.

// own gives the parts of n that don't belong to another function or an annotation.
func own(n *syntax.Node) []*syntax.Node {
	return slices.DeleteFunc(slices.Clone(n.Children), func(c *syntax.Node) bool { return isFunction(c) || c.Kind == "annotation" })
}

func (f function) complexity() int {
	total := 1
	for _, c := range own(f.Node) {
		if c.Field != "name" { // a function can be called &&
			total += branches(c)
		}
	}
	return total
}

func branches(n *syntax.Node) int {
	total := 0
	if isBranch(n) {
		total++
	}
	for _, c := range own(n) {
		total += branches(c)
	}
	return total
}

func isBranch(n *syntax.Node) bool {
	switch n.Kind {
	case "if_expression", "while_expression", "do_while_expression", "for_expression":
		return !isYield(n)
	case "guard":
		return n.Parent.Kind == "enumerator"
	case "case_clause", "catch_clause": // catch case, without a block, has the pattern itself
		return canFail(n)
	case "operator_identifier", "identifier": // the second in backticks
		return isLogicName(n) && !slices.Contains([]string{"infix_pattern", "infix_type"}, n.Parent.Kind)
	}
	return false
}

// canFail says if a case doesn't match everything.
func canFail(n *syntax.Node) bool {
	pattern := n.Get("pattern")
	if pattern == nil {
		return false
	}
	return n.Child("guard") != nil || !matchesAll(pattern)
}

// isYield is for a for that gives a value. That is map and flatMap, and no loop.
func isYield(n *syntax.Node) bool { return n.Child("yield") != nil }

func isLogicName(n *syntax.Node) bool {
	return slices.Contains([]string{"&&", "||", "`&&`", "`||`"}, n.Text)
}

// matchesAll is for a pattern that is only a new name, or _.
func matchesAll(pattern *syntax.Node) bool {
	switch pattern.Kind {
	case "wildcard":
		return true
	case "identifier": // with a big letter or in backticks it's something that exists
		first, _ := utf8.DecodeRuneInString(pattern.Text)
		return first == '_' || unicode.IsLower(first)
	case "capture_pattern":
		return matchesAll(pattern.Get("pattern"))
	case "tuple_pattern":
		inside := namedChildren(pattern)
		return len(inside) == 1 && matchesAll(inside[0])
	}
	return false
}

func namedChildren(n *syntax.Node) []*syntax.Node {
	return slices.DeleteFunc(slices.Clone(n.Children), func(c *syntax.Node) bool { return !c.Named })
}

// nesting gives the depth, and the first line that is that deep.
func (f function) nesting() (deepest, line int) {
	var visit func(n *syntax.Node, depth int)
	visit = func(n *syntax.Node, depth int) {
		inside := depth
		if isLevel(n) {
			inside++
		}
		if inside > deepest {
			deepest, line = inside, lineOf(n)
		}
		for _, c := range own(n) {
			if isBeside(n, c) {
				visit(c, depth)
			} else {
				visit(c, inside)
			}
		}
	}
	for _, c := range own(f.Node) {
		visit(c, 0)
	}
	return deepest, line
}

func isLevel(n *syntax.Node) bool {
	switch n.Kind {
	case "if_expression", "while_expression", "do_while_expression", "for_expression":
		return !isYield(n)
	case "match_expression", "try_expression":
		return true
	case "case_block", "indented_cases": // a function with several cases. With one it only takes something apart
		return n.Parent.Kind != "match_expression" && n.Parent.Kind != "catch_clause" && len(namedChildren(n)) > 1
	}
	return false
}

// lineOf is where to look. A match starts with its value, which can be a long chain of calls. Cases without braces start on the
// line below the call that they are for.
func lineOf(n *syntax.Node) int {
	if word := n.Child("match"); word != nil {
		return word.FirstLine
	}
	if n.Parent.Kind == "colon_argument" {
		call := n.Parent.Parent.Children
		return call[slices.Index(call, n.Parent)-1].LastLine
	}
	return n.FirstLine
}

// isBeside is for what an if, a loop or a match looks at, which is not inside it. An else if is as deep as its if.
func isBeside(block, child *syntax.Node) bool {
	switch block.Kind {
	case "if_expression":
		return child.Field == "condition" || child.Field == "alternative" && unwrap(child).Kind == "if_expression"
	case "while_expression", "do_while_expression":
		return child.Field == "condition"
	case "match_expression":
		return child.Field == "value"
	case "for_expression":
		return child.Field != "body"
	}
	return false
}

// unwrap takes away parentheses, and the indentation of a single expression on lines of its own.
func unwrap(n *syntax.Node) *syntax.Node {
	for n.Kind == "parenthesized_expression" || n.Kind == "indented_block" {
		inside := namedChildren(n)
		if len(inside) != 1 {
			break
		}
		n = inside[0]
	}
	return n
}

// conditional gives the most && and || in one expression, also in the arguments of a call, and the first line that has
// that many.
func (f function) conditional() (longest, line int) {
	_, longest, line = logicIn(f.Node)
	return longest, line
}

// logicIn gives the signs in the expression that n is a part of, and the most in any expression inside n.
func logicIn(n *syntax.Node) (signs, longest, line int) {
	for _, c := range own(n) {
		inside, most, at := logicIn(c)
		if !isCode(c) {
			signs += inside
		}
		if most > longest {
			longest, line = most, at
		}
	}
	if isLogic(n) {
		signs++
		if signs >= longest {
			longest, line = signs, n.FirstLine
		}
	}
	return signs, longest, line
}

// isLogic is for a && b, and the same as a call: a.&&(b).
func isLogic(n *syntax.Node) bool {
	switch n.Kind {
	case "infix_expression":
		return isLogicName(n.Get("operator"))
	case "call_expression":
		called := n.Get("function")
		return called.Kind == "field_expression" && isLogicName(called.Get("field"))
	}
	return false
}

// codeKinds are what Go would have in a function or a statement of its own, so not a part of the expression around it.
var codeKinds = []string{
	"block", "indented_block", "case_block", "indented_cases", "colon_argument", "lambda_expression", "template_body", "with_template_body",
	"if_expression", "match_expression", "try_expression", "for_expression",
}

func isCode(n *syntax.Node) bool { return slices.Contains(codeKinds, n.Kind) || isShortLambda(n) }

// isShortLambda is for one written with _, such as (_ && a). It's the smallest expression around the _ that stands on its own.
func isShortLambda(n *syntax.Node) bool {
	return standsAlone(n) && n.Kind != "wildcard" && hasPlaceholder(n)
}

func standsAlone(n *syntax.Node) bool {
	switch n.Parent.Kind {
	case "arguments", "parenthesized_expression", "tuple_expression":
		return n.Named
	case "assignment_expression":
		return n.Field == "right"
	}
	return false
}

// hasPlaceholder looks for a _ that doesn't belong to a smaller expression in n.
func hasPlaceholder(n *syntax.Node) bool {
	return slices.ContainsFunc(own(n), func(c *syntax.Node) bool {
		switch {
		case c.Kind == "wildcard":
			return n.Kind != "vararg" && n.Kind != "method_value" // f(all: _*) and f _
		case c.Kind == "type_arguments" || c.Field == "type" || slices.Contains(codeKinds, c.Kind):
			return false
		}
		return !standsAlone(c) && hasPlaceholder(c) // one that stands alone has the _ to itself
	})
}

// length is the number of lines with code in the body.
func (f function) length() int {
	lines := map[int]bool{}
	for _, part := range insideOf(f.Get("body")) {
		part.CodeLines(lines)
	}
	return len(lines)
}

// insideOf gives what is in the body, without its own braces or parentheses.
func insideOf(body *syntax.Node) []*syntax.Node {
	if body == nil {
		return nil
	}
	if body.Kind == "indented_block" {
		if inside := namedChildren(body); len(inside) == 1 && inside[0].Kind == "block" { // the brace is on a line of its own
			body = inside[0]
		}
	}
	switch body.Kind {
	case "block", "case_block", "parenthesized_expression":
		return body.Children[1 : len(body.Children)-1]
	}
	return []*syntax.Node{body}
}
