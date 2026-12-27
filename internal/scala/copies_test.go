package scala

import (
	"fmt"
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
		"on in it":           {"\n// scalafix:off Pejla.copy; twin\n\ndef f = {\n// scalafix:on\n}", "<nil>"},
		"off in it":          {"\n\n\ndef f = {\n// scalafix:off Pejla.copy; twin\n}", "<nil>"},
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
