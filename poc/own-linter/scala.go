package main

import (
	"slices"
	"strings"
	"unicode"
)

// Scala, with tree-sitter, and the rules of our Scalafix rule.

func readScala(t *tree) *node { return scalaNode(t, nil) }

func scalaNode(t, parent *tree) *node {
	n := &node{}
	switch t.kind {
	case "annotation":
		return n
	case "function_definition", "function_declaration":
		n.fn = scalaFunction(t)
	case "if_expression":
		n.adds, n.level, n.apart = 1, true, true
	case "while_expression", "do_while_expression":
		n.adds, n.level = 1, true
	case "for_expression":
		n.apart = true
		if !t.has("yield") {
			n.adds, n.level = 1, true
		}
	case "enumerator":
		for _, c := range t.in {
			if c.kind == "guard" {
				n.adds++
			}
		}
	case "match_expression", "try_expression":
		n.level, n.apart = true, true
	case "case_clause", "catch_clause":
		if t.has("case") && (t.has("guard") || !matchesAll(t.get("pattern"))) {
			n.adds = 1
		}
	case "case_block", "indented_cases":
		if parent != nil && parent.kind != "match_expression" && parent.kind != "catch_clause" {
			n.apart = true
			n.level = t.count("case_clause") > 1
		}
	case "lambda_expression", "block", "indented_block", "template_body", "with_template_body":
		n.apart = true
	case "infix_expression":
		n.logic = isLogic(t.get("operator"))
	case "call_expression":
		if f := t.get("function"); f != nil && f.kind == "field_expression" {
			n.logic = isLogic(f.get("field"))
		}
	case "operator_identifier":
		if isLogic(t) && parent.kind != "infix_pattern" && t.field != "name" {
			n.adds = 1
		}
	}
	if startsExpression(parent) && t.kind != "wildcard" && hasPlaceholder(t) {
		n.apart = true // _.a && _.b is a function
	}
	for _, c := range t.in {
		child := scalaNode(c, t)
		child.flat = isFlat(t, c)
		n.in = append(n.in, child)
	}
	return n
}

func isFlat(t, c *tree) bool {
	switch t.kind {
	case "if_expression":
		return c.field == "condition" || c.field == "alternative" && c.inside("parenthesized_expression", "indented_block").kind == "if_expression"
	case "while_expression", "do_while_expression":
		return c.field == "condition"
	case "match_expression":
		return c.field == "value"
	case "for_expression":
		return c.field != "body"
	}
	return false
}

func isLogic(t *tree) bool { return t != nil && (t.text == "&&" || t.text == "||") }

func matchesAll(p *tree) bool {
	if p == nil {
		return false
	}
	p = p.inside("parenthesized_pattern", "tuple_pattern")
	switch {
	case p.kind == "wildcard":
		return true
	case p.kind == "identifier":
		first := []rune(p.text)[0]
		return first == '_' || unicode.IsLower(first)
	case p.kind == "capture_pattern":
		return matchesAll(p.get("pattern"))
	}
	return false
}

// startsExpression is for the places where Scala puts the function around an _.
func startsExpression(parent *tree) bool {
	return parent != nil && slices.Contains([]string{"arguments", "parenthesized_expression", "block", "indented_block", "val_definition"}, parent.kind)
}

func hasPlaceholder(t *tree) bool {
	return slices.ContainsFunc(t.in, func(c *tree) bool {
		if c.kind == "wildcard" {
			return !strings.Contains(t.kind, "pattern") && !strings.Contains(t.kind, "type") &&
				!slices.Contains([]string{"binding", "case_clause", "enumerator", "lambda_expression"}, t.kind)
		}
		if startsExpression(t) || t.kind == "case_block" || t.kind == "template_body" {
			return false
		}
		return hasPlaceholder(c)
	})
}

func scalaFunction(t *tree) *function {
	f := &function{Last: t.last}
	for _, c := range t.in {
		if c.kind != "annotation" && !c.isComment() && !c.empty {
			f.First, f.Column = c.line, c.col
			break
		}
	}
	if name := t.get("name"); name != nil {
		f.Name = name.text
	}
	for _, clause := range t.in {
		if clause.kind == "parameters" && !clause.has("implicit", "using") {
			f.Arguments += clause.count("parameter")
		}
	}
	for _, c := range t.in {
		if c.kind == "modifiers" && c.has("override") {
			f.Arguments = -1
		}
	}
	if body := t.get("body"); body != nil {
		body = body.inside("indented_block") // around braces on a line of their own
		in := []*tree{body}
		if (body.kind == "block" || body.kind == "case_block") && len(body.in) > 1 && body.in[0].kind == "{" {
			in = body.in[1 : len(body.in)-1]
		}
		lines := map[int]bool{}
		for _, c := range in {
			addLines(c, lines)
		}
		f.Length = len(lines)
	}
	return f
}

func addLines(t *tree, lines map[int]bool) {
	switch {
	case t.isComment() || t.empty:
	case len(t.in) == 0 || t.isText():
		for l := t.line; l <= t.last; l++ {
			lines[l] = true
		}
	default:
		for _, c := range t.in {
			addLines(c, lines)
		}
	}
}
