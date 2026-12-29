package typescript

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/measure"
	tsc "github.com/microsoft/TypeScript/tsc/pejla"
)

// function is anything with a body that can be called: also a method, a getter and a =>. One that is written inside another, or as an
// argument, is measured by itself.
type function struct {
	*tsc.Node
	source *source
}

func isFunction(n *tsc.Node) bool { return tsc.IsFunctionLikeDeclaration(n) && n.Body() != nil }

func (s *source) functions() []measure.Function {
	var all []measure.Function
	var visit func(n *tsc.Node)
	visit = func(n *tsc.Node) {
		if isFunction(n) {
			all = append(all, function{n, s}.measure())
		}
		for _, c := range children(n) {
			visit(c)
		}
	}
	visit(s.tree.AsNode())
	return all
}

func (f function) measure() measure.Function {
	nesting, deepest := f.nesting()
	conditional, longest := f.conditional()
	values := map[string]int{
		format.Complexity: f.complexity(), format.Nesting: nesting, format.Conditional: conditional,
	}
	if !f.isGroupOfTests() {
		values[format.Length] = f.length()
	}
	if !tsc.HasSyntacticModifier(f.Node, tsc.ModifierFlagsOverride) { // its author can't change the arguments
		values[format.Arguments] = f.arguments()
	}
	first := f.start()
	line := f.source.line(first)
	return measure.Function{
		Function: format.Function{
			Name: f.name(), Parameters: f.parameters(),
			FirstLine: line, Column: f.source.column(line, first), LastLine: f.source.line(f.End() - 1),
			Values: values, DocLine: f.source.line(start(f.source.code, f.statement())),
		},
		Lines: map[string]int{format.Nesting: deepest, format.Conditional: longest},
	}
}

// isGroupOfTests is for the function in describe("...", () => { ... }), which is long when there are many tests, and not when one of them is.
func (f function) isGroupOfTests() bool {
	call := f.Parent
	if !tsc.IsCallExpression(call) || !slices.Contains(call.Arguments(), f.Node) {
		return false
	}
	called := call.Expression()
	return isDescribe(called) || tsc.IsIdentifier(called) && (called.Text() == "suite" || called.Text() == "context")
}

// isDescribe is also for describe.only, describe.each(...) and test.describe.
func isDescribe(called *tsc.Node) bool {
	switch called.Kind {
	case tsc.KindIdentifier:
		return called.Text() == "describe"
	case tsc.KindPropertyAccessExpression:
		return called.Name().Text() == "describe" || isDescribe(called.Expression())
	case tsc.KindCallExpression:
		return isDescribe(called.Expression())
	}
	return false
}

// start is after the decorators. There can be other words before them, as in export @a class.
func (f function) start() int {
	at := f.Pos()
	for _, d := range f.Decorators() {
		at = d.End()
	}
	return tsc.SkipTrivia(f.source.code, at)
}

// statement is what the comments that are about the function are above.
func (f function) statement() *tsc.Node {
	n := f.Node
	if holder := holderOf(n); holder != nil {
		n = holder
	}
	for n.Parent != nil && (n.Kind == tsc.KindVariableDeclaration || n.Kind == tsc.KindVariableDeclarationList) {
		if list := n.Parent; list.Kind == tsc.KindVariableDeclarationList && list.AsVariableDeclarationList().Declarations.Nodes[0] != n { // const a = 1, f = ...
			break
		}
		n = n.Parent
	}
	return n
}

func (f function) arguments() int {
	return len(slices.DeleteFunc(slices.Clone(f.Parameters()), tsc.IsThisParameter))
}

// parameters gives the type of each, without comments and line breaks.
func (f function) parameters() []string {
	types := []string{}
	for _, p := range f.Parameters() {
		types = append(types, f.source.text(p.Type()))
	}
	return types
}

func (s *source) text(n *tsc.Node) string {
	if n == nil {
		return ""
	}
	var text strings.Builder
	at := start(s.code, n)
	for _, p := range s.piecesFrom(at) {
		if p.Offset >= n.End() {
			break
		}
		if !p.IsToken {
			text.WriteString(s.code[at:p.Offset])
			at = p.Offset + len(p.Text)
		}
	}
	text.WriteString(s.code[at:n.End()])
	return strings.Join(strings.Fields(text.String()), " ")
}

func (s *source) piecesFrom(offset int) []copies.Piece {
	from, _ := slices.BinarySearchFunc(s.pieces, offset, func(p copies.Piece, offset int) int { return p.Offset - offset })
	return s.pieces[from:]
}

// place is an offset, and which character on its line that is.
type place struct{ offset, column int }

// column counts as editors do, from 1 and in UTF-16.
func (s *source) column(line, offset int) int {
	from := place{s.starts[line-1], 1}
	if s.last.offset > from.offset && s.last.offset <= offset {
		from = s.last
	}
	s.last = place{offset, from.column + len(utf16.Encode([]rune(s.code[from.offset:offset])))}
	return s.last.column
}

// name has the classes, functions and so on around it, such as Server.start.
func (f function) name() string {
	name := ownName(f.Node)
	if name == "" {
		return ""
	}
	names := []string{name}
	for n := f.Parent; n != nil; n = n.Parent {
		if isFunction(n) || tsc.IsClassLike(n) || tsc.IsModuleDeclaration(n) || tsc.IsObjectLiteralExpression(n) {
			if around := ownName(n); around != "" {
				names = append(names, around)
			}
		}
	}
	slices.Reverse(names)
	return strings.Join(names, ".")
}

// ownName is that of the variable or property that it is kept in, if it has none itself.
func ownName(n *tsc.Node) string {
	if tsc.IsConstructorDeclaration(n) {
		return "constructor"
	}
	if n.Kind != tsc.KindObjectLiteralExpression && n.Name() != nil {
		return textOf(n.Name())
	}
	holder := holderOf(n)
	if holder == nil {
		return ""
	}
	if tsc.IsBinaryExpression(holder) {
		return textOf(holder.AsBinaryExpression().Left)
	}
	return textOf(holder.Name())
}

// holderOf gives what has the expression as its value: a = n, const a = n, or a property. It is nil if nothing has.
func holderOf(n *tsc.Node) *tsc.Node {
	for n.Parent != nil && addsNothing(n.Parent, n) {
		n = n.Parent
	}
	holder := n.Parent
	if holder == nil {
		return nil
	}
	switch holder.Kind {
	case tsc.KindVariableDeclaration, tsc.KindPropertyDeclaration, tsc.KindPropertyAssignment:
		if holder.Initializer() == n {
			return holder
		}
	case tsc.KindBinaryExpression:
		if e := holder.AsBinaryExpression(); e.OperatorToken.Kind == tsc.KindEqualsToken && e.Right == n {
			return holder
		}
	}
	return nil
}

// printable is for a name such as '\0', which the format doesn't allow.
func printable(name string) string {
	if utf8.ValidString(name) && !strings.ContainsFunc(name, unicode.IsControl) {
		return name
	}
	return strings.Trim(strconv.Quote(name), `"`)
}

// addsNothing says if the expression is still about n, which is a part of it.
func addsNothing(around, n *tsc.Node) bool {
	switch around.Kind {
	case tsc.KindParenthesizedExpression, tsc.KindAsExpression, tsc.KindSatisfiesExpression:
		return true
	case tsc.KindCallExpression:
		return isReactWrapper(around.Expression()) && slices.Index(around.Arguments(), n) == 0
	}
	return false
}

// isReactWrapper is for what React gives a function to and gets the same component or function back from.
func isReactWrapper(called *tsc.Node) bool {
	if tsc.IsPropertyAccessExpression(called) && textOf(called.Expression()) == "React" {
		called = called.Name()
	}
	return tsc.IsIdentifier(called) && slices.Contains([]string{"memo", "forwardRef", "useCallback"}, called.Text())
}

// textOf gives the last part of a name such as exports.a, and "" for what isn't only a name.
func textOf(name *tsc.Node) string {
	switch name.Kind {
	case tsc.KindIdentifier, tsc.KindPrivateIdentifier, tsc.KindStringLiteral, tsc.KindNumericLiteral, tsc.KindNoSubstitutionTemplateLiteral:
		return printable(name.Text())
	case tsc.KindPropertyAccessExpression:
		return textOf(name.Name())
	case tsc.KindComputedPropertyName:
		if inside := name.Expression(); tsc.IsPropertyAccessExpression(inside) && tsc.IsIdentifier(inside.Expression()) { // [Symbol.iterator]
			return "[" + textOf(inside.Expression()) + "." + textOf(inside) + "]"
		} else if text := textOf(inside); text != "" {
			return "[" + text + "]"
		}
	}
	return ""
}
