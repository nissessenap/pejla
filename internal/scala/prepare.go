package scala

import (
	"slices"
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
	prepared := slices.Clone(code)
	var beforePrevious, previous copies.Piece // the last two tokens
	var comments []copies.Piece               // after them
	inImport := false
	for _, p := range all {
		if !p.IsToken {
			comments = append(comments, p)
			continue
		}
		if p.Line > previous.LastLine() {
			if p.Text == "{" && !inImport && canContinue(previous) {
				joinLines(prepared, previous.Offset+len(previous.Text), p.Offset, comments)
			}
			inImport = p.Text == "import" || p.Text == "export"
		}
		if isName(previous, p) && beforePrevious.Text != "end" {
			prepared[previous.Offset] = 'X'
		}
		if strings.HasPrefix(p.Text, `inline"`) {
			prepared[p.Offset] = 'X'
		}
		beforePrevious, previous, comments = previous, p, nil
	}
	return prepared, nil
}

// canContinue says if a { on the next line belongs to what ends with the token. After a word such as "then" it does too, but
// tree-sitter knows that. In Scala 3 it can also be the first of several statements there, which the line break shows.
func canContinue(last copies.Piece) bool {
	switch last.Text {
	case "", "}", ";", ":", "=", "=>", "?=>", "<-", "then", "else", "do", "try", "finally", "yield", "return", "throw":
		return false
	}
	return true
}

// joinLines takes away the line breaks in what is between two tokens, and the comments that end with one. After a blank line the {
// is a block of its own, so then it does nothing. Nor does it in XML, where a // can be a part of the text.
func joinLines(code []byte, start, end int, comments []copies.Piece) {
	lines := strings.Split(string(code[start:end]), "\n")
	for _, line := range lines[1 : len(lines)-1] {
		if strings.TrimSpace(line) == "" {
			return
		}
	}
	for _, c := range comments {
		if strings.HasPrefix(c.Text, "//") && strings.Contains(c.Text, "</") {
			return
		}
	}
	for _, c := range comments {
		if strings.HasPrefix(c.Text, "//") {
			copy(code[c.Offset:], strings.Repeat(" ", len(c.Text)))
		}
	}
	for i := start; i < end; i++ {
		if code[i] == '\n' || code[i] == '\r' {
			code[i] = ' '
		}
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
