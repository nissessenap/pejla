package golang

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"

	"github.com/NissesSenap/pejla/internal/format"
)

// source is what the parser gives for one file. Its values are not complete without those from revive, see measured.
type source struct {
	file      string
	code      []byte
	generated bool

	packageLine, lastDeclLine int

	whole *span   // the file itself
	spans []*span // functions, in order. None is inside another
	own   []hit   // the values that revive doesn't give

	declarations, imports []lines // everything at the top level

	nolints    []nolint
	accepts    []own
	directives []directive
	lineMarks  []int // where the word line is in each //line comment
}

// span is a part of a file that problems belong to: a function, or the file.
type span struct {
	name       string // "" for a function inside another value, which is not listed
	declared   bool   // with func at the top level. revive measures only nesting in the others
	parameters []string
	unnamed    bool // the parameters have only types

	start, end                           int // offsets
	docLine, firstLine, column, lastLine int
	length                               int // lines in the body, as revive counts them
}

// measured is a source with all its values. Make it only with addRevive, as the problems are not complete before that.
type measured struct {
	*source
	hits      map[*span][]hit
	notHidden map[hit]bool // what revive says when its own comments work. Only set if there are any
}

func (m *measured) all(sp *span, rule string) []hit {
	return slices.DeleteFunc(slices.Clone(m.hits[sp]), func(h hit) bool { return h.rule != rule })
}

// value is the highest value for the rule, or 0.
func (m *measured) value(sp *span, rule string) int {
	value := 0
	for _, h := range m.all(sp, rule) {
		value = max(value, h.value)
	}
	return value
}

// at gives what comments must accept for the rule to be accepted: everything from the limit. For nesting that is
// each block at the limit, as what is inside is a part of it.
func (m *measured) at(sp *span, rule string, limit int) []hit {
	return slices.DeleteFunc(m.all(sp, rule), func(h hit) bool {
		if rule == format.Nesting {
			return h.value != limit
		}
		return h.value < limit
	})
}

func parse(file string, code []byte) (*source, error) {
	fset := token.NewFileSet()
	tree, err := parser.ParseFile(fset, file, code, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	s := &source{file: file, code: code, generated: ast.IsGenerated(tree)}
	// The real position, whatever a //line comment says.
	pos := func(p token.Pos) token.Position { return fset.PositionFor(p, false) }

	s.packageLine, s.lastDeclLine = pos(tree.Package).Line, pos(tree.End()).Line
	s.whole = &span{firstLine: 1, column: 1, lastLine: lineTotal(code)}
	for _, decl := range tree.Decls {
		at := lines{pos(decl.Pos()).Line, pos(decl.End()).Line}
		if d, ok := decl.(*ast.GenDecl); ok && d.Tok == token.IMPORT {
			s.imports = append(s.imports, at)
		} else {
			s.declarations = append(s.declarations, at)
		}
		switch d := decl.(type) {
		case *ast.FuncDecl:
			s.spans = append(s.spans, declaration(d, pos))
		case *ast.GenDecl:
			s.spans = append(s.spans, literals(d, pos)...)
		}
	}
	s.readComments(tree, pos)
	s.addOwn(tree, pos)
	return s, nil
}

// lineTotal counts as revive does: a last line without a newline is a line too.
func lineTotal(code []byte) int {
	n := bytes.Count(code, []byte("\n"))
	if len(code) > 0 && code[len(code)-1] != '\n' {
		n++
	}
	return n
}

type position func(token.Pos) token.Position

func newSpan(node ast.Node, t *ast.FuncType, doc *ast.CommentGroup, pos position) *span {
	start, end := pos(node.Pos()), pos(node.End())
	sp := &span{
		parameters: []string{},
		start:      start.Offset, end: end.Offset,
		docLine: start.Line, firstLine: start.Line, column: start.Column, lastLine: end.Line,
	}
	if doc != nil {
		sp.docLine = pos(doc.Pos()).Line
	}
	for _, field := range t.Params.List {
		sp.unnamed = len(field.Names) == 0
		for range max(1, len(field.Names)) {
			sp.parameters = append(sp.parameters, types.ExprString(field.Type))
		}
	}
	return sp
}

func declaration(d *ast.FuncDecl, pos position) *span {
	sp := newSpan(d, d.Type, d.Doc, pos)
	sp.declared = true
	sp.name = d.Name.Name
	if d.Recv != nil && len(d.Recv.List) > 0 {
		sp.name = "(" + receiver(d.Recv.List[0].Type) + ")." + sp.name
	}
	if d.Body != nil && len(d.Body.List) > 0 {
		sp.length = max(0, pos(d.Body.Rbrace).Line-pos(d.Body.Lbrace).Line-1)
	}
	return sp
}

// receiver leaves out the type parameters, as their names can change without the method being another one.
func receiver(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return "*" + receiver(t.X)
	case *ast.ParenExpr:
		return receiver(t.X)
	case *ast.IndexExpr:
		return receiver(t.X)
	case *ast.IndexListExpr:
		return receiver(t.X)
	}
	return types.ExprString(e)
}

// literals finds the functions in a package-level var. They get its name if they are the whole value.
func literals(d *ast.GenDecl, pos position) []*span {
	var spans []*span
	for _, spec := range d.Specs {
		v, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		doc := v.Doc
		if doc == nil && !d.Lparen.IsValid() {
			doc = d.Doc
		}
		for i, value := range v.Values {
			if f, ok := ast.Unparen(value).(*ast.FuncLit); ok && i < len(v.Names) {
				sp := newSpan(f, f.Type, doc, pos)
				sp.name = v.Names[i].Name
				sp.docLine = min(sp.docLine, pos(v.Names[i].Pos()).Line) // func can be on a line below it
				spans = append(spans, sp)
			} else {
				spans = append(spans, unlisted(value, pos)...)
			}
		}
	}
	return spans
}

// unlisted finds the outermost functions inside another value.
func unlisted(value ast.Expr, pos position) []*span {
	var spans []*span
	ast.Inspect(value, func(n ast.Node) bool {
		f, ok := n.(*ast.FuncLit)
		if ok {
			spans = append(spans, newSpan(f, f.Type, nil, pos))
		}
		return !ok
	})
	return spans
}
