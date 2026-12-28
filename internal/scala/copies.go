package scala

import (
	"bytes"
	"slices"

	"github.com/NissesSenap/pejla/internal/accept"
	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
)

// AcceptsCopies gives a function that says why lines, which are a copy of others, are accepted. It gives nil if they aren't.
func AcceptsCopies(file files.File) (func(first, last int) *format.Accepted, error) {
	all, err := acceptedLinesIn(file.Code)
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(a acceptedLines) bool { return !slices.Contains(a.Rules, format.Copy) })
	return func(first, last int) *format.Accepted { return copyAccepted(all, first, last) }, nil
}

// acceptedLines are those from a comment to the end of the definition below it.
type acceptedLines struct {
	accept.Comment
	first, last int
}

// acceptedLinesIn reads all comments in the code.
func acceptedLinesIn(code []byte) ([]acceptedLines, error) {
	if !bytes.Contains(code, []byte(accept.Word)) {
		return nil, nil
	}
	pieces, err := copies.Scala.Pieces(string(code))
	if err != nil {
		return nil, err
	}
	var all []acceptedLines
	tokens := slices.DeleteFunc(slices.Clone(pieces), func(p copies.Piece) bool { return !p.IsToken })
	lineBefore := 0
	for i, p := range pieces {
		isFirst := p.Line > lineBefore // after other code it's not above anything
		lineBefore = p.LastLine()
		if p.IsToken {
			tokens = tokens[1:] // so they are those after p
			continue
		}
		comment, ok := accept.Parse(p.Text)
		if !isFirst || !ok {
			continue
		}
		if last := lastLineBelow(pieces[i:], tokens); last > 0 {
			all = append(all, acceptedLines{comment, p.Line, last})
		}
	}
	return all, nil
}

// copyAccepted needs most of the lines to have a comment. What is left must be too short to be a copy, as
// a copy often has a bit of what is around the function too, such as the last } of an object.
func copyAccepted(all []acceptedLines, first, last int) *format.Accepted {
	var accepted *format.Accepted
	left := 0
	for line := first; line <= last; line++ {
		i := slices.IndexFunc(all, func(a acceptedLines) bool { return a.first <= line && line <= a.last })
		if i < 0 {
			left++
		} else if accepted == nil {
			accepted = &format.Accepted{Reason: all[i].Reason}
		}
	}
	if left >= copies.MinLines || 2*left >= last-first+1 {
		return nil
	}
	return accepted
}

// lastLineBelow gives the last line of the definition below a comment, which is the first piece, or 0 if there is none. The tokens are those after it.
// It works from words and signs, as copies are also found in code that we can't parse. So a definition goes on until a line isn't indented more than its first one. For code with an
// odd layout that can be too early, so that a copy is shown and not hidden.
func lastLineBelow(pieces, tokens []copies.Piece) int {
	tokens = tokens[annotations(tokens):]
	if len(tokens) == 0 {
		return 0
	}
	// An annotation, or the comment itself, can be before it on its line.
	indent := pieces[slices.IndexFunc(pieces, func(p copies.Piece) bool { return p.LastLine() >= tokens[0].Line })].Column
	if indent < pieces[0].Column { // the comment is last in something, and this comes after that
		return 0
	}
	last, depth := 0, 0
	for _, t := range tokens {
		if startsNext(t, last, indent) {
			break
		}
		if depth += bracket(t); depth < 0 { // the end of what the definition is in
			break
		}
		last = t.LastLine()
	}
	return last
}

// startsNext says if a token is the start of something else. The definition went on until the line before, and has the indentation.
func startsNext(t copies.Piece, lineBefore, indent int) bool {
	if lineBefore == 0 { // it's the start of the definition itself
		return false
	}
	if t.Line == lineBefore || t.Column > indent {
		return false
	}
	return t.Column < indent || !continues(t, lineBefore)
}

// continues says if a line that starts with the token, and has the same indentation as the definition, can be a part of it.
func continues(t copies.Piece, lineBefore int) bool {
	switch t.Text {
	case ")", "]", "}", "=", "else", "catch", "finally", "yield":
		return true
	case "{":
		return t.Line == lineBefore+1 // after a blank line it's a block of its own, as in Scala
	}
	return false
}

// annotations gives how many tokens the annotations at the start are. They can be on lines of their own.
func annotations(tokens []copies.Piece) int {
	textAt := func(i int) string {
		if i < len(tokens) {
			return tokens[i].Text
		}
		return ""
	}
	n := 0
	for textAt(n) == "@" {
		n += 2 // with the name
		for textAt(n) == "." {
			n += 2
		}
		for slices.Contains([]string{"(", "["}, textAt(n)) {
			n += group(tokens[n:])
		}
	}
	return min(n, len(tokens))
}

// group gives how many tokens there are until the bracket that is first is closed.
func group(tokens []copies.Piece) int {
	depth := 0
	for i, t := range tokens {
		if depth += bracket(t); depth == 0 {
			return i + 1
		}
	}
	return len(tokens)
}

func bracket(t copies.Piece) int {
	switch t.Text {
	case "(", "[", "{":
		return 1
	case ")", "]", "}":
		return -1
	}
	return 0
}
