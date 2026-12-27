package golang

import (
	"go/ast"

	"github.com/mgechev/revive/lint"
	"github.com/mgechev/revive/rule"
)

// nestingRule is revive's rule, which counts the blocks. By itself it skips functions in the first line of a
// statement, such as if err := retry(func() error {...}); err != nil. Those get the same rule here.
type nestingRule struct{ *rule.MaxControlNestingRule }

func (r nestingRule) Apply(file *lint.File, arguments lint.Arguments) []lint.Failure {
	failures := r.MaxControlNestingRule.Apply(file, arguments)
	for _, f := range headerFunctions(file.AST) {
		alone := &ast.File{Name: file.AST.Name, Decls: []ast.Decl{
			&ast.FuncDecl{Name: file.AST.Name, Type: f.Type, Body: f.Body},
		}}
		failures = append(failures, r.MaxControlNestingRule.Apply(&lint.File{Name: file.Name, Pkg: file.Pkg, AST: alone}, arguments)...)
	}
	return failures
}

// headerFunctions finds the functions that revive skips.
func headerFunctions(tree *ast.File) []*ast.FuncLit {
	var functions []*ast.FuncLit
	find := func(n ast.Node) bool {
		f, ok := n.(*ast.FuncLit)
		if ok {
			functions = append(functions, f)
		}
		return !ok // what is inside f is found below, or by revive
	}
	ast.Inspect(tree, func(n ast.Node) bool {
		for _, part := range header(n) {
			if part != nil {
				ast.Inspect(part, find)
			}
		}
		return true
	})
	return functions
}

// header gives the parts of a statement that are not in its blocks. Those it doesn't have are nil.
func header(n ast.Node) []ast.Node {
	switch s := n.(type) {
	case *ast.IfStmt:
		return []ast.Node{s.Init, s.Cond}
	case *ast.ForStmt:
		return []ast.Node{s.Init, s.Cond, s.Post}
	case *ast.RangeStmt:
		return []ast.Node{s.Key, s.Value, s.X}
	case *ast.CaseClause:
		parts := make([]ast.Node, len(s.List))
		for i, e := range s.List {
			parts[i] = e
		}
		return parts
	case *ast.CommClause:
		return []ast.Node{s.Comm}
	}
	return nil
}
