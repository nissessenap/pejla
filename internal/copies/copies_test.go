package copies

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/limits"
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
	return findWith(t, func([]files.File) map[string][]format.Function { return nil }, codes...)
}

// findWith is for code with functions.
func findWith(t *testing.T, functions func([]files.File) map[string][]format.Function, codes ...string) []string {
	t.Helper()
	var all []files.File
	for i, code := range codes {
		all = append(all, files.File{Name: string(rune('a' + i)), Code: []byte(code)})
	}
	problems, broken := Find(Go, all, functions(all), limits.Copies)
	if len(broken) > 0 {
		t.Fatal(broken)
	}
	var got []string
	for _, p := range problems {
		s := fmt.Sprint(p.Value, ":")
		for _, at := range p.Places {
			s += fmt.Sprintf(" %s%s%d-%d", at.File, at.FunctionName(), at.FirstLine, at.LastLine)
		}
		got = append(got, s)
	}
	return got
}

func TestFind(t *testing.T) {
	x, y := block("x", 10, 75), block("y", 10, 75)
	long := block("p", 20, 100) + x + block("q", 20, 100)
	few := block("y", 9, 74)
	b8, row := block("b", 8, 114), "{0, 0, 0, 0},\n"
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
		{"after each other, and then the start again", []string{x + x + "x0\n"}, []string{"10: a1-10 a11-20"}},
		{"four after each other, and then the start again", []string{x + x + x + x + "x0\n"}, []string{"11: a1-11 a11-20 a21-31 a31-41"}},
		{"three and two after each other", []string{b8 + b8 + b8 + "u1", b8 + b8 + "u2"}, []string{"16: a1-16 a9-24 b1-16"}},
		{"after different numbers of equal lines", []string{strings.Repeat(row, 200) + long, strings.Repeat(row, 205) + long},
			[]string{"200: a1-200 b1-200", "58: a193-250 b198-255"}},
		{"not from one file into the next", []string{half, x[len(half):], x}, nil},
		{"one different word", []string{x, strings.Replace(x, "x30", "z", 1)}, nil},
		{"two groups", []string{x + "a\n" + y, y + "b\n" + x}, []string{"10: a1-10 b12-21", "10: a12-21 b1-10"}},

		{"comments and spaces", []string{x, "\t" + strings.ReplaceAll(x, " ", " /* why */  ") + "// end"}, []string{"10: a1-10 b1-10"}},
		{"other line breaks", []string{x, strings.ReplaceAll(x, "\n", "\n\n")}, []string{"19: a1-10 b1-19"}},
		{"long enough in one place", []string{block("x", 9, 75), strings.Replace(x, "\n", "\n// why\n", 1)}, []string{"11: a1-9 b1-11"}},

		{"a part of it in a third place", []string{long, x, long}, []string{"50: a1-50 b1-10 c1-50"}},
		{"a part twice in the same copy", []string{long + x, long + x}, []string{"60: a1-60 b1-60"}},
		{"equal parts, and then a longer copy that starts at the second", []string{x + x + x + y, "a\n" + x + x + y},
			[]string{"30: a1-20 a11-40 b2-31"}},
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

// More files than are read at once, with a copy in the first and the last, and one that can't be read between them.
func TestManyFiles(t *testing.T) {
	var all []files.File
	for i := range readAtOnce + 2 {
		all = append(all, files.File{Name: fmt.Sprint(i), Code: []byte(fmt.Sprintf("x%d", i))})
	}
	same := []byte(block("a", 10, 75))
	all[0].Code, all[7].Code, all[readAtOnce+1].Code = same, []byte("`"), same
	problems, broken := Find(Go, all, nil, limits.Copies)
	if len(broken) != 1 || broken["7"] == nil {
		t.Errorf("broken: %v", broken)
	}
	if len(problems) != 1 || problems[0].Places[0].File != "0" || problems[0].Places[1].File != fmt.Sprint(readAtOnce+1) {
		t.Errorf("got %+v", problems)
	}
}

// The copy ends with the function, though the next one also starts with func.
func TestDeclarations(t *testing.T) {
	x, long, short := block("x", 10, 75), block("p", 20, 100), block("s", 5, 30)
	for name, c := range map[string]struct {
		a, b string
		want []string
	}{
		"func after it":           {"func a() {\n" + x + "}\n\nfunc c() {}\n", "func b() {\n" + x + "}\n\nfunc d() {}\n", []string{"12: a1-12 b1-12"}},
		"only big enough with it": {"func a\n" + block("x", 9, 74) + "\nfunc c() {}\n", "func b\n" + block("x", 9, 74) + "\nfunc d() {}\n", nil},
		"the end of one before":   {"func a() {\n1\n" + short + "}\nfunc c() {\n" + long + "}\n", "func b() {\n2\n" + short + "}\nfunc c() {\n" + long + "}\n", []string{"22: a9-30 b9-30"}},
		"much of all three": {"func a() {\n1\n" + block("s", 5, 60) + "}\nfunc c() {\n" + short + "}\nfunc d() {\n" + block("t", 5, 60) + "1",
			"func b() {\n2\n" + block("s", 5, 60) + "}\nfunc c() {\n" + short + "}\nfunc d() {\n" + block("t", 5, 60) + "2", []string{"19: a3-21 b3-21"}},
		"goes on in the first":  {"func a() {\n" + x + "}\nvar v = 1.x()\n", "func b() {\n" + x + "}\nvar v = 1\n", []string{"12: a1-12 b1-12"}},
		"goes on in the second": {"func a() {\n" + x + "}\nvar v = 1\n", "func b() {\n" + x + "}\nvar v = 1.x()\n", []string{"12: a1-12 b1-12"}},
		"two whole ones":        {"func c() {\n" + short + "}\nfunc d() {\n" + long + "}\n", "\nfunc c() {\n" + short + "}\nfunc d() {\n" + long + "}\n", []string{"29: a1-29 b2-30"}},
		"most of the next one":  {"func a() {\n" + x + "}\nfunc c() {\n" + long + "1", "func b() {\n" + x + "}\nfunc c() {\n" + long + "2", []string{"33: a1-33 b1-33"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := find(t, c.a, c.b); !slices.Equal(got, c.want) {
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

// Equal code with uneven lines can be in places with few lines and in others with enough. A problem has one with enough.
func TestUnevenLines(t *testing.T) {
	var table strings.Builder
	for _, values := range []int{8, 2, 6, 3, 1, 6, 8, 6, 6, 4, 1, 5, 6, 8, 8, 7, 1, 1} {
		table.WriteString(strings.Repeat("0x00, ", values) + "\n")
	}
	if got := find(t, table.String()); got != nil {
		t.Errorf("got %q, which has too few lines", got)
	}
}

// TestRandom compares with a slow and simple search, in files that are put together from a few blocks.
func TestRandom(t *testing.T) {
	for seed := range uint64(200) {
		c := randomCorpus(t, rand.New(rand.NewPCG(seed, 0)))
		found := make([]bool, len(c.tokens))
		for _, r := range c.repeats() {
			for _, start := range r.starts {
				copy(found[start:], slices.Repeat([]bool{true}, r.length))
			}
		}
		for _, r := range c.simpleRepeats() {
			if slices.Contains(found[r.starts[0]:][:r.length], false) || slices.Contains(found[r.starts[1]:][:r.length], false) {
				t.Fatalf("seed %d: %d tokens at %v are equal, but not found", seed, r.length, r.starts)
			}
		}
	}
}

func randomCorpus(t *testing.T, random *rand.Rand) *corpus {
	c := &corpus{ids: map[string]int{}}
	for range 3 {
		var code strings.Builder
		for range random.IntN(8) {
			i := random.IntN(5)
			code.WriteString(block(string(rune('p'+i)), 3+2*i, 20+20*i))
		}
		file := files.File{Code: []byte(code.String())}
		pieces, err := Go.PiecesOf(file)
		if err != nil {
			t.Fatal(err)
		}
		c.add(Go, file, pieces)
	}
	return c
}

// simpleRepeats compares every place with every other one.
func (c *corpus) simpleRepeats() []repeat {
	var found []repeat
	for i := range c.tokens {
		for j := i + 1; j < len(c.tokens); j++ {
			if i > 0 && c.tokens[i-1].id == c.tokens[j-1].id {
				continue // it starts further up
			}
			if r := (repeat{starts: []int{i, j}, length: c.equal(i, j)}); c.bigEnough(r) {
				found = append(found, r)
			}
		}
	}
	return found
}

// equal counts the equal tokens from i and j, until the first place reaches the second.
func (c *corpus) equal(i, j int) int {
	n := 0
	for i+n < j && c.tokens[i+n].id == c.tokens[j+n].id {
		n++
	}
	return n
}

func TestColumn(t *testing.T) {
	x := block("x", 10, 75)
	problems, broken := Find(Go, []files.File{{Name: "a", Code: []byte("func a() { " + x)}, {Name: "b", Code: []byte("func b() {\n\t" + x)}}, nil, limits.Copies)
	if len(broken) > 0 {
		t.Fatal(broken)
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
		{`1.5+x.y1.z`, []string{"1.5", "+", "x", ".", "y1", ".", "z"}},
		{`a[1:]...`, []string{"a", "[", "1", ":", "]", "..."}},
		{"åäö\u00a0世界", []string{"åäö", "世界"}},
		{`"a`, nil},
		{"\"a\n\"", nil},
		{`"a\`, nil},
		{"`a", nil},
		{`/* a`, nil},
		{`/*/`, nil},
	} {
		got, err := texts(Go, c.code)
		if (err != nil) != (c.want == nil) {
			t.Errorf("%q: error %v", c.code, err)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: got %q", c.code, got)
		}
	}
}

// texts gives the text of each token.
func texts(language Language, code string) ([]string, error) {
	c := &corpus{ids: map[string]int{}}
	file := files.File{Name: "a", Code: []byte(code)}
	pieces, err := language.PiecesOf(file)
	if err != nil {
		return nil, err
	}
	c.add(language, file, pieces)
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

// The broken file is between two others, and has the same code. Nothing of it may be left, and the names must still be right.
func TestBroken(t *testing.T) {
	x := block("x", 10, 75)
	problems, broken := Find(Go, []files.File{
		{Name: "a.go", Code: []byte("func a() {\n" + x)}, {Name: "b.go", Code: []byte("func b() {\n" + x + "/*\n")}, {Name: "c.go", Code: []byte("func c() {\n" + x)},
	}, nil, limits.Copies)
	if got, want := fmt.Sprint(broken), "map[b.go:b.go:12: a string or comment that never ends]"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	var names []string
	for _, p := range problems {
		for _, at := range p.Places {
			names = append(names, at.File)
		}
	}
	if !slices.Equal(names, []string{"a.go", "c.go"}) {
		t.Errorf("copies in %v", names)
	}
}
