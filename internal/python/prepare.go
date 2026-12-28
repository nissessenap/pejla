package python

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
)

// prepare gives a copy of the code for tree-sitter, where each token is where it was. Between them are only spaces, with a line
// break and a space for each block before a statement, as tree-sitter can read comments and broken lines wrong. It also changes syntax that tree-sitter can't
// read yet, to something else that we count in the same way. What that is for is in docs/languages.md.
func prepare(code []byte, tokens []token) ([]byte, error) {
	p := preparer{code: bytes.Repeat([]byte(" "), len(code)), tokens: tokens}
	if bytes.HasPrefix(code, []byte(files.ByteOrderMark)) { // spaces would be an indentation
		p.write(0, files.ByteOrderMark)
	}
	for i, t := range tokens {
		if t.isFirst && i > 0 {
			newLine := "\n" + strings.Repeat(" ", t.level) // each level has at least one space or tab, so there is room
			p.write(t.Offset-len(newLine), newLine)
		}
		p.write(t.Offset, t.Text)
		if err := p.change(i); err != nil {
			return nil, fmt.Errorf("%d:%d: %w", t.Line, t.Column, err)
		}
	}
	return p.code, nil
}

type preparer struct {
	code   []byte
	tokens []token
	open   []bracket
}

// bracket is one that isn't closed.
type bracket struct {
	kind    bracketKind
	first   int // the token after it
	lambdas int // how many we are in the parameters of
	commas  int
}

type bracketKind int

const (
	other     bracketKind = iota
	subscript             // a[b]
	typeNames             // def f[T]
	subject               // match [a]:
)

func (p *preparer) write(at int, text string) { copy(p.code[at:], text) }

// before gives the text of the token that is n before i.
func (p *preparer) before(i, n int) string {
	if i < n {
		return ""
	}
	return p.tokens[i-n].Text
}

func (p *preparer) change(i int) error {
	t := p.tokens[i]
	if t.isString() {
		p.changeFormats(t)
	} else {
		p.write(t.Offset, strings.ReplaceAll(t.Text, "+", "-")) // for case +1. In other code we count both in the same way
	}
	p.changeLazy(i)
	if p.before(i, 1) == "_" && isEquals(t.Text) { // case A(_=1)
		p.write(p.tokens[i-1].Offset, "x")
	}
	if len(p.open) > 0 {
		if err := p.changeIn(&p.open[len(p.open)-1], i); err != nil {
			return err
		}
	}
	p.changeBracket(i)
	return nil
}

// changeFormats is for f"{a:=^80}", which tree-sitter reads as a := in an expression.
func (p *preparer) changeFormats(t token) {
	for _, colon := range copies.PythonFormats(t.Text) {
		if strings.HasPrefix(t.Text[colon:], ":=") {
			p.write(t.Offset+colon+1, "<")
		}
	}
}

func isEquals(sign string) bool {
	return strings.HasPrefix(sign, "=") && !strings.HasPrefix(sign, "==")
}

// changeLazy is for lazy import a. It moves the import to where the word lazy is, as that has the right indentation.
func (p *preparer) changeLazy(i int) {
	t := p.tokens[i]
	if t.isFirst || p.before(i, 1) != "lazy" || t.Text != "import" && t.Text != "from" {
		return
	}
	lazy, before := p.tokens[i-1], p.before(i, 2)
	if lazy.isFirst || before == ";" || strings.HasSuffix(before, ":") {
		p.write(lazy.Offset, strings.Repeat(" ", t.Offset+len(t.Text)-lazy.Offset))
		p.write(lazy.Offset, t.Text)
	}
}

// changeIn is for a token directly in a bracket, or the one that closes it.
func (p *preparer) changeIn(in *bracket, i int) error {
	text := p.tokens[i].Text
	if in.isLambda(text) {
		return nil
	}
	switch {
	case text == ",":
		in.commas++
	case text == "for":
		p.changeComprehension(in)
	case in.kind == subscript:
		p.changeSubscript(in, i)
	case in.kind == typeNames:
		return p.changeTypeName(i)
	}
	return nil
}

// isLambda says if a token is in the parameters of a lambda, or around them. They can have the same signs as the bracket.
func (in *bracket) isLambda(text string) bool {
	if text == "lambda" {
		in.lambdas++
		return true
	}
	if in.lambdas > 0 && strings.HasPrefix(text, ":") {
		in.lambdas--
		return true
	}
	return in.lambdas > 0
}

// changeComprehension is for {**a for a in b}, when we have come to the for.
func (p *preparer) changeComprehension(in *bracket) {
	open := p.tokens[in.first-1].Text
	if in.commas == 0 && isUnpacking(p.tokens[in.first].Text, open) {
		p.changeStars(in.first)
	}
}

// changeSubscript is for a[*(b)].
func (p *preparer) changeSubscript(in *bracket, i int) {
	startsItem := i == in.first || p.before(i, 1) == ","
	if startsItem && isUnpacking(p.tokens[i].Text, "[") {
		p.changeStars(i)
	}
}

// changeTypeName is for def f[T = int] and def f[*T = *a].
func (p *preparer) changeTypeName(i int) error {
	text := p.tokens[i].Text
	switch {
	case isEquals(text):
		return p.changeDefault(i)
	case p.before(i, 1) == "=" && isUnpacking(text, "["):
		p.changeStars(i)
	}
	return nil
}

// isUnpacking says if a sign that is first in a bracket has a * that Python allows there, or a **.
func isUnpacking(sign, open string) bool {
	stars := starsIn(sign)
	return stars == 1 || stars == 2 && open == "{"
}

func starsIn(sign string) int { return len(sign) - len(strings.TrimLeft(sign, "*")) }

// changeStars makes a - of them, which needs a value after it too.
func (p *preparer) changeStars(i int) {
	at, stars := p.tokens[i].Offset, starsIn(p.tokens[i].Text)
	p.write(at, strings.Repeat(" ", stars-1)+"-")
}

// changeDefault is for def f[T = int], which becomes def f[T , int]. The = can be written together with a * after it.
func (p *preparer) changeDefault(i int) error {
	t, next := p.tokens[i], p.tokens[i+1] // there is one, as all brackets are closed
	if next.Text == "," || next.Text == "]" {
		return fmt.Errorf("nothing after the %s", t.Text)
	}
	p.write(t.Offset, ",")
	if strings.HasPrefix(t.Text, "=*") {
		p.write(t.Offset+1, "-")
	}
	return nil
}

func (p *preparer) changeBracket(i int) {
	t := p.tokens[i]
	switch t.Bracket() {
	case 1:
		kind := p.kindOf(i)
		if kind == subject {
			p.write(t.Offset, "{")
		}
		p.open = append(p.open, bracket{kind: kind, first: i + 1})
	case -1:
		last := len(p.open) - 1 // there is one, as the layout is checked first
		if p.open[last].kind == subject {
			p.write(t.Offset, "}")
		}
		p.open = p.open[:last]
	}
}

func (p *preparer) kindOf(i int) bracketKind {
	t := p.tokens[i]
	if t.isFirst || i == 0 {
		return other
	}
	last := p.tokens[i-1]
	switch {
	case last.isFirst && last.Text == "match" && p.startsBlock(i):
		return subject
	case t.Text != "[":
		return other
	case isDefinitionWord(p.before(i, 2)):
		return typeNames
	case last.endsValue():
		return subscript
	}
	return other
}

func isDefinitionWord(word string) bool { return word == "def" || word == "class" || word == "type" }

// startsBlock says if the line that the token is in ends with a colon. Then match [a]: is not a type for match[a].
func (p *preparer) startsBlock(i int) bool {
	for i++; i < len(p.tokens) && !p.tokens[i].isFirst; i++ {
	}
	return strings.HasSuffix(p.tokens[i-1].Text, ":")
}
