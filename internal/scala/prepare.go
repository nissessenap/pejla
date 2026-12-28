package scala

import (
	"strings"

	"github.com/NissesSenap/pejla/internal/copies"
)

// prepare gives a copy of the code that tree-sitter reads as Scala does. Each byte stays where it was, so that
// positions are the same. What it takes care of is in docs/languages.md.
func prepare(code []byte) ([]byte, error) {
	all, err := copies.Scala.Pieces(string(code))
	if err != nil {
		return nil, err
	}
	prepared := []byte(string(code))
	previous := copies.Piece{Line: 1} // the last token
	for _, p := range all {
		if !p.IsToken {
			continue
		}
		if p.Text == "{" && p.Line > previous.LastLine() && canContinue(previous) {
			joinLines(prepared[previous.Offset+len(previous.Text) : p.Offset])
		}
		if isName(previous, p) {
			prepared[previous.Offset] = 'X'
		}
		if strings.HasPrefix(p.Text, `inline"`) {
			prepared[p.Offset] = 'X'
		}
		previous = p
	}
	return prepared, nil
}

// canContinue says if a { on the next line belongs to what ends with the token.
func canContinue(last copies.Piece) bool {
	return last.Text != "" && last.Text != "}" && last.Text != ";"
}

// joinLines takes away the line breaks and comments in what is between two tokens. After a blank line the { is a block of its
// own, so then it does nothing.
func joinLines(between []byte) {
	lines := strings.Split(string(between), "\n")
	for _, line := range lines[1 : len(lines)-1] {
		if strings.TrimSpace(line) == "" {
			return
		}
	}
	for i := range between {
		between[i] = ' '
	}
}

// isName is for a word that Scala 3 has a use for, but that is a name here. tree-sitter can't always tell.
func isName(word, next copies.Piece) bool {
	switch word.Text {
	case "using": // such as an argument of a Java annotation
		return next.Text == "="
	case "inline": // with a space it can be an inline match
		return next.Text == "(" && next.Offset == word.Offset+len(word.Text)
	case "extension":
		return next.Text != "(" && next.Text != "["
	}
	return false
}
