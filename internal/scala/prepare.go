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
	var before position
	var comments []copies.Piece // after the last token
	for _, p := range all {
		if !p.IsToken {
			comments = append(comments, p)
			continue
		}
		last := before.last
		if p.Text == "{" && p.Line > last.LastLine() && before.continuesWith(p) {
			joinLines(prepared, last.Offset+len(last.Text), p.Offset, comments)
		}
		if isName(last, p) && before.secondLast.Text != "end" {
			prepared[last.Offset] = 'X'
		}
		if strings.HasPrefix(p.Text, `inline"`) {
			prepared[p.Offset] = 'X'
		}
		before.add(p)
		comments = nil
	}
	return prepared, nil
}

// position is what we know about a place in the code from the tokens before it.
type position struct {
	secondLast, last copies.Piece
	open             []string // the brackets that aren't closed
	indent           int      // the column where the line starts, or the one with the ( or [ that the line is in
	inImport         bool
	importDepth      int // how many brackets were open at the import
}

func (at *position) add(p copies.Piece) {
	isFirst := p.Line > at.last.LastLine()
	if isFirst && (len(at.open) == 0 || at.open[len(at.open)-1] == "{") {
		at.indent = p.Column
	}
	at.updateImport(p, isFirst)
	switch p.Bracket() {
	case 1:
		at.open = append(at.open, p.Text)
	case -1:
		at.open = at.open[:max(len(at.open)-1, 0)]
	}
	at.secondLast, at.last = at.last, p
}

func (at *position) updateImport(p copies.Piece, isFirst bool) {
	goesOn := at.last.Text == "," || len(at.open) > at.importDepth
	if p.Text == ";" || isFirst && !goesOn {
		at.inImport = false
	}
	startsStatement := isFirst || slices.Contains([]string{"{", ";", ":", "=>"}, at.last.Text) // else it can be a name
	if startsStatement && (p.Text == "import" || p.Text == "export") {
		at.inImport, at.importDepth = true, len(at.open)
	}
}

// continuesWith says if a { on the next line belongs to what is before it.
func (at *position) continuesWith(brace copies.Piece) bool {
	switch at.last.Text {
	case "=", "if", "then", "else", "while", "do", "try", "finally", "yield":
		return brace.Column <= at.indent // indented more, it can be the first of several statements in Scala 3
	case "", "}", ";", ":", "=>", "?=>", "<-", "return", "throw":
		return false
	}
	return !at.inImport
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
		if strings.HasPrefix(c.Text, "//") && (strings.Contains(c.Text, "</") || strings.Contains(c.Text, "/>")) {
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
