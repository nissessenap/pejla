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
	var comments []comment
	for _, c := range found {
		text := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSuffix(c.Text, "*/"), "//"), "/*")
		comments = append(comments, comment{Line: c.Line, Text: text})
	}
	return func(first, last int) *format.Accepted { return copyAccepted(comments, first, last) }, nil
}

// copyAccepted needs an off above the first line, and no on before the last one.
func copyAccepted(comments []comment, first, last int) *format.Accepted {
	var off *format.Accepted
	for _, c := range comments {
		word, a := c.read(format.Copy)
		switch {
		case word == "off" && c.Line < first:
			off = a
		case word == "on" && c.Line < last:
			off = nil
		}
	}
	return off
}
