package python

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
)

// token is a word, a sign or a string.
type token struct {
	copies.Piece
	isFirst bool // on its line, which doesn't go on from the one before
	level   int  // how many blocks it's in, if it's first
}

func (t token) isString() bool { return strings.ContainsAny(t.Text, `"'`) }

// endsValue says if a [ after it gets something from a value, and doesn't start a list.
func (t token) endsValue() bool {
	isPattern := t.isFirst && t.Text == "case"
	return t.Bracket() == -1 || t.isString() || word.MatchString(t.Text) && !keywords[t.Text] && !isPattern
}

var word = regexp.MustCompile(`^[\pL\pN_]+$`)

// keywords are those that a list can come after.
var keywords = map[string]bool{
	"and": true, "assert": true, "await": true, "del": true, "elif": true, "else": true, "except": true, "for": true, "from": true, "if": true, "in": true, "is": true,
	"lambda": true, "not": true, "or": true, "raise": true, "return": true, "while": true, "with": true, "yield": true,
}

// layout checks indentation and brackets in the same way as Python does.
type layout struct {
	code   string
	levels []indentation // the one of each block that we are in
	open   []token
	last   token // the last one
	goesOn goesOn
}

// goesOn is for a \ at the end of a line.
type goesOn struct {
	line   int    // the one after it, or 0
	alone  bool   // there is nothing before the \
	indent string // then the first line with spaces is the one that counts
}

// indentation is how far in a line starts, with a tab as up to 8 spaces and as 1. Python compares both, so that
// the code means the same whatever a tab is.
type indentation struct{ wide, narrow int }

// tokensIn gives an error if the indentation, a bracket or a space is wrong, as tree-sitter lets much of that pass.
func tokensIn(code string, pieces []copies.Piece) ([]token, error) {
	l := layout{code: code, levels: []indentation{{}}}
	var all []token
	end := 0 // of the piece before
	for _, p := range append(slices.Clone(pieces), copies.Piece{Offset: len(code)}) {
		if space := strings.Trim(code[end:p.Offset], " \t\f\r\n"+files.ByteOrderMark); space != "" {
			return nil, fmt.Errorf("%d: %q is not a space in Python", max(p.Line, 1), space)
		}
		end = p.Offset + len(p.Text)
		switch {
		case p.IsToken:
			t, err := l.add(p)
			if err != nil {
				return nil, err
			}
			all = append(all, t)
		case strings.HasPrefix(p.Text, "\\"):
			l.lineGoesOn(p)
		}
	}
	return all, l.end()
}

func (l *layout) lineGoesOn(p copies.Piece) {
	if l.goesOn.line != p.Line {
		l.goesOn = goesOn{alone: len(l.open) == 0 && p.Line > l.last.LastLine()}
	}
	if l.goesOn.alone && l.goesOn.indent == "" {
		l.goesOn.indent = l.before(p)
	}
	l.goesOn.line = p.Line + 1
}

func (l *layout) add(p copies.Piece) (token, error) {
	t := token{Piece: p}
	if t.Text == "`" { // tree-sitter doesn't say that it's there
		return t, fmt.Errorf("%d:%d: this is Python 2, and pejla only reads Python 3", p.Line, p.Column)
	}
	if t.isFirst = l.startsLine(p); t.isFirst {
		indent := l.before(p)
		if l.goesOn.line == p.Line && l.goesOn.indent != "" {
			indent = l.goesOn.indent
		}
		if err := l.newLine(indentationOf(indent)); err != nil {
			return t, fmt.Errorf("%d: %w", p.Line, err)
		}
		t.level = len(l.levels) - 1
	}
	l.last, l.goesOn = t, goesOn{}
	return t, l.bracket(t)
}

// startsLine is not for a line that goes on from the one before.
func (l *layout) startsLine(p copies.Piece) bool {
	if len(l.open) > 0 {
		return false
	}
	if l.goesOn.line == p.Line {
		return l.goesOn.alone
	}
	return p.Line > l.last.LastLine()
}

// before gives what is before the first piece on a line.
func (l *layout) before(p copies.Piece) string { return l.code[p.Offset-p.Column+1 : p.Offset] }

func (l *layout) bracket(p token) error {
	switch p.Bracket() {
	case 1:
		l.open = append(l.open, p)
	case -1:
		last := len(l.open) - 1
		if last < 0 || !closes(l.open[last].Text, p.Text) {
			return fmt.Errorf("%d:%d: %s closes nothing", p.Line, p.Column, p.Text)
		}
		l.open = l.open[:last]
	}
	return nil
}

func closes(open, closing string) bool { return strings.Contains("() [] {}", open+closing) }

// newLine is for the first token of a statement.
func (l *layout) newLine(at indentation) error {
	if l.expectsValue() {
		return errors.New("the line before is not finished")
	}
	if l.expectsBlock() {
		if !l.innermost().isLess(at) {
			return errors.New("expected an indented block")
		}
		l.levels = append(l.levels, at)
		return nil
	}
	for at.wide < l.innermost().wide {
		l.levels = l.levels[:len(l.levels)-1]
	}
	if at != l.innermost() {
		return errors.New("the indentation is not that of any block around it")
	}
	return nil
}

func (l *layout) innermost() indentation { return l.levels[len(l.levels)-1] }

// expectsBlock is after the : of an if and so on.
func (l *layout) expectsBlock() bool { return strings.HasSuffix(l.last.Text, ":") }

// expectsValue is after a =, which tree-sitter lets pass.
func (l *layout) expectsValue() bool { return strings.HasSuffix(l.last.Text, "=") }

func (l *layout) end() error {
	switch {
	case l.expectsValue():
		return fmt.Errorf("%d: the line is not finished", l.last.Line)
	case len(l.open) > 0:
		first := l.open[0]
		return fmt.Errorf("%d:%d: %s is never closed", first.Line, first.Column, first.Text)
	case l.expectsBlock():
		return fmt.Errorf("%d: expected an indented block after this", l.last.Line)
	}
	return nil
}

func (i indentation) isLess(other indentation) bool {
	return i.wide < other.wide && i.narrow < other.narrow
}

func indentationOf(spaces string) indentation {
	var in indentation
	for _, r := range spaces {
		switch r {
		case ' ':
			in = indentation{in.wide + 1, in.narrow + 1}
		case '\t':
			in = indentation{(in.wide/8 + 1) * 8, in.narrow + 1}
		case '\f':
			in = indentation{}
		}
	}
	return in
}
