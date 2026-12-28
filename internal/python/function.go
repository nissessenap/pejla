package python

import (
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/measure"
	"github.com/NissesSenap/pejla/internal/syntax"
)

func functions(root *syntax.Node) []measure.Function {
	var all []measure.Function
	for _, f := range functionsIn(root) {
		values, lines := f.measure()
		all = append(all, measure.Function{
			Function: format.Function{
				Name: f.name(), Parameters: f.types(),
				FirstLine: f.FirstLine, Column: f.Column(), LastLine: f.LastLine,
				Values: values, DocLine: f.withDecorators().FirstLine,
			},
			Lines: lines,
		})
	}
	return all
}

// function is a def, also one inside another.
type function struct {
	*syntax.Node
}

func isFunction(n *syntax.Node) bool { return n.Kind == "function_definition" }

// functionsIn also gives those inside another one, after it.
func functionsIn(n *syntax.Node) []function {
	var all []function
	for _, f := range n.All(isFunction) {
		all = append(all, function{f})
	}
	return all
}

// measure gives the values, and for some of them the line to look at.
func (f function) measure() (values, lines map[string]int) {
	nesting, deepest := f.nesting()
	conditional, longest := f.conditional()
	values = map[string]int{
		format.Complexity: f.complexity(), format.Nesting: nesting, format.Length: f.length(), format.Conditional: conditional,
	}
	if !f.hasDecorator("override") && !f.hasDecorator("overload") { // the arguments are decided by another function
		values[format.Arguments] = len(f.parameters())
	}
	return values, map[string]int{format.Nesting: deepest, format.Conditional: longest}
}

// withDecorators is the function itself if there are none.
func (f function) withDecorators() *syntax.Node {
	if f.Parent.Kind == "decorated_definition" {
		return f.Parent
	}
	return f.Node
}

// hasDecorator is for @name, also with a module before it.
func (f function) hasDecorator(name string) bool {
	return slices.ContainsFunc(f.withDecorators().Children, func(c *syntax.Node) bool {
		if c.Kind != "decorator" {
			return false
		}
		text := strings.TrimSpace(strings.TrimPrefix(c.Text, "@"))
		return text == name || strings.HasSuffix(text, "."+name)
	})
}

// name has the classes and functions around it, such as Session.send.
func (f function) name() string {
	var names []string
	for n := f.Node; n != nil; n = n.Parent {
		if isDefinition(n) {
			names = append(names, n.Get("name").Text)
		}
	}
	slices.Reverse(names)
	return strings.Join(names, ".")
}

// types gives that of each parameter, which is empty if it has none.
func (f function) types() []string {
	types := []string{}
	for _, p := range f.parameters() {
		if t := p.Get("type"); t != nil {
			types = append(types, strings.Join(strings.Fields(t.TextWithoutComments()), " "))
		} else {
			types = append(types, "")
		}
	}
	return types
}

// parameters is without the self or cls of a method, as the one who calls it doesn't write that.
func (f function) parameters() []*syntax.Node {
	all := slices.DeleteFunc(f.Get("parameters").NamedChildren(), func(c *syntax.Node) bool { return c.Kind == "line_continuation" })
	if len(all) > 0 && f.isMethod() && !strings.HasPrefix(all[0].Text, "*") { // *args can have it too, and a * alone means that there is none
		all = all[1:]
	}
	return slices.DeleteFunc(all, func(c *syntax.Node) bool { return c.Kind == "keyword_separator" || c.Kind == "positional_separator" })
}

func (f function) isMethod() bool {
	around := f.Parent
	for around != nil && !isDefinition(around) {
		around = around.Parent
	}
	return around != nil && !isFunction(around) && !f.hasDecorator("staticmethod")
}
