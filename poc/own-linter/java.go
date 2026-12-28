package main

// Java, with tree-sitter, and Checkstyle's rule for complexity.

func readJava(t *tree) *node {
	n := &node{}
	switch t.kind {
	case "method_declaration", "constructor_declaration", "compact_constructor_declaration":
		n.fn = &function{Name: t.get("name").text, First: t.line, Column: t.col, Last: t.last}
	case "if_statement", "for_statement", "enhanced_for_statement", "while_statement", "do_statement", "switch_expression":
		n.level = true
		if t.kind != "switch_expression" {
			n.adds = 1
		}
	case "catch_clause", "ternary_expression", "guard":
		n.adds = 1
	case "switch_label":
		if t.has("case") {
			n.adds = 1
		}
	case "binary_expression":
		if isLogic(t.get("operator")) {
			n.adds, n.logic = 1, true
		}
	case "lambda_expression":
		n.apart = true
	}
	for _, c := range t.in {
		n.in = append(n.in, readJava(c))
	}
	return n
}
