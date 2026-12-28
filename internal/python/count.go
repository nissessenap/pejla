package python

import (
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/syntax"
)

// How to count is described in docs/reference/counting-rules.md.

// own gives the parts of n that don't belong to another function or a decorator.
func own(n *syntax.Node) []*syntax.Node {
	return slices.DeleteFunc(slices.Clone(n.Children), func(c *syntax.Node) bool { return isFunction(c) || c.Kind == "decorator" })
}

func (f function) complexity() int { return 1 + branches(f.Node) }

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
	case "if_statement", "elif_clause", "while_statement", "for_statement", "except_clause", "conditional_expression", "boolean_operator":
		return true
	case "if_clause": // in a comprehension. The one of a case is counted with it
		return n.Parent.Kind != "case_clause"
	case "case_clause":
		return canFail(n)
	}
	return false
}

// canFail says if a case doesn't match everything.
func canFail(n *syntax.Node) bool {
	return n.Get("guard") != nil || n.Child(",") != nil || !matchesAll(n.Child("case_pattern"))
}

// matchesAll is for a pattern that is only a new name, or _.
func matchesAll(pattern *syntax.Node) bool {
	inside := pattern.NamedChildren()
	if len(inside) == 0 {
		return pattern.Text == "_"
	}
	switch pattern.Kind {
	case "dotted_name": // a.b is something that exists
		return len(inside) == 1
	case "case_pattern", "as_pattern":
		return matchesAll(inside[0])
	case "union_pattern": // Python only allows it last
		return matchesAll(pattern.Children[len(pattern.Children)-1])
	case "tuple_pattern": // (a), but not (a,) or (a, b)
		return pattern.Child(",") == nil && matchesAll(inside[0])
	}
	return false
}

// nesting gives the depth, and the first line that is that deep. An elif is as deep as its if.
func (f function) nesting() (deepest, line int) {
	var visit func(n *syntax.Node, depth int)
	visit = func(n *syntax.Node, depth int) {
		if isLevel(n) {
			depth++
		}
		if depth > deepest {
			deepest, line = depth, n.FirstLine
		}
		for _, c := range own(n) {
			visit(c, depth)
		}
	}
	visit(f.Node, 0)
	return deepest, line
}

func isLevel(n *syntax.Node) bool {
	switch n.Kind {
	case "if_statement", "while_statement", "for_statement", "try_statement", "match_statement":
		return true
	}
	return false
}

// conditional gives the most and and or in one expression, also in the arguments of a call, and the first line that has
// that many.
func (f function) conditional() (longest, line int) {
	_, longest, line = logicIn(f.Node)
	return longest, line
}

// logicIn gives the words in the expression that n is a part of, and the most in any expression inside n.
func logicIn(n *syntax.Node) (words, longest, line int) {
	for _, c := range own(n) {
		inside, most, at := logicIn(c)
		if !isCode(c) {
			words += inside
		}
		if most > longest {
			longest, line = most, at
		}
	}
	if n.Kind == "boolean_operator" {
		words++
		if words >= longest {
			longest, line = words, n.FirstLine
		}
	}
	return words, longest, line
}

// isCode is for what Go would have in a function or a statement of its own, so not a part of the expression around it.
func isCode(n *syntax.Node) bool {
	switch n.Kind {
	case "lambda", "conditional_expression", "list_comprehension", "set_comprehension", "dictionary_comprehension", "generator_expression":
		return true
	}
	return false
}

// length is the number of lines with code in the body. The text that describes a function or a class is no code.
func (f function) length() int {
	lines := map[int]bool{}
	codeLines(f.Get("body"), lines)
	return len(lines)
}

func codeLines(n *syntax.Node, lines map[int]bool) {
	if len(n.Children) == 0 || n.Kind == "string" {
		n.CodeLines(lines)
		return
	}
	for _, c := range n.Children {
		if !isDocstring(c) {
			codeLines(c, lines)
		}
	}
}

// isDocstring is for a string that is the first statement in a function or a class. It can have parentheses around it.
func isDocstring(n *syntax.Node) bool {
	block := n.Parent
	if n.Kind != "expression_statement" || block.Kind != "block" || !isDefinition(block.Parent) {
		return false
	}
	return block.Children[0] == n && isOnlyText(n)
}

func isOnlyText(n *syntax.Node) bool {
	inside := n.NamedChildren()
	if len(inside) != 1 || n.Child(",") != nil {
		return false
	}
	return isText(inside[0]) || inside[0].Kind == "parenthesized_expression" && isOnlyText(inside[0])
}

// isText is not for bytes or a string with code in it, which Python doesn't take as a description.
func isText(n *syntax.Node) bool {
	switch n.Kind {
	case "string":
		prefix, _, _ := strings.Cut(strings.ReplaceAll(n.Text, "'", `"`), `"`)
		return !strings.ContainsAny(prefix, "bBfFtT")
	case "concatenated_string":
		return !slices.ContainsFunc(n.NamedChildren(), func(c *syntax.Node) bool { return c.Kind == "string" && !isText(c) })
	}
	return false
}

func isDefinition(n *syntax.Node) bool { return isFunction(n) || n.Kind == "class_definition" }
