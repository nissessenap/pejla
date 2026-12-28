package copies

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/NissesSenap/pejla/internal/files"
)

// token is a word, a sign or a string.
type token struct {
	id                          int // equal for tokens with the same text
	firstLine, column, lastLine int
	declares                    bool // it's the first word of a function or something like that
}

// corpus has the tokens of all files after each other. Each file ends with a token that is equal to no other, so
// that no copy goes from one file into the next.
type corpus struct {
	tokens []token
	files  []span // the tokens of each file, without the one that ends it
	ids    map[string]int
}

// add adds nothing if there is an error.
func (c *corpus) add(language Language, file files.File) error {
	start := len(c.tokens)
	code := string(file.Code)
	line, lineStart := 1, 0
	declared := 0 // where the first words of the last declaration end
	for at := 0; at < len(code); {
		length, isToken := language.next(code[at:])
		if length == unclosed {
			c.tokens = c.tokens[:start]
			return fmt.Errorf("%s:%d: a string or comment that never ends", file.Name, line)
		}
		text := code[at : at+length]
		newlines := strings.Count(text, "\n")
		if isToken {
			column := at - lineStart + 1
			declares := false
			if at >= declared && language.Declares != nil {
				declared = at + language.Declares(code[at:], column)
				declares = declared > at
			}
			c.tokens = append(c.tokens, token{c.id(text), line, column, line + newlines, declares})
		}
		if newlines > 0 {
			line += newlines
			lineStart = at + strings.LastIndexByte(text, '\n') + 1
		}
		at += length
	}
	c.files = append(c.files, span{start, len(c.tokens)})
	c.tokens = append(c.tokens, token{id: -len(c.files), declares: true})
	return nil
}

func (c *corpus) id(text string) int {
	id, ok := c.ids[text]
	if !ok {
		id = len(c.ids)
		c.ids[text] = id
	}
	return id
}

// next gives the length of what code starts with, and if it is a token. Comments and spaces are not.
func (l Language) next(code string) (length int, isToken bool) {
	if n := l.Comment(code); n != 0 {
		return n, false
	}
	if n := l.String(code); n != 0 {
		return n, true
	}
	if n := leading(code, unicode.IsSpace); n > 0 {
		return n, false
	}
	if n := word(code); n > 0 {
		return n, true
	}
	if n := l.sign(code); n > 0 {
		return n, true
	}
	_, n := utf8.DecodeRuneInString(code) // a bracket, a comma and so on, one at a time
	return n, true
}

var number = regexp.MustCompile(`^[0-9]\w*\.[0-9]\w*`)

// word gives the length of a word or a number, which can have a decimal point.
func word(code string) int {
	if decimal := number.FindString(code); decimal != "" {
		return len(decimal)
	}
	return leading(code, inWord)
}

// sign gives the length of a sign such as := or &&, which can have a comment directly after it.
func (l Language) sign(code string) int {
	for n := range len(code) {
		if !strings.Contains("+-*/%&|^<>=!:~?@#.", code[n:n+1]) || l.Comment(code[n:]) != 0 {
			return n
		}
	}
	return len(code)
}

// leading gives the length of the part that code starts with where every character is of the kind.
func leading(code string, kind func(rune) bool) int {
	if end := strings.IndexFunc(code, func(r rune) bool { return !kind(r) }); end >= 0 {
		return end
	}
	return len(code)
}

func inWord(r rune) bool { return r == '_' || unicode.In(r, unicode.Letter, unicode.Digit) }
