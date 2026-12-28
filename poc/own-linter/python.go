package main

// Python, with tree-sitter, and ruff's rule for complexity.

func readPython(t *tree) *node { return pythonNode(t, nil) }

func pythonNode(t, parent *tree) *node {
	n := &node{}
	switch t.kind {
	case "function_definition":
		name := t.get("name")
		n.fn = &function{Name: name.text, First: name.line, Column: name.col, Last: t.last}
		n.adds, n.joins = 1, true
	case "if_statement", "for_statement", "while_statement":
		n.adds, n.level = 1, true
	case "elif_clause", "except_clause", "except_group_clause":
		n.adds = 1
	case "try_statement", "match_statement":
		n.level = true
	case "else_clause":
		if parent.kind == "try_statement" {
			n.adds = 1
		}
	case "case_clause":
		if t.next || t.has("if_clause") || !pythonMatchesAll(t) {
			n.adds = 1
		}
	case "boolean_operator":
		n.logic = true
	case "lambda":
		n.apart = true
	}
	for _, c := range t.in {
		n.in = append(n.in, pythonNode(c, t))
	}
	return n
}

// pythonMatchesAll is for `case _` and `case x`.
func pythonMatchesAll(clause *tree) bool {
	var patterns []*tree
	for _, c := range clause.in {
		if c.kind == "case_pattern" {
			patterns = append(patterns, c)
		}
	}
	if len(patterns) != 1 || len(patterns[0].in) != 1 {
		return false
	}
	p := patterns[0].in[0]
	return p.kind == "_" || p.kind == "dotted_name" && len(p.in) == 1
}
