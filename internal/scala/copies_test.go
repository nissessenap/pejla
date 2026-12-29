package scala

import (
	"cmp"
	"fmt"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
)

func acceptsCopies(t *testing.T, code string) func(rule string, first, last int) *format.Accepted {
	t.Helper()
	accepted, err := Language.AcceptsCopies(files.File{Name: "a.scala", Code: []byte(code)}, 10)
	if err != nil {
		t.Fatal(err)
	}
	return accepted
}

// The copy is on lines 4-6.
func TestAcceptsCopies(t *testing.T) {
	const f = "def f = {\n  1\n}"
	const twin = "&{twin false}"
	for name, c := range map[string]struct{ code, want string }{
		"line comment":      {"object A {\n\n// pejla:accept copy; twin\n" + f, twin},
		"block comment":     {"object A {\n\n/* pejla:accept copy; twin */\n" + f, twin},
		"without a space":   {"\n\n//pejla:accept copy;twin\n" + f, twin},
		"without a reason":  {"\n\n// pejla:accept copy\n" + f, "&{ false}"},
		"on an object":      {"// pejla:accept copy; twin\nobject A {\n\n  def f = {\n    1\n  }\n}", twin},
		"no comment":        {"\n\n\n" + f, "<nil>"},
		"last in another":   {"def g =\n  1\n  // pejla:accept copy; twin\n" + f, "<nil>"},
		"without semicolon": {"\n\n// pejla:accept copy twin\n" + f, "<nil>"},
		"for another":       {"\n\n// pejla:accept nesting; deep\n" + f, "<nil>"},
		"without a name":    {"\n\n// pejla:accept; twin\n" + f, "<nil>"},
		"after code":        {"\n\nval a = 1 // pejla:accept copy; twin\n" + f, "<nil>"},
		"inside it":         {"\n\n\ndef f = {\n// pejla:accept copy; twin\n}", "<nil>"},
		"below it":          {"\n\n\n" + f + "\n// pejla:accept copy; twin\n", "<nil>"},
		"for one before it": {"// pejla:accept copy; twin\ndef g = 1\n\n" + f, "<nil>"},
		"in a string":       {"val a = \"\"\"\n// pejla:accept copy; twin\n\"\"\"\n" + f, "<nil>"},
		"for Scalafix":      {"\n\n// scalafix:off Pejla.copy; twin\n" + f, "<nil>"},
	} {
		if got := fmt.Sprint(acceptsCopies(t, c.code)(format.Copy, 4, 6)); got != c.want {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
	if _, err := Language.AcceptsCopies(files.File{Code: []byte("/* pejla:accept copy")}, 10); err == nil {
		t.Error("a comment that never ends is not an error")
	}
}

// Each has the comment first, and NEXT before what is after the definition. If that is nothing, it's another definition.
func TestAcceptsTheDefinitionBelow(t *testing.T) {
	for name, code := range map[string]string{
		"braces":                "def f = {\n  1\n}\nNEXT",
		"brace on its own line": "def f =\n{\n  1\n}\nNEXT",
		"no braces":             "def f =\n  val a = 1\n\n  a\nNEXT",
		"one line":              "def f = 1\nNEXT",
		"arguments on lines":    "def f(\n  a: Int\n): Int = {\n  a\n}\nNEXT",
		"indented":              "    def f = {\n      1\n    }\n\n    NEXT",
		"else further out":      "    f(\n      1\n    )\n  NEXTelse {",
		"catch further out":     "    f()\nNEXTcatch {",
		"bracket in XML":        "  def f = <p>sad :( text</p>\n\n  NEXT",
		"equals on its own":     "def f(a: Int)\n= {\n  1\n}\nNEXT",
		"yield":                 "def f = for (a <- b)\nyield {\n  1\n}\nNEXT",
		"end of the object":     "  def f = {\n    1\n  }\nNEXT }",
		"end on the same line":  "  def f =\n    1\nNEXT }",
		"annotations":           "@tailrec\n@a.b(\n  Array(\"c\")\n)\ndef f = {\n  1\n}\nNEXT",
		"annotation before it":  "@tailrec def f = {\n  1\n}\nNEXT",
		"other comments":        "// scalafix:off\n\n/** Text.\n  */\ndef f = {\n  1\n}\nNEXT",
		"text at the start":     "def f = {\n  \"\"\"\n} def\n\"\"\"\n}\nNEXT",
		"string over lines":     "def f = \"\"\"\na\n\"\"\"\nNEXT",
		"several with else":     "def f = if (a) {\n  1\n} else {\n  2\n}\nNEXT",
		"else on its own line":  "def f = if (a) 1\nelse {\n  2\n}\nNEXT",
		"catch and finally":     "def f = try\n  1\ncatch {\n  case _ => 2\n}\nfinally g()\nNEXT",
		"a block after it":      "def f = g(\n  1\n)\n\n{ NEXT }",
		"windows":               "def f = {\r\n  1\r\n}\r\nNEXT",
	} {
		code = "// pejla:accept copy; twin\n" + code
		before, after, _ := strings.Cut(code, "NEXT")
		code = before + cmp.Or(after, "def next = 1")
		next := 1 + strings.Count(before, "\n")
		accepted := acceptsCopies(t, code)
		for line := 1; line <= next; line++ {
			blank := strings.TrimSpace(strings.Split(code, "\n")[line-1]) == ""
			if is := accepted(format.Copy, line, line) != nil; !blank && is != (line < next) {
				t.Errorf("%s: line %d: accepted is %v", name, line, is)
			}
		}
	}
}

// The first one says why.
func TestAcceptsSeveralDefinitions(t *testing.T) {
	accepted := acceptsCopies(t, "// pejla:accept copy; one\ndef f =\n  1\n// pejla:accept copy; two\ndef g =\n  2\n")
	if got := fmt.Sprint(accepted(format.Copy, 2, 6), accepted(format.Copy, 5, 6)); got != "&{one false} &{two false}" {
		t.Errorf("got %s", got)
	}
}

// What is left after the definition must be too short to be a copy.
func TestAcceptsLongCopies(t *testing.T) {
	accepted := acceptsCopies(t, "// pejla:accept copy; twin\ndef f = {"+strings.Repeat("\n", 50)+"}\n") // until line 52
	for last, want := range map[int]string{61: "&{twin false}", 62: "<nil>"} {
		if got := fmt.Sprint(accepted(format.Copy, 2, last)); got != want {
			t.Errorf("until %d: got %s, want %s", last, got, want)
		}
	}
}
