package copies

import (
	"slices"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/files"
)

func TestPythonTokens(t *testing.T) {
	const q3 = `"""`
	for _, c := range []struct {
		code string
		want []string // nil is an error
	}{
		{`a # b "`, []string{"a"}},
		{`"a # b" 'c"' d`, []string{`"a # b"`, `'c"'`, "d"}},
		{`"a\"b" 'a\\' c`, []string{`"a\"b"`, `'a\\'`, "c"}},
		{`r"\"a" rb'\' ' c`, []string{`r"\"a"`, `rb'\' '`, "c"}},
		{"'a\\\nb' c", []string{"'a\\\nb'", "c"}},
		{"'a\\\r\nb' c", []string{"'a\\\r\nb'", "c"}},
		{q3 + "a\n\"\"b\\\"" + q3 + " c", []string{q3 + "a\n\"\"b\\\"" + q3, "c"}},
		{q3 + q3 + ` "" b`, []string{q3 + q3, `""`, "b"}},
		{`f"{a["b"]}" c`, []string{`f"{a["b"]}"`, "c"}},
		{`f"{a:'>10}" "b"`, []string{`f"{a:'>10}"`, `"b"`}},
		{`f"{a:{b}.{c["d"]}}" e`, []string{`f"{a:{b}.{c["d"]}}"`, "e"}},
		{`f"{{" "}" a`, []string{`f"{{"`, `"}"`, "a"}},
		{`f"{ {1: "}"}[1] }" a`, []string{`f"{ {1: "}"}[1] }"`, "a"}},
		{`f"{(lambda: "a")()!r:>5}" b`, []string{`f"{(lambda: "a")()!r:>5}"`, "b"}},
		{`f"{a:\"}" 'b'`, []string{`f"{a:\"}"`, "'b'"}},
		{`f"{a["b:c"]}" d`, []string{`f"{a["b:c"]}"`, "d"}},
		{`f"\N{DASH}{a}\{b}" c`, []string{`f"\N{DASH}{a}\{b}"`, "c"}},
		{`rf"\N{"a"}" b`, []string{`rf"\N{"a"}"`, "b"}},
		{`"{" a`, []string{`"{"`, "a"}},
		{`t"{"a"}" b`, []string{`t"{"a"}"`, "b"}},
		{"f'''{\na # }\n}''' b", []string{"f'''{\na # }\n}'''", "b"}},
		{"xf'a'", []string{"xf", "'a'"}},
		{"a \\\n  b", []string{"a", "b"}},
		{"a \\\r\n  b", []string{"a", "b"}},
		{"\uFEFFa", []string{"a"}},
		{"a # b\rc", []string{"a", "c"}},
		{"'a", nil},
		{"'a\nb'", nil},
		{q3 + "a", nil},
		{`f"{a"`, nil},
		{`f"{a:"`, nil},
		{`f"{a:b"}"`, nil},
		{"'\\", nil},
		{strings.Repeat(`f"{`, 1000), nil},
	} {
		got, err := texts(Python, c.code)
		if (err != nil) != (c.want == nil) {
			t.Errorf("%q: error %v", c.code, err)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: got %q", c.code, got)
		}
	}
}

// The next function is not in the copy, also not its first words.
func TestPythonDeclarations(t *testing.T) {
	x := block("x", 10, 75)
	for _, next := range []string{"def", "async def", "class", "@a.b\ndef", "@a(\"b\")\n@c\nasync  def"} {
		var all []files.File
		for _, name := range []string{"a", "b"} {
			all = append(all, files.File{Name: name, Code: []byte("def " + name + "():\n" + x + "\n\n" + next + " z" + name + "\n")})
		}
		problems, broken := Find(Python, all)
		if len(broken) > 0 {
			t.Fatal(broken)
		}
		if len(problems) != 1 || problems[0].Places[0].LastLine != 11 {
			t.Errorf("%s: got %v", next, problems)
		}
	}
}
