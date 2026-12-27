package scala

import (
	"bytes"
	"strings"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
)

// AcceptsCopies gives a function that says why lines, which are a copy of others, are accepted. It gives nil if they aren't.
// Scalafix doesn't know about copies, so only scalafix:off and scalafix:on count, which need no grammar.
func AcceptsCopies(file files.File) (func(first, last int) *format.Accepted, error) {
	if !bytes.Contains(file.Code, []byte("scalafix:")) {
		return func(int, int) *format.Accepted { return nil }, nil
	}
	found, err := copies.Scala.Comments(string(file.Code))
	if err != nil {
		return nil, err
	}
	var marks []mark
	for _, c := range found {
		text := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSuffix(c.Text, "*/"), "//"), "/*")
		if word, a := (comment{Text: text}).read(format.Copy); word == "off" || word == "on" {
			marks = append(marks, mark{c.Line, a})
		}
	}
	return func(first, last int) *format.Accepted { return copyAccepted(marks, first, last) }, nil
}

// mark is a scalafix:off for copies, or an on, which has no off.
type mark struct {
	line int
	off  *format.Accepted
}

// copyAccepted needs most of the lines to be between an off and an on. What is left must be too short to be a copy, as
// a copy often has a bit of what is around the function too, such as the last } of an object.
func copyAccepted(marks []mark, first, last int) *format.Accepted {
	var accepted *format.Accepted
	left := 0
	for line := first; line <= last; line++ {
		a := offAt(marks, line)
		if a == nil {
			left++
			continue
		}
		if accepted == nil {
			accepted = &format.Accepted{Reason: a.Reason}
		}
		accepted.General = accepted.General || a.General
	}
	if left >= copies.MinLines || 2*left >= last-first+1 {
		return nil
	}
	return accepted
}

// offAt gives what the last off above the line says, or nil if there is none, or an on after it.
func offAt(marks []mark, line int) *format.Accepted {
	var off *format.Accepted
	for _, m := range marks {
		if m.line < line {
			off = m.off
		}
	}
	return off
}
