package copies

import (
	"slices"
	"strings"
)

// Language has the rules that differ between languages. Each gets the code from some point on, and gives how
// many bytes long the comment or string that starts there is. It is 0 if none does, and unclosed if it never ends.
type Language struct {
	Comment, String func(code string) int
	// Declares says if a word starts a new declaration, such as a function. It is the only grammar here, and can be left
	// out. Without it, a copied function can have the first word of the next one in it.
	Declares func(word string, column int) bool
}

const unclosed = -1

// Go is the language that revive measures.
var Go = Language{Comment: goComment, String: goString, Declares: goDeclares}

// goDeclares is for declarations at the top level, which gofmt puts in the first column.
func goDeclares(word string, column int) bool {
	return column == 1 && slices.Contains([]string{"func", "type", "var", "const", "import"}, word)
}

func goComment(code string) int {
	switch {
	case strings.HasPrefix(code, "//"):
		if end := strings.IndexByte(code, '\n'); end >= 0 {
			return end
		}
		return len(code)
	case strings.HasPrefix(code, "/*"):
		return through(code, len("/*"), "*/")
	}
	return 0
}

func goString(code string) int {
	switch code[0] {
	case '`':
		return through(code, 1, "`")
	case '"', '\'':
		return quoted(code)
	}
	return 0
}

// through gives the length of code up to and including the first end, looking from the byte at from.
func through(code string, from int, end string) int {
	i := strings.Index(code[from:], end)
	if i < 0 {
		return unclosed
	}
	return from + i + len(end)
}

// quoted is for a string on one line, where a \ takes away the meaning of what comes after it. The first byte
// is the quote.
func quoted(code string) int {
	for i := 1; i < len(code) && code[i] != '\n'; i++ {
		switch code[i] {
		case '\\':
			i++
		case code[0]:
			return i + 1
		}
	}
	return unclosed
}
