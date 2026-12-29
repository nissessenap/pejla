// Package limits has the limits for each language, and changes them.
package limits

import (
	"slices"

	"github.com/NissesSenap/pejla/internal/format"
)

// Limit is the first bad value: a value at the limit is a problem, to stay close to CodeScene, where they come from.
// See docs/reference/counting-rules.md.
type Limit struct {
	Rule  string
	Value int
}

// Go has none for cognitive complexity yet, though it is measured.
var Go = []Limit{
	{format.Complexity, 9},
	{format.Nesting, 4},
	{format.Arguments, 5},
	{format.Length, 80},
	{format.Conditional, 3},
	{format.FileLength, 1000},
}

// TypeScript has those that CodeScene has for JavaScript, as it has none for TypeScript.
var TypeScript = []Limit{
	{format.Complexity, 9},
	{format.Nesting, 4},
	{format.Arguments, 5},
	{format.Length, 70},
	{format.Conditional, 3},
	{format.FileLength, 1000},
}

var Python = []Limit{
	{format.Complexity, 9},
	{format.Nesting, 4},
	{format.Arguments, 5},
	{format.Length, 70},
	{format.Conditional, 3},
	{format.FileLength, 600},
}

// Scala has none for the length of a file yet, as that is not measured.
var Scala = []Limit{
	{format.Complexity, 9},
	{format.Nesting, 4},
	{format.Arguments, 5},
	{format.Length, 70},
	{format.Conditional, 3},
}

// Copies are the same for every language. The first is also how many lines similar functions have at least.
var Copies = []Limit{
	{format.Copy, 10},
	{format.Similar, 75},
}

// Changed has the limits that someone has chosen, by rule, and only those. So several can be put on top of each other, such as
// first those of an organisation and then those of a repo.
type Changed map[string]int

// Over gives the limits with those that are changed. A rule that has no limit there doesn't get one, as it isn't measured or hasn't been tried.
func (c Changed) Over(limits []Limit) []Limit {
	limits = slices.Clone(limits)
	for i, l := range limits {
		if value, ok := c[l.Rule]; ok {
			limits[i].Value = value
		}
	}
	return limits
}

// From gives those that differ from the defaults of a language. A rule that has no limit there is left out, as in Over.
func (c Changed) From(defaults []Limit, language string) []format.Limit {
	var all []format.Limit
	for i, l := range c.Over(defaults) {
		if l != defaults[i] {
			all = append(all, format.Limit{Rule: l.Rule, Language: language, Value: l.Value, Default: defaults[i].Value})
		}
	}
	return all
}

// Of gives the limit for a rule, or 0 if it has none.
func Of(limits []Limit, rule string) int {
	for _, l := range limits {
		if l.Rule == rule {
			return l.Value
		}
	}
	return 0
}

// Rules gives all that have a limit in some language, in the order that people see them.
func Rules() []string {
	var rules []string
	for _, l := range slices.Concat(Go, TypeScript, Python, Scala, Copies) {
		if !slices.Contains(rules, l.Rule) {
			rules = append(rules, l.Rule)
		}
	}
	return rules
}
