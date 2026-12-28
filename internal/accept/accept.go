// Package accept reads pejla's own comment, for the problems that pejla finds itself. Those from a linter are accepted in the linter's way.
package accept

import (
	"regexp"
	"strings"
)

// Word is what the comment starts with.
const Word = "pejla:accept"

// isComment is for one like // pejla:accept copy, conditional; reason, which starts with # in Python. Without the semicolon it does nothing, so that no word
// of the reason is read as a name.
var isComment = regexp.MustCompile(`(?s)^(?://|/\*|#)\s*` + Word + `\s+([\w-]+(?:\s*,\s*[\w-]+)*)\s*(?:;(.*?))?(?:\*/)?$`)

// Comment is what one says.
type Comment struct {
	Rules  []string
	Reason string
}

// Parse gets the comment with the signs that start and end it. It gives false for all others.
func Parse(text string) (Comment, bool) {
	m := isComment.FindStringSubmatch(text)
	if m == nil {
		return Comment{}, false
	}
	rules := strings.Split(m[1], ",")
	for i := range rules {
		rules[i] = strings.TrimSpace(rules[i])
	}
	return Comment{Rules: rules, Reason: strings.TrimSpace(m[2])}, true
}
