package scala

import (
	"fmt"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/files"
)

// The copy is on lines 4-6.
func TestAcceptsCopies(t *testing.T) {
	const f = "def f = {\n  1\n}"
	for name, c := range map[string]struct{ code, want string }{
		"off":                {"object A {\n// scalafix:off Pejla.copy; twin\n\n" + f, "&{twin false}"},
		"with another":       {"object A {\n/* scalafix:off Pejla.nesting, Pejla.copy; twin */\n\n" + f, "&{twin false}"},
		"all of ours":        {"object A {\n// scalafix:off Pejla; twin\n\n" + f, "&{twin true}"},
		"everything":         {"object A {\n// scalafix:off\n\n" + f, "&{ true}"},
		"on after it":        {"object A {\n// scalafix:off Pejla.copy; twin\n\n" + f + " // scalafix:on\n// scalafix:on", "&{twin false}"},
		"on for another":     {"// scalafix:off Pejla.copy; twin\n// scalafix:on Pejla.nesting\n\n" + f, "&{twin false}"},
		"no comment":         {"\n\n\n" + f, "<nil>"},
		"for another":        {"\n// scalafix:off Pejla.nesting; deep\n\n" + f, "<nil>"},
		"on before it":       {"// scalafix:off Pejla.copy; twin\n// scalafix:on Pejla.copy\n\n" + f, "<nil>"},
		"on near the end":    {"\n// scalafix:off Pejla.copy; twin\n\ndef f = 1\n// scalafix:on\n}", "&{twin false}"},
		"off at the start":   {"\n\n\n{// scalafix:off Pejla.copy; twin\ndef f =\n1", "&{twin false}"},
		"on in the middle":   {"\n// scalafix:off Pejla.copy; twin\n\ndef f = { // scalafix:on\n1\n}", "<nil>"},
		"off in the middle":  {"\n\n\ndef f = {\n// scalafix:off Pejla.copy; twin\n}", "<nil>"},
		"in a string":        {"\nval a = \"// scalafix:off\"\n\n" + f, "<nil>"},
		"ok is for Scalafix": {"\n\n\ndef f = { // scalafix:ok Pejla.copy; twin\n1\n}", "<nil>"},
	} {
		accepted, err := AcceptsCopies(files.File{Name: "a.scala", Code: []byte(c.code)})
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(accepted(4, 6)); got != c.want {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
	if _, err := AcceptsCopies(files.File{Code: []byte("/* scalafix:off")}); err == nil {
		t.Error("a comment that never ends is not an error")
	}
}

// A general comment in one copy says nothing about another in the same file.
func TestAcceptsTwoCopies(t *testing.T) {
	accepted, err := AcceptsCopies(files.File{Code: []byte("// scalafix:off Pejla.copy; twin\n1\n2\n3\n4\n// scalafix:off\n5\n")})
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(accepted(2, 7), accepted(2, 4)); got != "&{twin true} &{twin false}" {
		t.Errorf("got %s", got)
	}
}

// What is left after the on must be too short to be a copy.
func TestAcceptsLongCopies(t *testing.T) {
	accepted, err := AcceptsCopies(files.File{Code: []byte("// scalafix:off Pejla.copy; twin\n" + strings.Repeat("\n", 50) + "// scalafix:on\n")})
	if err != nil {
		t.Fatal(err)
	}
	for last, want := range map[int]string{61: "&{twin false}", 62: "<nil>"} {
		if got := fmt.Sprint(accepted(2, last)); got != want {
			t.Errorf("until %d: got %s, want %s", last, got, want)
		}
	}
}
