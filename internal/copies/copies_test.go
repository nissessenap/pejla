package copies

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// block gives lines of code with tokens on them, so that no two parts of it are equal. Blocks with different names
// have nothing in common.
func block(name string, lines, tokens int) string {
	var b strings.Builder
	for i := range tokens {
		fmt.Fprintf(&b, "%s%d", name, i)
		if (i+1)*lines/tokens > i*lines/tokens {
			b.WriteString("\n")
		} else {
			b.WriteString(" ")
		}
	}
	return b.String()
}

// find gives each problem as its value and places. The files are called a, b and so on.
func find(t *testing.T, codes ...string) []string {
	t.Helper()
	var files []File
	for i, code := range codes {
		files = append(files, File{string(rune('a' + i)), []byte(code)})
	}
	problems, err := Find(Go, files)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range problems {
		s := fmt.Sprint(p.Value, ":")
		for _, at := range p.Places {
			s += fmt.Sprintf(" %s%d-%d", at.File, at.FirstLine, at.LastLine)
		}
		got = append(got, s)
	}
	return got
}

func TestFind(t *testing.T) {
	x, y := block("x", 10, 75), block("y", 10, 75)
	long := block("p", 20, 100) + x + block("q", 20, 100)
	few := block("y", 9, 74)
	tail := strings.Join(strings.SplitAfter(block("q", 20, 100), "\n")[8:], "")
	half := strings.Join(strings.SplitAfter(x, "\n")[:5], "")

	for _, c := range []struct {
		name  string
		codes []string
		want  []string
	}{
		{"at both limits", []string{x, x}, []string{"10: a1-10 b1-10"}},
		{"one line too few", []string{block("x", 9, 75), block("x", 9, 75)}, nil},
		{"one token too few", []string{block("x", 10, 74), block("x", 10, 74)}, nil},
		{"only one", []string{x, y}, nil},
		{"nothing", []string{"", "\n", "// only a comment"}, nil},
		{"in one file", []string{"a\n" + x + "b\n" + x}, []string{"10: a2-11 a13-22"}},
		{"directly after each other", []string{x + x}, []string{"10: a1-10 a11-20"}},
		{"three after each other", []string{x + x + x}, []string{"10: a1-10 a11-20 a21-30"}},
		{"not from one file into the next", []string{half, x[len(half):], x}, nil},
		{"one different word", []string{x, strings.Replace(x, "x30", "z", 1)}, nil},
		{"two groups", []string{x + "a\n" + y, y + "b\n" + x}, []string{"10: a1-10 b12-21", "10: a12-21 b1-10"}},

		{"comments and spaces", []string{x, "\t" + strings.ReplaceAll(x, " ", " /* why */  ") + "// end"}, []string{"10: a1-10 b1-10"}},
		{"other line breaks", []string{x, strings.ReplaceAll(x, "\n", "\n\n")}, []string{"19: a1-10 b1-19"}},
		{"long enough in one place", []string{block("x", 9, 75), strings.Replace(x, "\n", "\n// why\n", 1)}, []string{"11: a1-9 b1-11"}},

		{"a part of it in a third place", []string{long, x, long}, []string{"50: a1-50 b1-10 c1-50"}},
		{"a part twice in the same copy", []string{long + x, long + x}, []string{"60: a1-60 b1-60"}},
		{"equal parts, and then a longer copy that starts at the second", []string{x + x + x + y, "a\n" + x + x + y},
			[]string{"30: a1-10 a11-40 b2-31"}},
		{"a longer copy has all but a little", []string{long, long + few, block("q", 20, 100) + few}, []string{"50: a1-50 b1-50 c1-29"}},
		{"what is left is a copy too", []string{long, long + y, block("q", 20, 100) + y}, []string{"50: a1-50 b1-50", "30: b31-60 c1-30"}},
		{"a longer copy has less than half", []string{long, long + few, tail + few}, []string{"50: a1-50 b1-50", "21: b39-59 c1-21"}},
		{"different code after the same start", []string{x + "a", x + "b", x + "c"}, []string{"10: a1-10 b1-10 c1-10"}},
		// The shared part goes with the first of two equally good ones, and doesn't tie them together.
		{"a part of two long copies",
			[]string{long, long, y + x + y, y + x + y, x},
			[]string{"50: a1-50 b1-50 e1-10", "30: c1-30 d1-30"}},
		{"a part of two long copies, more often in the shorter",
			[]string{long, long, y + x + "a", y + x + "b", y + x + "c", x},
			[]string{"50: a1-50 b1-50", "20: c1-20 d1-20 e1-20 f1-10"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := find(t, c.codes...); !slices.Equal(got, c.want) {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

// A table with equal lines is a copy of itself from every line. That must not take forever, or give a problem for each.
func TestEqualLines(t *testing.T) {
	row := "{0, 0, 0, 0},\n"
	got := find(t, strings.Repeat(row, 100_000))
	// Two halves would be best. With the shortcuts it's a bit less, and a third place for what is between them.
	if want := []string{"49824: a1-49824 a43009-56992 a50177-100000"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := find(t, strings.Repeat(row, 15)); got != nil {
		t.Errorf("too few for two copies, got %q", got)
	}
}

func TestColumn(t *testing.T) {
	x := block("x", 10, 75)
	problems, err := Find(Go, []File{{"a", []byte("func a() { " + x)}, {"b", []byte("func b() {\n\t" + x)}})
	if err != nil {
		t.Fatal(err)
	}
	// ( ) { are also the same, so the copy starts there.
	places := problems[0].Places
	if got := []int{places[0].FirstLine, places[0].Column, places[1].FirstLine, places[1].Column}; !slices.Equal(got, []int{1, 7, 1, 7}) {
		t.Errorf("lines and columns: %v", got)
	}
}

func TestGoTokens(t *testing.T) {
	for _, c := range []struct {
		code string
		want []string // nil is an error
	}{
		{`x := a.b[1] // c`, []string{"x", ":=", "a", ".", "b", "[", "1", "]"}},
		{`f("a // b", '"', '\'')`, []string{"f", "(", `"a // b"`, ",", `'"'`, ",", `'\''`, ")"}},
		{`"a \" b" c`, []string{`"a \" b"`, "c"}},
		{`"\\" c`, []string{`"\\"`, "c"}},
		{"`a\n\\` b", []string{"`a\n\\`", "b"}},
		{`a/b /* c " */ d`, []string{"a", "/", "b", "d"}},
		{`a+/* c */b`, []string{"a", "+", "b"}},
		{`f(1, &b)...`, []string{"f", "(", "1", ",", "&", "b", ")", "..."}},
		{"åäö\u00a0世界", []string{"åäö", "世界"}},
		{`"a`, nil},
		{"\"a\n\"", nil},
		{`"a\`, nil},
		{"`a", nil},
		{`/* a`, nil},
		{`/*/`, nil},
	} {
		got, err := texts(c.code)
		if (err != nil) != (c.want == nil) {
			t.Errorf("%q: error %v", c.code, err)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: got %q", c.code, got)
		}
	}
}

// texts gives the text of each token.
func texts(code string) ([]string, error) {
	c := &corpus{ids: map[string]int{}}
	if err := c.add(Go, File{"a.go", []byte(code)}); err != nil {
		return nil, err
	}
	byID := map[int]string{}
	for text, id := range c.ids {
		byID[id] = text
	}
	var texts []string
	for _, token := range c.tokens[:len(c.tokens)-1] {
		texts = append(texts, byID[token.id])
	}
	return texts, nil
}

func TestError(t *testing.T) {
	_, err := Find(Go, []File{{"a.go", []byte("a\nb /*\n")}})
	if err == nil || !strings.HasPrefix(err.Error(), "a.go:2: ") {
		t.Errorf("got %v", err)
	}
}
