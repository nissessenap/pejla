package golang

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/format"
)

func measureFiles(t *testing.T, files map[string]string) (*format.Report, error) {
	t.Helper()
	dir := t.TempDir()
	for name, code := range files {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(code), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	return Measure(root, slices.Sorted(maps.Keys(files)))
}

func mustMeasure(t *testing.T, code string) *format.Report {
	t.Helper()
	report, err := measureFiles(t, map[string]string{"a.go": code})
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func TestFunctions(t *testing.T) {
	report := mustMeasure(t, `package a

// doc
func (l *List[K, V]) Add(a, b int, more ...string) {
	if a > b && b > 0 {
		return
	}
}

func empty() {
	// only a comment
}

func oneLine() { return }

func short() {
	return
}

func unnamed(int, string, func(int) error) {}

func assembly(a int)

//line other.y:900
func moved() { for { if true { } } }

type T struct{}
func (T) A() {}; func (T) B() {}

var run = func(a int) {
	for {
	}
}

var other = map[string]func(){"x": func() { for { } }}

func last(int) {}
`)
	want := []string{
		"(*List).Add [int int ...string] 4:1-8 doc 3 complexity 3 cognitive 2 nesting 1 arguments 3 length 3 conditional 1",
		"empty [] 10:1-12 doc 10 complexity 1 cognitive 0 nesting 0 arguments 0 length 0 conditional 0",
		"oneLine [] 14:1-14 doc 14 complexity 1 cognitive 0 nesting 0 arguments 0 length 0 conditional 0",
		"short [] 16:1-18 doc 16 complexity 1 cognitive 0 nesting 0 arguments 0 length 1 conditional 0",
		"unnamed [int string func(int) error] 20:1-20 doc 20 complexity 1 cognitive 0 nesting 0 arguments 3 length 0 conditional 0",
		"assembly [int] 22:1-22 doc 22 complexity 1 cognitive 0 nesting 0 arguments 1 length 0 conditional 0",
		"moved [] 25:1-25 doc 24 complexity 3 cognitive 3 nesting 2 arguments 0 length 0 conditional 0",
		"(T).A [] 28:1-28 doc 28 complexity 1 cognitive 0 nesting 0 arguments 0 length 0 conditional 0",
		"(T).B [] 28:18-28 doc 28 complexity 1 cognitive 0 nesting 0 arguments 0 length 0 conditional 0",
		"run [int] 30:11-33 doc 30 nesting 1 conditional 0",
		"last [int] 37:1-37 doc 37 complexity 1 cognitive 0 nesting 0 arguments 1 length 0 conditional 0",
	}
	checkFunctions(t, report, want)
}

func TestNamesAndDocs(t *testing.T) {
	report := mustMeasure(t, `package a

func (s *Set[T]) Has() {}
func (s (Set[T])) Len() {}

// doc of the group
var (
	// doc
	a, b = 1, func() {}
	c = func() {}
)

// doc
var d = func() {}
`)
	checkFunctions(t, report, []string{
		"(*Set).Has [] 3:1-3 doc 3 complexity 1 cognitive 0 nesting 0 arguments 0 length 0 conditional 0",
		"(Set).Len [] 4:1-4 doc 4 complexity 1 cognitive 0 nesting 0 arguments 0 length 0 conditional 0",
		"b [] 9:12-9 doc 8 nesting 0 conditional 0",
		"c [] 10:6-10 doc 10 nesting 0 conditional 0",
		"d [] 14:9-14 doc 13 nesting 0 conditional 0",
	})
}

func checkFunctions(t *testing.T, report *format.Report, want []string) {
	t.Helper()
	var got []string
	for _, f := range report.Functions {
		s := fmt.Sprintf("%s %v %d:%d-%d doc %d", f.Name, f.Parameters, f.FirstLine, f.Column, f.LastLine, f.DocLine)
		for _, rule := range []string{format.Complexity, format.Cognitive, format.Nesting, format.Arguments, format.Length, format.Conditional} {
			if v, ok := f.Values[rule]; ok {
				s += fmt.Sprintf(" %s %d", rule, v)
			}
		}
		got = append(got, s)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func summary(report *format.Report) string {
	var lines []string
	for _, p := range report.Problems {
		place := p.Places[0]
		s := fmt.Sprintf("%s %s %d", place.Function, p.Rule, p.Value)
		if place.Line > 0 {
			s += fmt.Sprintf(" line %d", place.Line)
		}
		if a := place.Accepted; a != nil {
			s += fmt.Sprintf(" accepted %q %v", a.Reason, a.General)
		}
		lines = append(lines, strings.TrimSpace(s))
	}
	return strings.Join(lines, "\n")
}

// A value at the limit is a problem, and one below is not.
func TestLimits(t *testing.T) {
	ifs := func(n int) string { return strings.Repeat("\tif true {}\n", n) }
	nested := func(n int) string { return strings.Repeat("for {\n", n) + strings.Repeat("}\n", n) }
	lines := func(n int) string { return strings.Repeat("//\n", n-1) + "return\n" }
	got := summary(mustMeasure(t, "package a\n"+
		"func c8() {\n"+ifs(7)+"}\nfunc c9() {\n"+ifs(8)+"}\n"+
		"func n3() {\n"+nested(3)+"}\nfunc n4() {\n"+nested(4)+"}\n"+
		"func a4(a, b, c, d int) {}\nfunc a5(a, b, c, d, e int) {}\n"+
		"func u4(int, int, int, int) {}\nfunc u5(int, int, int, int, int) {}\n"+
		"func l79() {\n"+lines(79)+"}\nfunc l80() {\n"+lines(80)+"}\n"+
		"var v = []func(){func() {\n"+nested(5)+"}}\n"))
	want := "c9 complexity 9\nn4 nesting 4 line 33\na5 arguments 5\nu5 arguments 5\nl80 length 80\nnesting 5 line 211"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	for n, want := range map[int]string{999: "", 1000: "file-length 1000"} {
		for _, code := range []string{"package a" + strings.Repeat("\n", n), "package a" + strings.Repeat("\n", n-1) + "// no newline"} {
			if got := summary(mustMeasure(t, code)); got != want {
				t.Errorf("%d lines: got %q", n, got)
			}
		}
	}
}

func TestAccepted(t *testing.T) {
	const deep = "for {\nfor {\nfor {\nfor { // inner\n}\n}\n}\n}\n"
	const five = "(a, b, c, d, e int) {}\n"
	for name, c := range map[string]struct{ code, want string }{
		"named":             {"//nolint:nestif // flat\nfunc f() {\n" + deep + "}\n", `f nesting 4 line 7 accepted "flat" false`},
		"no reason":         {"//nolint:nestif\nfunc f() {\n" + deep + "}\n", `f nesting 4 line 7 accepted "" false`},
		"in the doc":        {"// f is.\n//nolint:gosec,nestif // x\n// More.\nfunc f() {\n" + deep + "}\n", `f nesting 4 line 9 accepted "x" false`},
		"another linter":    {"//nolint:errcheck // x\nfunc f() {\n" + deep + "}\n", `f nesting 4 line 7`},
		"nolint":            {"func f" + strings.TrimSpace(five) + " //nolint // x\n", `f arguments 5 accepted "x" true`},
		"all":               {"//nolint:all\nfunc f" + five, `f arguments 5 accepted "" true`},
		"all, and a name":   {"//nolint:gosec,all // x\nfunc f" + five, `f arguments 5 accepted "x" true`},
		"revive":            {"//nolint:revive // name\nfunc f" + five, `f arguments 5 accepted "name" true`},
		"not a nolint":      {"//nolintx\nfunc f" + five, `f arguments 5`},
		"empty line":        {"//nolint\n\nfunc f" + five, `f arguments 5`},
		"on the block":      {"func f() {\n" + strings.Replace(deep, "// inner", "//nolint:nestif // x", 1) + "}\n", `f nesting 4 line 6 accepted "x" false`},
		"above the block":   {"func f() {\n//nolint:nestif // x\n" + deep + "}\n", `f nesting 4 line 7 accepted "x" false`},
		"one of two":        {"func f() {\n//nolint:nestif // x\n" + deep + deep + "}\n", "f complexity 9\nf nesting 4 line 15"},
		"both, one general": {"func f() {\n//nolint:nestif // x\n" + deep + "//nolint // y\n" + deep + "}\n", "f complexity 9\nf nesting 4 line 7 accepted \"x\" true"},
		"revive:disable": {"//revive:disable-next-line:argument-limit it is fine\nfunc f" + five + "func g" + five,
			"f arguments 5 accepted \"it is fine\" false\ng arguments 5"},
		"revive:disable first in the doc": {"//revive:disable-next-line:argument-limit it is fine\n// f is.\n// More.\nfunc f" + five + "func g" + five,
			"f arguments 5 accepted \"it is fine\" false\ng arguments 5"},
		"revive:disable of two rules in the doc": {"//revive:disable-next-line:argument-limit right\n//revive:disable-next-line:cyclomatic wrong\n// f is.\nfunc f" + five,
			`f arguments 5 accepted "right" false`},
		"revive:disable with a name, then without": {"//revive:disable-next-line:argument-limit why\n//revive:disable-next-line\nfunc f" + five,
			`f arguments 5 accepted "why" false`},
		"revive:disable that was turned off again": {"//revive:disable:argument-limit only g\nfunc g" + five + "\n//revive:enable:argument-limit\n\n//revive:disable-next-line\nfunc f" + five,
			"g arguments 5 accepted \"only g\" false\nf arguments 5 accepted \"\" true"},
		"revive:disable above an empty line": {"//revive:disable-next-line:argument-limit x\n// f is.\n\nfunc f" + five, "f arguments 5"},
		"revive:disable-line": {"func f" + strings.TrimSpace(five) + " //revive:disable-line:argument-limit it is fine\nfunc g" + five,
			"f arguments 5 accepted \"it is fine\" false\ng arguments 5"},
		"revive:disable for all": {"//revive:disable\nfunc f" + five + "//revive:enable\nfunc g" + five,
			"f arguments 5 accepted \"\" true\ng arguments 5"},
		"revive:disable inside": {"func f() {\n//revive:disable:cyclomatic flat\n" + strings.Repeat("if true {}\n", 8) + "}\n",
			`f complexity 9 accepted "flat" false`},
		"reason of the right comment": {"//revive:disable:argument-limit legacy\n\n//revive:disable-next-line:argument-limit only g\nfunc g" + five + "func f" + five,
			"g arguments 5 accepted \"only g\" false\nf arguments 5 accepted \"legacy\" false"},
		"line that isn't accepted": {"func f() {\n//nolint:nestif\n" + strings.Replace(deep, "// inner\n", "\nfor {\n}\n", 1) + "for {\nfor {\nfor {\nif true {}\n}\n}\n}\n}\n",
			"f complexity 10\nf nesting 5 line 17"},
		"revive:disable of another rule": {"//revive:disable:cyclomatic\nfunc f() {\n" + deep + "}\nfunc g(int, int, int, int, int) {}\n",
			"f nesting 4 line 7\ng arguments 5"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := summary(mustMeasure(t, "package a\n"+c.code)); got != c.want {
				t.Errorf("got\n%s\nwant\n%s", got, c.want)
			}
		})
	}
	got := summary(mustMeasure(t, "//nolint // whole file\npackage a\nfunc f"+five+strings.Repeat("\n", 1000)+"var x int\n"))
	if want := "file-length 1004 accepted \"whole file\" true\nf arguments 5 accepted \"whole file\" true"; got != want {
		t.Errorf("above package: got\n%s\nwant\n%s", got, want)
	}
}

func TestSkipped(t *testing.T) {
	const broken = "not Go"
	report, err := measureFiles(t, map[string]string{
		"gen.go":             "// Code generated by x. DO NOT EDIT.\n\npackage a\nfunc f() {}\n",
		"vendor/x/a.go":      broken,
		"a/testdata/a.go":    broken,
		".hidden/a.go":       broken,
		"_a.go":              broken,
		"-config_windows.go": "package a\nfunc f() {}\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprint(report.Skipped)
	want := "[{.hidden/a.go excluded} {_a.go excluded} {a/testdata/a.go excluded} {gen.go generated} {vendor/x/a.go excluded}]"
	if got != want {
		t.Errorf("got %s", got)
	}
	if len(report.Functions) != 1 {
		t.Errorf("functions: %+v", report.Functions)
	}
}

func TestErrors(t *testing.T) {
	if _, err := measureFiles(t, map[string]string{"a.go": "package a\nfunc f() {\n"}); err == nil {
		t.Error("no error for a file that doesn't parse")
	}
	if _, err := measureFiles(t, map[string]string{"a.go": ""}); err == nil {
		t.Error("no error for an empty file")
	}

	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.Mkdir(secret, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secret, "a.go"), []byte("package a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Symlink(secret, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := Measure(root, []string{"link/a.go"}); err == nil {
		t.Error("no error for a file outside the repo")
	}
}

// How revive counts, so that an update that changes it is noticed. 1.17.1 missed range loops, for one.
func TestCounting(t *testing.T) {
	const loops = "for range 3 {\nfor range 3 {\nif true && true {\nfor {\n}\n}\n}\n}\n"
	values := mustMeasure(t, "package a\nfunc f(a, b int) {\n"+loops+"}\n").Functions[0].Values
	want := map[string]int{"complexity": 6, "cognitive": 11, "nesting": 4, "arguments": 2, "length": 8, "conditional": 1}
	if !maps.Equal(values, want) {
		t.Errorf("got %v", values)
	}
	for _, depth := range []int{9, 10, 11, 23} { // more than one run of levels
		code := "package a\nfunc f() {\n" + strings.Repeat("for {\n", depth) + strings.Repeat("}\n", depth) + "}\n"
		if got := mustMeasure(t, code).Functions[0].Values["nesting"]; got != depth {
			t.Errorf("nesting %d, want %d", got, depth)
		}
	}
}

// revive by itself skips these.
func TestNestingInHeaders(t *testing.T) {
	const deep = "g(func() bool {\nfor {\nfor {\nfor {\nfor {\n}\n}\n}\n}\nreturn true })"
	for _, code := range []string{
		"if x := " + deep + "; x {}", "if " + deep + " {}", "for x := " + deep + "; ; {}", "for " + deep + " {}",
		"for ; ; " + deep + " {}", "for range " + deep + " {}", "for a[" + deep + "] = range b {}", "switch " + deep + " {}", "switch {\ncase " + deep + ":\n}",
		"select {\ncase <-" + deep + ":\n}", "if h(func() { if " + deep + " {} }) {}",
	} {
		if got := mustMeasure(t, "package a\nfunc f() {\n"+code+"\n}\n").Functions[0].Values["nesting"]; got != 4 {
			t.Errorf("nesting %d in\n%s", got, code)
		}
	}
}

func TestConditional(t *testing.T) {
	for code, want := range map[string]string{
		"func f() { _ = a && b }":                                  "",
		"func f() { _ = a && b\n_ = a || b }":                      "",
		"func f() {\nif a && b || c {}\n}":                         "f conditional 2 line 3",
		"func f() bool { return !(a && b) && (c) }":                "f conditional 2 line 2",
		"func f() { g(a && b, a || b) }":                           "",
		"func f() { _ = a && g(b || c) }":                          "f conditional 2 line 2",
		"func f() { _ = a && g(func() bool { return a || b }) }":   "",
		"func f() { _ = a && g(func() bool {\nreturn a||b||c }) }": "f conditional 2 line 3",
		"var v = a && b && c":                                      "conditional 2 line 2",
		"var v = func() { _ = a && b && c }":                       "v conditional 2 line 2",
		"func f() { _ = a && b && c } //nolint // x":               `f conditional 2 line 2 accepted "x" true`,
		"func f() { _ = a && b && c } //nolint:gocyclo":            "f conditional 2 line 2",
		"func f() {\n_ = a && b && c //nolint\n_ = a && b && c }":  "f conditional 2 line 4",
		"//revive:disable\nfunc f() { _ = a && b && c }":           "f conditional 2 line 3",
	} {
		if got := summary(mustMeasure(t, "package a\n"+code+"\n")); got != want {
			t.Errorf("%s\ngot  %s\nwant %s", code, got, want)
		}
	}
}
