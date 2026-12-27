package scala

import (
	"cmp"
	"regexp"
	"strings"

	"github.com/NissesSenap/pejla/internal/format"
)

// comment is one that starts with scalafix:, as the rule lists it.
type comment struct {
	Line   int    `json:"line"`
	Column int    `json:"column"`
	Text   string `json:"text"`
}

// isComment is what Scalafix reads: ok, on or off, then names with commas between, and a reason after a semicolon.
var isComment = regexp.MustCompile(`(?s)^\s?scalafix:(ok|on|off)\s?([^;]*)(?:;(.*))?$`)

// accepted gives the reason for a problem that Scalafix didn't show, or nil if nothing in the file accepts it.
// Scalafix has decided that it's accepted, but doesn't say by what. So this looks for what explains it best.
func (r *result) accepted(f function, rule string) *format.Accepted {
	if is, general := matches(f.Suppressed, rule); is {
		return &format.Accepted{General: general} // @SuppressWarnings has no place for a reason
	}
	return acceptedBy(r.Comments, f, rule)
}

func acceptedBy(comments []comment, f function, rule string) *format.Accepted {
	var off, around *format.Accepted
	for _, c := range comments {
		word, a := c.read(rule)
		if word == "ok" {
			if c.Line == f.FirstLine || c.Line == f.LastLine {
				return a
			}
			around = a // it can be for something that the function is in
		} else if word != "" && c.isBefore(f) {
			off = a // nil for on
		}
	}
	return cmp.Or(off, around)
}

func (c comment) isBefore(f function) bool {
	return cmp.Or(cmp.Compare(c.Line, f.FirstLine), cmp.Compare(c.Column, f.Column)) < 0
}

// read gives the word after scalafix:, or nothing if the comment isn't about the rule. For ok and off it also gives
// what the comment says.
func (c comment) read(rule string) (string, *format.Accepted) {
	m := isComment.FindStringSubmatch(c.Text)
	if m == nil {
		return "", nil
	}
	is, general := true, true // without names it's for everything
	if names := strings.TrimSpace(m[2]); names != "" {
		is, general = matches(strings.Split(names, ","), rule)
	}
	if !is {
		return "", nil
	}
	if m[1] == "on" {
		return m[1], nil
	}
	return m[1], &format.Accepted{Reason: strings.TrimSpace(m[3]), General: general}
}

// matches says if any of the names is for the rule, and if they are general, so that none is for just this one.
func matches(names []string, rule string) (is, general bool) {
	named := false
	for _, name := range names {
		name = strings.TrimPrefix(strings.TrimSpace(name), "scalafix:")
		if name == "all" { // in @SuppressWarnings
			is = true
			continue
		}
		// To Scalafix a name is a regular expression that can match any part, so Pejla is for all of ours.
		matched, err := regexp.MatchString(name, "Pejla."+rule)
		if err == nil && matched {
			is = true
			named = named || strings.Contains(name, rule)
		}
	}
	return is, !named
}
