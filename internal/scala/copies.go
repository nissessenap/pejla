package scala

import "github.com/NissesSenap/pejla/internal/copies"

// continues is described in measure.Language.
func continues(t copies.Piece, lineBefore int) bool {
	switch t.Text {
	case ")", "]", "}", "=", "else", "catch", "finally", "yield":
		return true
	case "{":
		return t.Line == lineBefore+1 // after a blank line it's a block of its own, as in Scala
	}
	return false
}
