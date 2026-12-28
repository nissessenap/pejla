package scala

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
				Name: f.name(), Parameters: f.parameters(),
				FirstLine: f.start().FirstLine, Column: f.start().Column(), LastLine: f.lastLine(),
				Values: values, DocLine: f.FirstLine,
			},
			Lines: lines,
		})
	}
	return all
}

// function is a def, also one without a body or inside another.
type function struct {
	*syntax.Node
}

func isFunction(n *syntax.Node) bool {
	return n.Kind == "function_definition" || n.Kind == "function_declaration"
}

// functionsIn also gives those inside another one, after it.
func functionsIn(n *syntax.Node) []function {
	var all []function
	if isFunction(n) {
		all = append(all, function{n})
	}
	for _, c := range n.Children {
		all = append(all, functionsIn(c)...)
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
	if !f.isOverride() { // its author can't change the arguments
		values[format.Arguments] = f.arguments()
	}
	return values, map[string]int{format.Nesting: deepest, format.Conditional: longest}
}

// start is the first word after the annotations.
func (f function) start() *syntax.Node {
	i := slices.IndexFunc(f.Children, func(c *syntax.Node) bool { return c.Kind != "annotation" })
	return f.Children[i]
}

// lastLine is without an end marker, such as end f.
func (f function) lastLine() int {
	last := f.FirstLine
	for _, c := range f.Children {
		if c.Kind != "end_marker" {
			last = max(last, c.LastLine)
		}
	}
	return last
}

// name has the types around it, such as Server.start.
func (f function) name() string {
	var names []string
	for n := f.Node; n != nil; n = n.Parent {
		if name := nameOf(n); name != "" {
			names = append(names, name)
		}
	}
	slices.Reverse(names)
	return strings.Join(names, ".")
}

// named are the definitions that can have a function in them and be a part of its name.
var named = []string{
	"class_definition", "object_definition", "trait_definition", "enum_definition", "full_enum_case", "package_object",
	"type_definition", "function_definition", "function_declaration", "given_definition",
}

func nameOf(n *syntax.Node) string {
	if !slices.Contains(named, n.Kind) {
		return ""
	}
	if name := n.Get("name"); name != nil {
		return strings.Trim(name.Text, "`")
	}
	// A given without a name is known by its types.
	var types []string
	for _, c := range n.Children {
		if c.Named && (c.Field == "return_type" || c.Field == "extra") {
			types = append(types, text(c))
		}
	}
	return strings.Join(types, " with ")
}

// text is on one line, and without comments.
func text(n *syntax.Node) string {
	return strings.Join(strings.Fields(n.TextWithoutComments()), " ")
}

// parameters gives the type of each. What an extension is for comes first, as in isBig(Int).
func (f function) parameters() []string {
	types := []string{}
	for _, c := range append(clausesOf(f.extension()), clausesOf(f.Node)...) {
		for _, p := range parametersIn(c) {
			if p.Kind == "parameter" {
				p = p.Get("type")
			}
			if p == nil {
				types = append(types, "")
			} else {
				types = append(types, text(p))
			}
		}
	}
	return types
}

// extension is what the function is directly in, or nil.
func (f function) extension() *syntax.Node {
	around := f.Parent
	if around != nil && around.Kind != "extension_definition" { // it can have braces around several functions
		around = around.Parent
	}
	if around == nil || around.Kind != "extension_definition" {
		return nil
	}
	return around
}

// clausesOf gives each (...) with parameters.
func clausesOf(n *syntax.Node) []*syntax.Node {
	if n == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(n.Children), func(c *syntax.Node) bool { return c.Kind != "parameters" })
}

// parametersIn gives the parameters, or their types for (using A, B).
func parametersIn(clause *syntax.Node) []*syntax.Node {
	return slices.DeleteFunc(slices.Clone(clause.Children), func(c *syntax.Node) bool { return c.Kind != "parameter" && c.Field != "type" })
}

func (f function) isOverride() bool {
	modifiers := f.Child("modifiers")
	return modifiers != nil && modifiers.Child("override") != nil
}

func (f function) arguments() int {
	total := 0
	for _, c := range clausesOf(f.Node) {
		if c.Child("implicit") == nil && c.Child("using") == nil {
			total += len(parametersIn(c))
		}
	}
	return total
}
