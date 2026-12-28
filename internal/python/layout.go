package python

import (
	"errors"
	"fmt"
	"strings"

	"github.com/NissesSenap/pejla/internal/copies"
)

// layout checks indentation and brackets in the same way as Python does.
type layout struct {
	code    string
	levels  []indentation // the one of each block that we are in
	open    []copies.Piece
	last    copies.Piece // the last token
	goesOn  bool         // there is a \ at the end of the line
	started bool
}

// indentation is how far in a line starts, with a tab as up to 8 spaces and as 1. Python compares both, so that
// the code means the same whatever a tab is.
type indentation struct{ wide, narrow int }

func (l *layout) add(p copies.Piece) error {
	if !p.IsToken {
		l.goesOn = l.goesOn || strings.HasPrefix(p.Text, "\\")
		return nil
	}
	isFirst := !l.started || p.Line > l.last.LastLine()
	if isFirst && !l.goesOn && len(l.open) == 0 {
		if err := l.newLine(p); err != nil {
			return fmt.Errorf("%d: %w", p.Line, err)
		}
	}
	l.last, l.goesOn, l.started = p, false, true
	return l.bracket(p)
}

// isFurtherOut is for a token in brackets that is first on its line, and less indented than the statement. Then tree-sitter
// can think that the statement ends before it.
func (l *layout) isFurtherOut(p copies.Piece) bool {
	return p.IsToken && len(l.open) > 0 && p.Line > l.last.LastLine() && l.indentationOf(p).wide < l.innermost().wide
}

func (l *layout) bracket(p copies.Piece) error {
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
func (l *layout) newLine(p copies.Piece) error {
	if l.expectsValue() {
		return errors.New("the line before is not finished")
	}
	at := l.indentationOf(p)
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

// indentationOf is for the first token on a line.
func (l *layout) indentationOf(p copies.Piece) indentation {
	var in indentation
	for _, r := range l.code[p.Offset-p.Column+1 : p.Offset] {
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
