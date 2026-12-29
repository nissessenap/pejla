package measure

import (
	"bytes"
	"slices"

	"github.com/NissesSenap/pejla/internal/accept"
	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/limits"
)

// AcceptsCopies gives a function that says why lines, which are a copy of others or similar to them, are accepted. It gives nil if they aren't.
func (l Language) AcceptsCopies(file files.File) (func(rule string, first, last int) *format.Accepted, error) {
	all, err := l.acceptedIn(file)
	if err != nil {
		return nil, err
	}
	return func(rule string, first, last int) *format.Accepted {
		if rule == format.Similar { // the lines are a whole function
			return acceptedBy(all, rule, first)
		}
		ours := slices.DeleteFunc(slices.Clone(all), func(a acceptedLines) bool { return !slices.Contains(a.Rules, rule) })
		return copyAccepted(ours, first, last)
	}, nil
}

// acceptedLines are those from a comment to the end of the definition below it.
type acceptedLines struct {
	accept.Comment
	first, last int
	aboveAll    bool // there is no code above the comment
}

// acceptedIn reads all comments in the file.
func (l Language) acceptedIn(file files.File) ([]acceptedLines, error) {
	if !bytes.Contains(file.Code, []byte(accept.Word)) {
		return nil, nil
	}
	pieces, err := l.Copies.PiecesOf(file)
	if err != nil {
		return nil, err
	}
	var all []acceptedLines
	tokens := slices.DeleteFunc(slices.Clone(pieces), func(p copies.Piece) bool { return !p.IsToken })
	firstToken := slices.IndexFunc(pieces, func(p copies.Piece) bool { return p.IsToken })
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
		if last := l.lastLineBelow(pieces[i:], tokens); last > 0 {
			all = append(all, acceptedLines{comment, p.Line, last, i < firstToken})
		}
	}
	return all, nil
}

// acceptedBy gives the reason in the first comment that is for the rule and the definition that the line is in, or nil.
func acceptedBy(all []acceptedLines, rule string, line int) *format.Accepted {
	for _, a := range all {
		if a.first <= line && line <= a.last && slices.Contains(a.Rules, rule) {
			return &format.Accepted{Reason: a.Reason}
		}
	}
	return nil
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
	if left >= limits.Of(limits.Copies, format.Copy) || 2*left >= last-first+1 {
		return nil
	}
	return accepted
}

// lastLineBelow gives the last line of the definition below a comment, which is the first piece, or 0 if there is none. The tokens are those after it.
// It works from words and signs, as copies are also found in code that we can't parse. So a definition goes on until a line isn't indented more than its first one. For code with an
// odd layout that can be too early, so that a copy is shown and not hidden.
func (l Language) lastLineBelow(pieces, tokens []copies.Piece) int {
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
		if l.startsNext(t, last, indent) {
			break
		}
		if depth += t.Bracket(); depth < 0 { // the end of what the definition is in
			break
		}
		last = t.LastLine()
	}
	return last
}

// startsNext says if a token is the start of something else. The definition went on until the line before, and has the indentation.
func (l Language) startsNext(t copies.Piece, lineBefore, indent int) bool {
	if lineBefore == 0 { // it's the start of the definition itself
		return false
	}
	if t.Line == lineBefore || t.Column > indent {
		return false
	}
	return t.Column < indent || !l.Continues(t, lineBefore)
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
		n++
		if textAt(n) != "(" { // @(a) has no name
			n++
		}
		for {
			switch textAt(n) {
			case ".": // with the name after it
				n += 2
				continue
			case "<": // its types, in TypeScript
				n += types(tokens[n:])
				continue
			case "(", "[":
				n += group(tokens[n:])
				continue
			}
			break
		}
	}
	return min(n, len(tokens))
}

// types gives how many tokens there are until the < that is first is closed.
func types(tokens []copies.Piece) int {
	depth := 0
	for i, t := range tokens {
		switch t.Text {
		case "<":
			depth++
		case ">":
			depth--
		}
		if depth == 0 {
			return i + 1
		}
	}
	return len(tokens)
}

// group gives how many tokens there are until the bracket that is first is closed.
func group(tokens []copies.Piece) int {
	depth := 0
	for i, t := range tokens {
		if depth += t.Bracket(); depth == 0 {
			return i + 1
		}
	}
	return len(tokens)
}
