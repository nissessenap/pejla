package copies

import (
	"regexp"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sync/errgroup"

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

	minLines     int // of a copy, and of similar functions
	leastSimilar percent
}

// readAtOnce is how many files have their pieces in memory at the same time, as those take far more room than the tokens.
const readAtOnce = 256

type readFile struct {
	pieces []Piece
	err    error
}

// readAll reads several files at the same time, as that takes longer than comparing them.
func (l Language) readAll(all []files.File) []readFile {
	read := make([]readFile, len(all))
	var work errgroup.Group
	work.SetLimit(runtime.GOMAXPROCS(0))
	for i, file := range all {
		work.Go(func() error {
			read[i].pieces, read[i].err = l.PiecesOf(file)
			return nil
		})
	}
	_ = work.Wait() // each file has its own error
	return read
}

func (c *corpus) add(language Language, file files.File, pieces []Piece) {
	start, code := len(c.tokens), string(file.Code)
	declared := 0 // where the first words of the last declaration end
	for _, p := range pieces {
		if !p.IsToken {
			continue
		}
		text, declares := p.Text, false
		if p.IsProse {
			text = strings.Join(strings.Fields(text), " ")
		} else if p.Offset >= declared && language.Declares != nil {
			declared = p.Offset + language.Declares(code[p.Offset:], p.Column)
			declares = declared > p.Offset
		}
		c.tokens = append(c.tokens, token{c.id(text), p.Line, p.Column, p.LastLine(), declares})
	}
	c.files = append(c.files, span{start, len(c.tokens)})
	c.tokens = append(c.tokens, token{id: -len(c.files), declares: true})
}

// PiecesOf gives all there is in the file but spaces.
func (l Language) PiecesOf(file files.File) ([]Piece, error) {
	if l.Read != nil {
		return l.Read(file)
	}
	return l.Pieces(string(file.Code))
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
