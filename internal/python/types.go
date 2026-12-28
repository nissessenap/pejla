package python

import (
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/copies"
)

// typeText gives a type on one line. It's without the values that a type can have, Literal["a"] and the b in Annotated[int, b], as those are
// other code than names of types, and what we give can be sent to a server. It doesn't know if they are imported with another name.
func typeText(code string) string {
	return strings.Join(strings.Fields(withoutValues(code)), " ")
}

func withoutValues(code string) string {
	if !strings.Contains(code, "Literal") && !strings.Contains(code, "Annotated") {
		return code
	}
	pieces, err := copies.Python.Pieces(code)
	if err != nil { // in a type in quotes, as the whole file has been read
		return ""
	}
	var text strings.Builder
	end := 0 // of what is written
	replace := func(from, to int, with string) {
		text.WriteString(code[end:from] + with)
		end = to
	}
	for i, p := range pieces {
		if p.Offset < end {
			continue
		}
		if hasQuote(p.Text) {
			replace(p.Offset, p.Offset+len(p.Text), textWithoutValues(pieces, i))
		}
		if p.Text != "[" || i == 0 {
			continue
		}
		switch pieces[i-1].Text {
		case "Literal":
			_, closing := firstIn(pieces[i:])
			if closing < 0 {
				return ""
			}
			replace(p.Offset, closing+1, "")
		case "Annotated":
			comma, closing := firstIn(pieces[i:])
			if closing < 0 {
				return ""
			}
			replace(p.Offset+1, closing, withoutValues(code[p.Offset+1:comma]))
		}
	}
	return text.String() + code[end:]
}

func hasQuote(token string) bool { return strings.ContainsAny(token, `"'`) }

// textWithoutValues is for a type in quotes, such as "A", which can be used before A is defined. It leaves out all of a text that is written in
// several parts, or as r"A", as the brackets in it can be anywhere.
func textWithoutValues(pieces []copies.Piece, i int) string {
	text := pieces[i].Text
	isPart := i > 0 && hasQuote(pieces[i-1].Text) || i+1 < len(pieces) && hasQuote(pieces[i+1].Text)
	for _, quote := range []string{`"""`, "'''", `"`, "'"} {
		if !isPart && strings.HasPrefix(text, quote) && len(text) >= 2*len(quote) {
			return quote + withoutValues(text[len(quote):len(text)-len(quote)]) + quote
		}
	}
	return `""`
}

// firstIn gives where the first thing in a bracket ends, and where the bracket is closed. That is less than 0 if it isn't, in a type in quotes.
func firstIn(pieces []copies.Piece) (comma, closing int) {
	depth := 0
	last := slices.IndexFunc(pieces, func(p copies.Piece) bool {
		depth += p.Bracket()
		if depth == 1 && p.Text == "," && comma == 0 {
			comma = p.Offset
		}
		return depth == 0
	})
	if last < 0 {
		return -1, -1
	}
	closing = pieces[last].Offset
	if comma == 0 {
		comma = closing
	}
	return comma, closing
}
