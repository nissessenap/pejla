package copies

import (
	"slices"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/limits"
)

func TestScalaTokens(t *testing.T) {
	const q3 = `"""`
	for _, c := range []struct {
		code string
		want []string // nil is an error
	}{
		{`a // b "`, []string{"a"}},
		{"a /* b /* c */ \" */ d", []string{"a", "d"}},
		{"f(\"a \\\" // b\") c", []string{"f", "(", "\"a \\\" // b\"", ")", "c"}},
		{q3 + "a\n\" // \\" + q3 + " b", []string{q3 + "a\n\" // \\" + q3, "b"}},
		{q3 + `a""""` + " b", []string{q3 + `a""""`, "b"}},
		{q3 + q3 + ` "" b`, []string{q3 + q3, `""`, "b"}},
		{`s"a $b ${c("}") + s"${d}"} e" f`, []string{`s"a $b ${c("}") + s"${d}"} e"`, "f"}},
		{`s"$$ $" ${ /* } */ '}' }" f`, []string{`s"$$ $" ${ /* } */ '}' }"`, "f"}},
		{"s\"${\n{ a }\n}\" f", []string{"s\"${\n{ a }\n}\"", "f"}},
		{"json" + q3 + `{"a": ${b}}` + q3 + " c", []string{"json" + q3 + `{"a": ${b}}` + q3, "c"}},
		{`"${" a`, []string{`"${"`, "a"}},
		{`'a' '"' '\'' '\\' '\u0041' '世' b`, []string{`'a'`, `'"'`, `'\''`, `'\\'`, `'\u0041'`, `'世'`, "b"}},
		{`f('a, 'b) '{ c }`, []string{"f", "(", "'", "a", ",", "'", "b", ")", "'", "{", "c", "}"}},
		{"`a \" b` c", []string{"`a \" b`", "c"}},
		{`<a>5" don't</a>` + "\nb", []string{"<", "a", ">", "5", `"`, "don", "'", "t", "</", "a", ">", "b"}},
		{"'", []string{"'"}},
		{"'\n'\n", []string{"'", "'"}},
		{`'\`, []string{"'", `\`}},
		{"/* /* */ a", nil},
		{q3 + "a", nil},
		{"s" + q3 + "${ a", nil},
		{`s"${ a`, nil},
		{strings.Repeat(`s"${ `, 1000), nil},
		{strings.Repeat(`s"${ `, 1000) + "}\n", nil},
		{"a // b\rc", []string{"a", "c"}},
	} {
		got, err := texts(Scala, c.code)
		if (err != nil) != (c.want == nil) {
			t.Errorf("%q: error %v", c.code, err)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: got %q", c.code, got)
		}
		if _, err := Scala.Pieces(c.code); (err != nil) != (c.want == nil) {
			t.Errorf("%q: pieces: error %v", c.code, err)
		}
	}
}

func TestScalaPieces(t *testing.T) {
	got, err := Scala.Pieces("a // b\n  \"\"\"\n// no\n\"\"\" /* c\n */ d")
	want := []Piece{{1, 1, 0, "a", true, false}, {1, 3, 2, "// b", false, false}, {2, 3, 9, "\"\"\"\n// no\n\"\"\"", true, false}, {4, 5, 23, "/* c\n */", false, false}, {5, 5, 32, "d", true, false}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v", got, err)
	}
	if last := got[2].LastLine(); last != 4 {
		t.Errorf("the string ends on line %d, not 4", last)
	}
}

// The next function is not in the copy, also not its first words.
func TestScalaDeclarations(t *testing.T) {
	x := block("x", 10, 75)
	for _, next := range []string{"def", "private def", "@tailrec\n  private[this] final def", "override implicit lazy def", "case class", "@a(\"b\") object"} {
		copyEndsAt(t, Scala, 12, func(name string) string { return "def " + name + " = {\n" + x + "}\n\n  " + next + " z" + name + "\n" })
	}
}

// copyEndsAt looks for one copy in the code with two names.
func copyEndsAt(t *testing.T, language Language, line int, code func(name string) string) {
	t.Helper()
	problems, broken := Find(language, []files.File{{Name: "a", Code: []byte(code("a"))}, {Name: "b", Code: []byte(code("b"))}}, nil, limits.Copies)
	if len(broken) > 0 {
		t.Fatal(broken)
	}
	if len(problems) != 1 || problems[0].Places[0].LastLine != line {
		t.Errorf("%s: got %v", code("a"), problems)
	}
}

// The copy is listed from the local function, but a change above that touches it too.
func TestScalaLocalFunction(t *testing.T) {
	var all []files.File
	for _, name := range []string{"a", "b"} {
		all = append(all, files.File{Name: name, Code: []byte("def " + name + " = {\n" + block("y", 5, 40) + "  def local = {\n" + block("x", 10, 75) + "  }\n}\n")})
	}
	problems, broken := Find(Scala, all, nil, limits.Copies)
	if len(broken) > 0 {
		t.Fatal(broken)
	}
	if at := problems[0].Places[0]; at.FirstLine != 7 || at.NearFirst != 1 {
		t.Errorf("from line %d, near %d", at.FirstLine, at.NearFirst)
	}
}
