package python

import (
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/copies"
)

// typeText gives a type on one line. It's without the values that a type can have, Literal["a"] and the b in Annotated[int, b], as those are
// other code than names of types, and what we give can be sent to a server.
func typeText(code string) string {
	return strings.Join(strings.Fields(withoutValues(code)), " ")
}

func withoutValues(code string) string {
	pieces, err := copies.Python.Pieces(code)
	if err != nil {
		return "" // can't happen, as the whole file was read in the same way
	}
	for i := 1; i < len(pieces); i++ {
		name, open := pieces[i-1].Text, pieces[i]
		if open.Text != "[" || name != "Literal" && name != "Annotated" {
			continue
		}
		comma, closing := firstIn(pieces[i:])
		before, after := code[:open.Offset], withoutValues(code[closing+1:])
		if name == "Annotated" {
			before += "[" + withoutValues(code[open.Offset+1:comma]) + "]"
		}
		return before + after
	}
	return code
}

// firstIn gives where the first thing in a bracket ends, and where the bracket is closed.
func firstIn(pieces []copies.Piece) (comma, closing int) {
	depth := 0
	last := slices.IndexFunc(pieces, func(p copies.Piece) bool {
		depth += p.Bracket()
		if depth == 1 && p.Text == "," && comma == 0 {
			comma = p.Offset
		}
		return depth == 0
	})
	closing = pieces[last].Offset
	if comma == 0 {
		comma = closing
	}
	return comma, closing
}
