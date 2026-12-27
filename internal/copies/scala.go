package copies

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Scala is for Scala 2 and 3.
var Scala = Language{Comment: scalaComment, String: scalaString, Declares: scalaDeclares}

// Only what is often next to each other, and not val, as functions have many of those inside.
var scalaDeclaration = regexp.MustCompile(`^(?:(?:@\w+(?:\([^()\n]*\))?|(?:private|protected)(?:\[\w+\])?|` +
	`override|final|sealed|abstract|implicit|lazy|inline|transparent|open|case)\s+)*(?:def|class|object|trait)\b`)

func scalaDeclares(code string, _ int) int { return len(scalaDeclaration.FindString(code)) }

// scalaComment is for comments that can have others inside them.
func scalaComment(code string) int {
	if !strings.HasPrefix(code, "/*") {
		return goComment(code)
	}
	depth := 0
	for at := 0; at+1 < len(code); at++ {
		switch code[at : at+2] {
		case "/*":
			depth++
			at++
		case "*/":
			depth--
			at++
		}
		if depth == 0 {
			return at + 1
		}
	}
	return unclosed
}

// scalaString also takes 'a', names in backquotes, and what is before the quote in s"...". A quote that isn't closed on its line is
// a sign, as the text in XML can have one. Only what can go over several lines is never closed.
func scalaString(code string) int {
	switch code[0] {
	case '\'':
		return character(code)
	case '`':
		return onLine(quoted(code))
	}
	prefix := leading(code, inWord)
	rest := code[prefix:]
	switch {
	case strings.HasPrefix(rest, `"""`):
		return scalaText(code, prefix, `"""`)
	case strings.HasPrefix(rest, `"`):
		return onLine(scalaText(code, prefix, `"`))
	}
	return 0
}

func onLine(length int) int { return max(length, 0) }

func character(code string) int {
	if strings.HasPrefix(code, "'\n") {
		return 0
	}
	_, n := utf8.DecodeRuneInString(code[1:])
	if strings.HasPrefix(code, `'\`) {
		n = 2 + leading(code[min(3, len(code)):], inWord) // also '\u0041'
	}
	if strings.HasPrefix(code[min(1+n, len(code)):], "'") {
		return 1 + n + 1
	}
	return 0 // a symbol, or a quote in Scala 3
}

// scalaText gives the length of a string with something before the quote, which means that it can have code in it.
func scalaText(code string, prefix int, quote string) int {
	for at := prefix + len(quote); at < len(code); {
		if strings.HasPrefix(code[at:], quote) {
			if quote == `"` {
				return at + 1
			}
			return at + leading(code[at:], func(r rune) bool { return r == '"' }) // the text can end with some
		}
		n := inText(code[at:], quote, prefix > 0)
		if n == unclosed {
			return unclosed
		}
		at += n
	}
	return unclosed
}

// inText gives the length of the next part of a string: a character, or what a $ starts if it can have code.
func inText(code, quote string, hasCode bool) int {
	switch {
	case code[0] == '$' && hasCode:
		return afterDollar(code)
	case quote != `"`:
		return 1
	case code[0] == '\n':
		return unclosed
	case code[0] == '\\':
		return 2
	}
	return 1
}

// afterDollar is for $$ and $", which are the sign itself, and code in braces. A name needs nothing.
func afterDollar(code string) int {
	switch code[1:min(2, len(code))] {
	case "$", `"`:
		return 2
	case "{":
		if n := inBraces(code[1:]); n != unclosed {
			return 1 + n
		}
		return unclosed
	}
	return 1
}

// inBraces gives the length of code up to the brace that closes the first one.
func inBraces(code string) int {
	inside := Language{Comment: scalaComment, String: scalaString}
	depth := 0
	for at := 0; at < len(code); {
		n, _ := inside.next(code[at:])
		if n == unclosed {
			return unclosed
		}
		switch code[at : at+n] {
		case "{":
			depth++
		case "}":
			depth--
		}
		at += n
		if depth == 0 {
			return at
		}
	}
	return unclosed
}

// Comment is one in the code, with the signs that start and end it.
type Comment struct {
	Line int // where it starts
	Text string
}

// Comments gives all of them.
func (l Language) Comments(code string) ([]Comment, error) {
	var all []Comment
	line := 1
	for at := 0; at < len(code); {
		n, _ := l.next(code[at:])
		if n == unclosed {
			return nil, fmt.Errorf("%d: a string or comment that never ends", line)
		}
		text := code[at : at+n]
		if l.Comment(code[at:]) > 0 {
			all = append(all, Comment{line, text})
		}
		line += strings.Count(text, "\n")
		at += n
	}
	return all, nil
}
