package copies

import (
	"regexp"
	"strings"
)

// Python is for Python 3. The indentation makes no difference to it, as spaces don't in any language.
var Python = Language{Comment: pythonComment, String: pythonStrings{}.length, Declares: pythonDeclares}

var pythonDeclaration = regexp.MustCompile(`^(?:@[\w.]+(?:\([^()\n]*\))?\s+)*(?:(?:async\s+)?def|class)\b`)

func pythonDeclares(code string, _ int) int { return len(pythonDeclaration.FindString(code)) }

// pythonComment is also for a \ at the end of a line, which only says that the line goes on.
func pythonComment(code string) int {
	switch {
	case code[0] == '#':
		return leading(code, func(r rune) bool { return r != '\n' && r != '\r' })
	case strings.HasPrefix(code, "\\\n"), strings.HasPrefix(code, "\\\r\n"):
		return strings.IndexByte(code, '\n') + 1
	}
	return 0
}

var pythonStringStart = regexp.MustCompile(`^(?i:[bu]|br|rb|([ft]r?|r[ft]?))?("""|'''|"|')`)

// PythonFormats gives where each colon is that ends the code in an f-string, and starts how to show it: f"{a:>5}". The code is one string.
func PythonFormats(code string) []int {
	var all []int
	pythonStrings{onFormat: func(rest string) { all = append(all, len(code)-len(rest)) }}.length(code)
	return all
}

// pythonStrings has what is around a string.
type pythonStrings struct {
	depth    int               // how many others it is in
	onFormat func(rest string) // gets the code from the colon, or nil
}

// length is that of the whole of an f-string, with the code in it.
func (s pythonStrings) length(code string) int {
	start := pythonStringStart.FindStringSubmatch(code)
	if start == nil {
		return 0
	}
	kind := strings.ToLower(start[1])
	text := pythonText{quote: start[2], hasCode: strings.ContainsAny(kind, "ft"), raw: strings.Contains(kind, "r"), pythonStrings: s}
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
	pythonStrings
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
	inside := Language{Comment: pythonComment, String: t.pythonStrings.length}
	open := 0
	for at := 0; at < len(code); {
		n, isToken := inside.next(code[at:])
		if n == unclosed {
			return unclosed
		}
		token := Piece{Text: code[at : at+n]}
		if colon := colonIn(token.Text); open == 1 && colon >= 0 && isToken {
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

// colonIn gives where there is one in a sign, as in x:>5, or less than 0.
func colonIn(token string) int {
	if strings.ContainsAny(token, `"'`) {
		return -1
	}
	return strings.IndexByte(token, ':')
}

// showAs goes on from the colon.
func (t pythonText) showAs(code string, at int) int {
	t.depth++
	if t.onFormat != nil {
		t.onFormat(code[at:])
	}
	for at < len(code) && !strings.HasPrefix(code[at:], t.quote) {
		n := 1
		switch code[at] {
		case '}':
			return at + 1
		case '{':
			n = t.inBraces(code[at:])
		case '\\':
			n = t.backslash(code[at:])
		}
		if n == unclosed {
			return unclosed
		}
		at += n
	}
	return unclosed
}
