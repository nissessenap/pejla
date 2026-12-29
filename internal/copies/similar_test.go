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

// words gives lines with ten words each, from w0 or from another number. The words in odd have an x instead of the w.
func words(from, to int, odd ...int) string {
	var b strings.Builder
	for i := from; i < to; i++ {
		letter := "w"
		if slices.Contains(odd, i) {
			letter = "x"
		}
		fmt.Fprintf(&b, "%s%d", letter, i)
		if i%10 == 9 || i == to-1 {
			b.WriteString("\n")
		} else {
			b.WriteString(" ")
		}
	}
	return b.String()
}

// every gives the numbers with the same distance between them, so that no copy is long enough to be listed.
func every(distance, count int) []int {
	var all []int
	for i := range count {
		all = append(all, i*distance)
	}
	return all
}

// fifths gives so many of every five numbers.
func fifths(n int) []int {
	var all []int
	for i := range 200 {
		if i%5 < n {
			all = append(all, i)
		}
	}
	return all
}

// whole says that each file is one function.
func whole(all []files.File) map[string][]format.Function {
	functions := map[string][]format.Function{}
	for _, f := range all {
		functions[f.Name] = []format.Function{{File: f.Name, Name: "F", FirstLine: 1, Column: 1, LastLine: f.Lines(), DocLine: 1}}
	}
	return functions
}

func TestSimilar(t *testing.T) {
	code := words(0, 200)
	backwards := strings.Split(strings.TrimSpace(code), "\n")
	slices.Reverse(backwards)
	for name, c := range map[string]struct {
		codes []string
		want  []string
	}{
		"at the limit":                  {[]string{code, words(0, 200, every(4, 50)...)}, []string{"75: aF1-20 bF1-20"}},
		"just below it":                 {[]string{code, words(0, 200, append(every(4, 50), 199)...)}, nil},
		"rounded down":                  {[]string{code, words(0, 200, every(5, 39)...)}, []string{"80: aF1-20 bF1-20"}},
		"a longer one":                  {[]string{words(0, 150, every(50, 3)...), words(0, 196)}, []string{"75: aF1-15 bF1-20"}},
		"too much longer":               {[]string{words(0, 150, every(50, 3)...), words(0, 197)}, nil},
		"in another order":              {[]string{code, strings.Join(backwards, "\n")}, nil},
		"comments and spaces":           {[]string{code, "// why\n" + strings.ReplaceAll(words(0, 200, every(5, 40)...), " ", "\t /* x */ ")}, []string{"80: aF1-20 bF1-21"}},
		"too few lines":                 {[]string{words(0, 90, 45), words(0, 90)}, nil},
		"too few words and signs":       {[]string{strings.ReplaceAll(words(0, 74), " ", "\n"), strings.ReplaceAll(words(0, 74, 40), " ", "\n")}, nil},
		"enough of both":                {[]string{strings.ReplaceAll(words(0, 75), " ", "\n"), strings.ReplaceAll(words(0, 75, 40), " ", "\n")}, []string{"98: aF1-75 bF1-75"}},
		"a copy of most of it":          {[]string{code, words(0, 200, 0)}, []string{"20: a1-20 b1-20"}},
		"a copy of a small part":        {[]string{words(0, 300), words(0, 300, every(4, 45)...)}, []string{"13: a18-30 b18-30", "85: aF1-30 bF1-30"}},
		"the last two are most similar": {[]string{code, words(0, 200, fifths(1)...), words(0, 200, append(fifths(1), 2, 22, 42, 62, 82, 102, 122, 142, 162, 182)...)}, []string{"95: aF1-20 bF1-20 cF1-20"}},
		"only the end of a copy":        {[]string{words(0, 200), words(0, 200) + words(900, 910), words(1000, 1040) + words(50, 200)}, []string{"20: a1-20 b1-20 c5-19"}},
		"nothing":                       {[]string{"", ""}, nil},
		// Each is only like the ones next to it.
		"a row": {[]string{code, words(0, 200, fifths(1)...), words(0, 200, fifths(2)...), words(0, 200, fifths(3)...)}, []string{"80: aF1-20 bF1-20 cF1-20", "80: cF1-20 dF1-20"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := findWith(t, whole, c.codes...); !slices.Equal(got, c.want) {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

// Two similar functions after each other are copied to another file, together. They are not copies of each other.
func TestSimilarInTheSameCopy(t *testing.T) {
	first, second := words(0, 200), words(0, 200, every(4, 40)...)
	// Twice as many lines, so its last ones are where the second function is in the other file.
	longer := strings.NewReplacer("4 w", "4\nw").Replace(first)
	for name, c := range map[string]struct {
		first string // the first function in the other file
		lines int
		want  []string
	}{
		"the same lines": {first, 20, []string{"40: a1-40 b1-40", "80: aF1-20 aG21-40 bG21-40", "80: aG21-40 bF1-20 bG21-40"}},
		"other lines":    {longer, 40, []string{"60: a1-40 b1-60", "80: aF1-20 aG21-40 bG41-60", "80: aG21-40 bF1-40 bG41-60"}},
	} {
		two := func([]files.File) map[string][]format.Function {
			return map[string][]format.Function{"a": twoFunctions("a", 20), "b": twoFunctions("b", c.lines)}
		}
		if got := findWith(t, two, first+second, c.first+second); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

// twoFunctions gives F with so many lines, and G with the 20 after it.
func twoFunctions(file string, lines int) []format.Function {
	return []format.Function{{File: file, Name: "F", FirstLine: 1, Column: 1, LastLine: lines}, {File: file, Name: "G", FirstLine: lines + 1, Column: 1, LastLine: lines + 20}}
}

// A change in the rest of two functions that share a copy must list the copy, as they aren't listed as similar.
func TestNearCopy(t *testing.T) {
	var all []files.File
	for _, name := range []string{"a", "b"} {
		all = append(all, files.File{Name: name, Code: []byte(words(0, 200) + strings.ReplaceAll(words(200, 240), "w", name))})
	}
	problems, _ := Find(Go, all, whole(all), limits.Copies)
	if len(problems) != 1 || problems[0].Rule != format.Copy {
		t.Fatalf("got %v, want only the copy", problems)
	}
	for _, at := range problems[0].Places {
		if at.LastLine != 20 || at.NearFirst != 1 || at.NearLast != 24 {
			t.Errorf("%s: got a copy to %d, near %d-%d, want to 20, near 1-24", at.File, at.LastLine, at.NearFirst, at.NearLast)
		}
	}
}

// The limits decide what is listed, and a copy that is too short to be one is still similar.
func TestLimits(t *testing.T) {
	var all []files.File
	for i, code := range []string{words(0, 200), words(0, 200, every(4, 50)...), words(1000, 1120), words(1000, 1120)} {
		all = append(all, files.File{Name: string(rune('a' + i)), Code: []byte(code)})
	}
	for name, c := range map[string]struct {
		changed limits.Changed
		want    string
	}{
		"none changed":    {nil, "copy 12/10, similar 75/75"},
		"less similar":    {limits.Changed{format.Similar: 76}, "copy 12/10"},
		"at the limit":    {limits.Changed{format.Copy: 12}, "copy 12/12, similar 75/75"},
		"longer copies":   {limits.Changed{format.Copy: 13}, "similar 75/75"},
		"longer than all": {limits.Changed{format.Copy: 21}, ""},
		"shorter":         {limits.Changed{format.Copy: 5}, "copy 12/5, similar 75/75"},
	} {
		problems, _ := Find(Go, all, whole(all), c.changed.Over(limits.Copies))
		var got []string
		for _, p := range problems {
			got = append(got, fmt.Sprintf("%s %d/%d", p.Rule, p.Value, p.Limit))
		}
		if got := strings.Join(got, ", "); got != c.want {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
}

// Comparing each function with each place of the copy, for every two functions, would take minutes here.
func TestManyInTheSameCopy(t *testing.T) {
	const count = 600
	var code strings.Builder
	var functions []format.Function
	for i := range count {
		code.WriteString(words(0, 150) + words(1000*(i+1), 1000*(i+1)+50))
		functions = append(functions, format.Function{File: "a", Name: "F", FirstLine: 20*i + 1, Column: 1, LastLine: 20*i + 20})
	}
	all := func([]files.File) map[string][]format.Function { return map[string][]format.Function{"a": functions} }
	got := findWith(t, all, code.String())
	if len(got) != 1 || !strings.HasPrefix(got[0], "15: a1-15 a21-35 ") || len(strings.Fields(got[0])) != count+1 {
		t.Errorf("got %d problems, want only the copy: %.200q", len(got), got)
	}
}

// A function inside another one is only listed when the ones around it aren't similar.
func TestSimilarInside(t *testing.T) {
	inner, other := words(0, 200), words(0, 200, every(4, 40)...)
	inside := func(all []files.File) map[string][]format.Function {
		functions := map[string][]format.Function{}
		for _, f := range all {
			functions[f.Name] = []format.Function{
				{File: f.Name, Name: "Outer", FirstLine: 1, Column: 1, LastLine: f.Lines()},
				{File: f.Name, Name: "Inner", FirstLine: 2, Column: 1, LastLine: 21},
			}
		}
		return functions
	}
	for name, c := range map[string]struct {
		codes []string
		want  []string
	}{
		"in similar ones":   {[]string{"f(\n" + inner + ")\n", "f(\n" + other + ")\n"}, []string{"80: aOuter1-22 bOuter1-22"}},
		"in a copy":         {[]string{"f(\n" + inner + ")\n", "f(\n" + inner + ")\n"}, []string{"22: a1-22 b1-22"}},
		"in different ones": {[]string{"f(\n" + inner + words(1000, 1400) + ")\n", "f(\n" + other + words(2000, 2400) + ")\n"}, []string{"80: aInner2-21 bInner2-21"}},
		"in only one":       {[]string{"f(\n" + inner + ")\n"}, nil},
	} {
		if got := findWith(t, inside, c.codes...); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

// The fast way finds the same as comparing every two functions with the simplest way.
func TestSimilarAsSimple(t *testing.T) {
	all := someFunctions()
	rank(all, 50)
	want := make(matches, len(all))
	pairs := 0
	for j := range all {
		for i := range all {
			if i == j {
				continue
			}
			percent := 100 * simple(all[i].tokens, all[j].tokens) / max(len(all[i].tokens), len(all[j].tokens))
			if percent >= 75 {
				want[j] = append(want[j], match{int32(i), int32(percent)})
				pairs++
			}
		}
	}
	got := matchesIn(all, 75)
	for i := range all {
		if !slices.Equal(got[i], want[i]) {
			t.Errorf("%v: got %v, want %v", all[i].tokens, got[i], want[i])
		}
	}
	if pairs < 200 {
		t.Errorf("only %d are similar", pairs)
	}
}

// someFunctions gives groups of ten, where all are edited versions of the first.
func someFunctions() []*function {
	random := rand.New(rand.NewPCG(1, 2))
	var all []*function
	for range 30 {
		tokens := make([]int, 1+random.IntN(200))
		for i := range tokens {
			tokens[i] = random.IntN(1 + random.IntN(50)) // some are far more common than others
		}
		all = append(all, &function{tokens: tokens})
		for range 9 {
			all = append(all, &function{tokens: edited(random, tokens, random.IntN(len(tokens)/3+1))})
		}
	}
	return all
}

// edited changes, adds or takes away so many tokens.
func edited(random *rand.Rand, tokens []int, edits int) []int {
	tokens = slices.Clone(tokens)
	for range edits {
		at := random.IntN(len(tokens))
		switch random.IntN(3) {
		case 0:
			tokens[at] = random.IntN(50)
		case 1:
			tokens = slices.Insert(tokens, at, random.IntN(50))
		case 2:
			if len(tokens) > 1 {
				tokens = slices.Delete(tokens, at, at+1)
			}
		}
	}
	return tokens
}

// simple is the longest common subsequence as in textbooks.
func simple(a, b []int) int {
	above := make([]int, len(b)+1)
	for _, x := range a {
		row := make([]int, len(b)+1)
		for j, y := range b {
			row[j+1] = max(above[j+1], row[j])
			if x == y {
				row[j+1] = above[j] + 1
			}
		}
		above = row
	}
	return above[len(b)]
}
