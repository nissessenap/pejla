package copies

import (
	"regexp"
	"strings"
)

// Python is for Python 3. The indentation makes no difference to it, as spaces don't in any language.
var Python = Language{Comment: pythonComment, String: func(code string) int { return pythonString(code, 0) }, Declares: pythonDeclares}

var pythonDeclaration = regexp.MustCompile(`^(?:@[\w.]+(?:\([^()\n]*\))?\s+)*(?:(?:async\s+)?def|class)\b`)

func pythonDeclares(code string, _ int) int { return len(pythonDeclaration.FindString(code)) }

const byteOrderMark = "\uFEFF"

// pythonComment is also for a \ at the end of a line, which only says that the line goes on.
func pythonComment(code string) int {
	switch {
	case code[0] == '#':
		return leading(code, func(r rune) bool { return r != '\n' && r != '\r' })
	case strings.HasPrefix(code, "\\\n"), strings.HasPrefix(code, "\\\r\n"):
		return strings.IndexByte(code, '\n') + 1
	case strings.HasPrefix(code, byteOrderMark):
		return len(byteOrderMark)
	}
	return 0
}

var pythonStringStart = regexp.MustCompile(`^(?i:[bu]|br|rb|([ft]r?|r[ft]?))?("""|'''|"|')`)

// pythonString takes the whole of an f-string, with the code in it.
func pythonString(code string, depth int) int {
	start := pythonStringStart.FindStringSubmatch(code)
	if start == nil {
		return 0
	}
	kind := strings.ToLower(start[1])
	text := pythonText{quote: start[2], hasCode: strings.ContainsAny(kind, "ft"), raw: strings.Contains(kind, "r"), depth: depth}
	for at := len(start[0]); at < len(code); {
		if strings.HasPrefix(code[at:], text.quote) {
			return at + len(text.quote)
		}
		n := text.next(code[at:])
		if n == unclosed {
			return unclosed
		}
		at += n
	}
	return unclosed
}

// pythonText is what kind of string it is.
type pythonText struct {
	quote        string
	hasCode, raw bool
	depth        int // how many strings it is in
}

// next gives the length of the next part of the text.
func (t pythonText) next(code string) int {
	switch {
	case code[0] == '\\':
		return t.backslash(code)
	case code[0] == '\n' && len(t.quote) == 1:
		return unclosed
	case t.hasCode && strings.HasPrefix(code, "{{"):
		return 2
	case t.hasCode && code[0] == '{':
		t.depth++
		return t.inBraces(code)
	}
	return 1
}

func (t pythonText) backslash(code string) int {
	switch {
	case t.hasCode && strings.HasPrefix(code, `\{`): // the brace still starts code
		return 1
	case t.hasCode && !t.raw && strings.HasPrefix(code, `\N{`): // the name of a character
		return through(code, 0, "}")
	case strings.HasPrefix(code, "\\\r\n"):
		return 3
	}
	return min(2, len(code))
}

// inBraces gives the length of code up to the brace that closes the first one. After a colon there is no code, but text that says how
// to show the value, which can have other braces in it.
func (t pythonText) inBraces(code string) int {
	if t.depth > maxDepth {
		return unclosed
	}
	inside := Language{Comment: pythonComment, String: func(code string) int { return pythonString(code, t.depth) }}
	open := 0
	for at := 0; at < len(code); {
		n, _ := inside.next(code[at:])
		if n == unclosed {
			return unclosed
		}
		token := Piece{Text: code[at : at+n]}
		if colon := inside.colonIn(code[at:], n); open == 1 && colon >= 0 {
			return t.showAs(code, at+colon)
		}
		open += token.Bracket()
		at += n
		if open == 0 {
			return at
		}
	}
	return unclosed
}

// colonIn gives where there is one in the sign that code starts with, as in x:>5, or less than 0.
func (l Language) colonIn(code string, length int) int {
	if l.Comment(code) != 0 || l.String(code) != 0 {
		return -1
	}
	return strings.IndexByte(code[:length], ':')
}

// showAs goes on from the colon.
func (t pythonText) showAs(code string, at int) int {
	t.depth++
	for at < len(code) && !strings.HasPrefix(code[at:], t.quote) {
		n := 1
		switch code[at] {
		case '}':
			return at + 1
		case '{':
			n = t.inBraces(code[at:])
		}
		if n == unclosed {
			return unclosed
		}
		at += n
	}
	return unclosed
}
