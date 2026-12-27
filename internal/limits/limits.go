// Package limits has the limits for each language.
package limits

import "github.com/NissesSenap/pejla/internal/format"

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
	{format.Conditional, 2},
	{format.FileLength, 1000},
}

// Scala is what our Scalafix rule gets in its config, so it must know all of these.
var Scala = []Limit{
	{format.Complexity, 9},
	{format.Nesting, 4},
	{format.Arguments, 5},
	{format.Length, 70},
	{format.Conditional, 2},
}
