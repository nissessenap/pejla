package typescript

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	tsc "github.com/microsoft/TypeScript/tsc/pejla"
)

// declaration is what often comes after a function. It can be inside one too, as with def in Scala.
// These words can also be names, as in <a class="b"> and { enum: 1 }.
var declaration = regexp.MustCompile(`^((?:(?:export|default|declare|abstract|async|const)\s+)*(?:function|class|interface|enum|namespace))(?:\s*[*({]|\s+[\p{L}_$])`)

// atTop is what is often inside functions, so only counts in the first column.
var atTop = regexp.MustCompile(`^(?:import|export|const|let|type)\b`)

func declares(code string, column int) int {
	n := 0
	if found := declaration.FindStringSubmatch(code); found != nil {
		n = len(found[1])
	}
	if n == 0 && column == 1 {
		n = len(atTop.FindString(code))
	}
	return n
}

// neverEnds are the errors that make the parser read the rest of the file as something else.
var neverEnds = []*tsc.Message{
	tsc.Asterisk_Slash_expected, tsc.Unterminated_template_literal,
	tsc.Unterminated_string_literal, tsc.Unterminated_regular_expression_literal,
}

// pieces gives an error only for a string or comment that never ends. For other errors the parser goes on after them.
func pieces(file files.File) ([]copies.Piece, error) {
	s, err := parse(file)
	if err != nil {
		return nil, err
	}
	for _, d := range s.tree.Diagnostics() {
		if slices.ContainsFunc(neverEnds, func(m *tsc.Message) bool { return m.Code() == d.Code() }) {
			return nil, s.errorFrom(d)
		}
	}
	return s.readPieces(true), nil
}

// reader finds the pieces. Only the parser can tell a regular expression, a template or the text in JSX from other code. It
// has a node for each of those, but none for most signs and words, so those are read between the nodes.
type reader struct {
	*source
	scanner *tsc.Scanner
	at      int // the end of the last token
	pieces  []copies.Piece
	whole   bool // a template is one token, with the code in it
}

func (s *source) readPieces(wholeTemplates bool) []copies.Piece {
	r := reader{source: s, scanner: tsc.NewScanner(), whole: wholeTemplates}
	r.scanner.SetText(s.code)
	r.scanner.SetLanguageVariant(s.tree.LanguageVariant)
	r.node(s.tree.AsNode())
	r.comments(len(s.code))
	return r.pieces
}

func (r *reader) node(n *tsc.Node) {
	if n.Kind <= tsc.KindLastToken || r.whole && (n.Kind == tsc.KindTemplateExpression || n.Kind == tsc.KindTemplateLiteralType) {
		r.token(start(r.code, n), n.End(), n.Kind == tsc.KindJsxText)
		return
	}
	for _, c := range children(n) {
		r.signs(c.Pos())
		r.node(c)
	}
	r.signs(n.End())
}

// children are in order, and without what the parser adds for code that is missing.
func children(n *tsc.Node) []*tsc.Node {
	var all []*tsc.Node
	n.ForEachChild(func(c *tsc.Node) bool {
		if c.End() > c.Pos() {
			all = append(all, c)
		}
		return false
	})
	slices.SortStableFunc(all, func(a, b *tsc.Node) int { return cmp.Compare(a.Pos(), b.Pos()) })
	return all
}

// start is without the comments and spaces before the node, which its position has.
func start(code string, n *tsc.Node) int {
	if n.Kind == tsc.KindJsxText {
		return n.Pos()
	}
	return tsc.SkipTrivia(code, n.Pos())
}

// signs reads up to where the next node is, or the end of this one.
func (r *reader) signs(end int) {
	r.scanner.ResetPos(r.at)
	for r.at < end {
		if r.scanner.Scan() == tsc.KindEndOfFile || r.scanner.TokenEnd() > end {
			return
		}
		r.token(r.scanner.TokenStart(), r.scanner.TokenEnd(), false)
	}
}

func (r *reader) token(start, end int, isProse bool) {
	text := r.code[start:end]
	trimmed := strings.TrimLeftFunc(text, unicode.IsSpace) // only the text in JSX can have spaces around it
	start += len(text) - len(trimmed)
	r.comments(start)
	r.add(copies.Piece{Offset: start, Text: strings.TrimRightFunc(trimmed, unicode.IsSpace), IsToken: true, IsProse: isProse})
	r.at = max(r.at, end)
}

var comment = regexp.MustCompile(`//.*|/\*(?s:.*?)\*/|^#!.*`)

// comments adds those since the last token. There is nothing else there but spaces.
func (r *reader) comments(end int) {
	if r.at >= end {
		return
	}
	for _, at := range comment.FindAllStringIndex(r.code[r.at:end], -1) {
		r.add(copies.Piece{Offset: r.at + at[0], Text: strings.TrimRight(r.code[r.at+at[0]:r.at+at[1]], "\r")})
	}
}

// add fills in where the piece is.
func (r *reader) add(p copies.Piece) {
	if p.Text == "" {
		return
	}
	p.Line = r.line(p.Offset)
	p.Column = p.Offset - r.starts[p.Line-1] + 1
	r.pieces = append(r.pieces, p)
}

// lines gives those with comments, and those with code.
func (s *source) lines() (comments, code map[int]bool) {
	comments, code = map[int]bool{}, map[int]bool{}
	for _, p := range s.pieces {
		if p.IsToken {
			addLines(code, p)
			continue
		}
		for line := p.Line; line <= p.LastLine(); line++ {
			comments[line] = true
		}
	}
	return comments, code
}

// addLines counts a blank line in a string as code, but not one in the text in JSX, where it means nothing.
func addLines(lines map[int]bool, token copies.Piece) {
	isString := strings.ContainsAny(token.Text[:1], "`'\"}") // in a template, what comes after some code starts with }
	for i, text := range strings.Split(token.Text, "\n") {
		if isString || strings.TrimSpace(text) != "" {
			lines[token.Line+i] = true
		}
	}
}

// continues is for a line that starts with the token, and has the same indentation as the definition that it can be a part of.
func continues(t copies.Piece, lineBefore int) bool {
	switch t.Text {
	case ")", "]", "}", ">", "=", "else", "catch", "finally":
		return true
	case "{":
		return t.Line == lineBefore+1
	}
	return false
}
