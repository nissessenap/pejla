package python

import (
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/copies"
)

// prepare gives a copy of the code without most comments and the syntax that tree-sitter can't read yet, where that makes no difference to what we
// count. Each byte that stays is where it was, so that positions are the same. It gives an error for wrong indentation and
// brackets, as tree-sitter lets much of that pass. What it takes care of is in docs/languages.md.
func prepare(code []byte, pieces []copies.Piece) ([]byte, error) {
	p := preparer{code: slices.Clone(code)}
	lines := layout{code: string(code), levels: []indentation{{}}}
	for _, piece := range pieces {
		furtherOut := lines.isFurtherOut(piece)
		if err := lines.add(piece); err != nil {
			return nil, err
		}
		switch {
		case furtherOut:
			p.join(piece)
			p.add(piece)
		case piece.IsToken:
			p.add(piece)
		case isComment(piece) && len(p.open) == 0: // one that is further out than the code can end a block too early
			p.blank(piece.Offset, piece.Offset+len(piece.Text))
		}
	}
	return p.code, lines.end()
}

// isComment is not for a \ at the end of a line.
func isComment(p copies.Piece) bool { return !p.IsToken && strings.HasPrefix(p.Text, "#") }

// preparer goes through the tokens, and changes the code.
type preparer struct {
	code             []byte
	secondLast, last copies.Piece
	open             []bracket
}

// bracket is one that isn't closed.
type bracket struct {
	starsAt   int // where the * or ** first in it is, if there is one
	stars     int // how many of them
	square    bool
	types     bool // it has the type parameters of what is defined
	defaultAt int  // where the default of the type parameter starts, or 0
}

func (p *preparer) add(t copies.Piece) {
	p.dropLazy(t)
	p.dropPlus(t)
	if p.last.Text == "_" && t.Text == "=" { // case A(_=1)
		p.code[p.last.Offset] = 'x'
	}
	if len(p.open) > 0 {
		in := &p.open[len(p.open)-1]
		p.dropDefault(in, t)
		p.dropStars(in, t)
	}
	switch t.Bracket() {
	case 1:
		isType := t.Text == "[" && slices.Contains([]string{"def", "class", "type"}, p.secondLast.Text)
		p.open = append(p.open, bracket{square: t.Text == "[", types: isType})
	case -1:
		p.open = p.open[:len(p.open)-1] // there is one, as the layout is checked first
	}
	p.secondLast, p.last = p.last, t
}

// dropLazy is for lazy import a. It moves the import to where the word lazy is, as the first word in a line can't have spaces before it.
func (p *preparer) dropLazy(t copies.Piece) {
	isImport := t.Text == "import" || t.Text == "from"
	if !isImport || p.last.Text != "lazy" || p.last.Line != t.Line {
		return
	}
	p.blank(p.last.Offset, t.Offset+len(t.Text))
	copy(p.code[p.last.Offset:], t.Text)
}

// dropPlus is for case +1. In other code it makes no difference. The + can be written together with the sign before it, as in a=+1.
func (p *preparer) dropPlus(t copies.Piece) {
	end := t.Offset + len(t.Text)
	switch {
	case strings.HasSuffix(t.Text, "=+"), strings.HasSuffix(t.Text, ":+"), t.Text == "+" && p.isBeforeValue():
		p.blank(end-1, end)
	}
}

// isBeforeValue says if what follows the last token starts a value, so that a + is not between two of them.
func (p *preparer) isBeforeValue() bool {
	if p.last.Text == "case" { // it can also be a name, but hardly first in a statement
		return len(p.open) == 0 && p.secondLast.LastLine() < p.last.Line
	}
	return slices.Contains([]string{"(", "[", ",", "|", ":", "="}, p.last.Text)
}

// dropDefault is for def f[T = int]. The token is directly in the bracket, or closes it.
func (p *preparer) dropDefault(in *bracket, t copies.Piece) {
	switch {
	case in.types && in.defaultAt == 0 && strings.HasPrefix(t.Text, "="):
		in.defaultAt = t.Offset
	case in.defaultAt > 0 && (t.Text == "," || t.Text == "]"):
		p.blank(in.defaultAt, t.Offset)
		in.defaultAt = 0
	}
}

// dropStars is for a[*(b)] and {**a for a in b}. In other places the stars have to stay.
func (p *preparer) dropStars(in *bracket, t copies.Piece) {
	stars := len(t.Text) - len(strings.TrimLeft(t.Text, "*"))
	startsElement := p.last.Bracket() == 1 || p.last.Text == ","
	switch {
	case stars > 0 && startsElement && in.square:
		p.blank(t.Offset, t.Offset+stars)
	case stars > 0 && p.last.Bracket() == 1:
		in.starsAt, in.stars = t.Offset, stars
	case t.Text == "for":
		p.blank(in.starsAt, in.starsAt+in.stars)
	}
}

// join takes away the line breaks and comments between the last token and this one.
func (p *preparer) join(t copies.Piece) {
	for i := p.last.Offset + len(p.last.Text); i < t.Offset; i++ {
		p.code[i] = ' '
	}
}

// blank keeps the line breaks.
func (p *preparer) blank(start, end int) {
	for i := start; i < end; i++ {
		if p.code[i] != '\n' && p.code[i] != '\r' {
			p.code[i] = ' '
		}
	}
}
