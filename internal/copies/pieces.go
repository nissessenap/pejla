package copies

import (
	"fmt"
	"strings"

	"github.com/NissesSenap/pejla/internal/files"
)

// Piece is a comment, or a token: a word, a sign or a string.
type Piece struct {
	Line, Column int // where it starts
	Offset       int // the same, in the whole code
	Text         string
	IsToken      bool
	IsProse      bool // a token with text between tags, where a word is no code, and spaces make no difference
}

// LastLine is where it ends.
func (p Piece) LastLine() int { return p.Line + strings.Count(p.Text, "\n") }

// Pieces gives all there is in the code but spaces.
func (l Language) Pieces(code string) ([]Piece, error) {
	var all []Piece
	start := len(code) - len(strings.TrimPrefix(code, files.ByteOrderMark))
	line, lineStart := 1, start
	for at := start; at < len(code); {
		n, isToken := l.next(code[at:])
		if n == unclosed {
			return nil, fmt.Errorf("%d: a string or comment that never ends", line)
		}
		text := code[at : at+n]
		if isToken || strings.TrimSpace(text) != "" {
			all = append(all, Piece{Line: line, Column: at - lineStart + 1, Offset: at, Text: text, IsToken: isToken})
		}
		if newline := strings.LastIndexByte(text, '\n'); newline >= 0 {
			line += strings.Count(text, "\n")
			lineStart = at + newline + 1
		}
		at += n
	}
	return all, nil
}

// Bracket is 1 if it opens one, -1 if it closes one, and else 0.
func (p Piece) Bracket() int {
	if p.IsProse {
		return 0
	}
	switch p.Text {
	case "(", "[", "{":
		return 1
	case ")", "]", "}":
		return -1
	}
	return 0
}
