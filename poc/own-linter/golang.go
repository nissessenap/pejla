package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// Go, with Go's own parser, and revive's rules.

func readGo(name string, code []byte) (*node, error) {
	fset := token.NewFileSet()
	tree, err := parser.ParseFile(fset, name, code, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil || ast.IsGenerated(tree) {
		return nil, err
	}
	at := func(p token.Pos) token.Position { return fset.PositionFor(p, false) }
	root := &node{}
	for _, d := range tree.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			n := goNode(d)
			n.fn = goFunction(d.Name.Name, d, at)
			n.fn.Arguments = d.Type.Params.NumFields()
			if d.Body != nil && len(d.Body.List) > 0 {
				n.fn.Length = max(0, at(d.Body.Rbrace).Line-at(d.Body.Lbrace).Line-1)
			}
			root.in = append(root.in, n)
		case *ast.GenDecl:
			for _, s := range d.Specs {
				v, ok := s.(*ast.ValueSpec)
				for i := 0; ok && i < min(len(v.Values), len(v.Names)); i++ {
					if f, ok := ast.Unparen(v.Values[i]).(*ast.FuncLit); ok {
						n := goNode(f)
						n.fn = goFunction(v.Names[i].Name, f, at)
						n.fn.Arguments, n.fn.Length = -1, -1
						root.in = append(root.in, n)
					}
				}
			}
		}
	}
	return root, nil
}

func goFunction(name string, n ast.Node, at func(token.Pos) token.Position) *function {
	first := at(n.Pos())
	return &function{Name: name, First: first.Line, Column: first.Column, Last: at(n.End()).Line}
}

func goNode(top ast.Node) *node {
	root := &node{}
	stack := []*node{root}
	ast.Inspect(top, func(a ast.Node) bool {
		if a == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		n := &node{}
		switch a := a.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			n.adds, n.level = 1, true
		case *ast.CaseClause: // an empty case is not a level in revive
			n.adds, n.level = 1, len(a.Body) > 0
		case *ast.CommClause:
			n.adds, n.level = 1, len(a.Body) > 0
		case *ast.BinaryExpr:
			if a.Op == token.LAND || a.Op == token.LOR {
				n.adds, n.logic = 1, true
			}
		case *ast.FuncLit:
			n.reset, n.apart = true, true
		}
		parent := stack[len(stack)-1]
		parent.in = append(parent.in, n)
		stack = append(stack, n)
		return true
	})
	return root.in[0]
}

func skippedInGo(file string) bool {
	for _, part := range strings.Split(file, "/") {
		if part == "vendor" || part == "testdata" || strings.HasPrefix(part, ".") || strings.HasPrefix(part, "_") {
			return true
		}
	}
	return false
}
