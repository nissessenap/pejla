package scala

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/limits"
)

// These say how we count. That it's the same as in our rule for Scalafix is tested in compare_test.go.

func measureCode(t *testing.T, code string) *format.Report {
	t.Helper()
	report, broken, err := Language.Measure(t.Context(), []files.File{{Name: "a.scala", Code: []byte(code)}}, nil)
	if err != nil || len(broken) > 0 {
		t.Fatalf("%v %v in %s", err, broken, code)
	}
	return report
}

// Each has only the body of a function.
func TestCounts(t *testing.T) {
	for body, want := range map[string]struct{ complexity, nesting, conditional int }{
		"a":                                           {1, 0, 0},
		"if (a) b else c":                             {2, 1, 0},
		"if (a) b else if (c) d else e":               {3, 1, 0},
		"if (a) b else (if (c) d else e)":             {3, 1, 0},
		"if (a) b else { if (c) d else e }":           {3, 2, 0},
		"if (if (a) b else c) d":                      {3, 1, 0},
		"while (a) b":                                 {2, 1, 0},
		"do a while (b)":                              {2, 1, 0},
		"for (a <- b) c":                              {2, 1, 0},
		"for (a <- b if c) d":                         {3, 1, 0},
		"for (a <- b) yield c":                        {1, 0, 0},
		"for (a <- b if c) yield d":                   {2, 0, 0},
		"a match { case 1 => b; case _ => c }":        {2, 1, 0},
		"a match { case b => c }":                     {1, 1, 0},
		"a match { case B => c }":                     {2, 1, 0},
		"a match { case `b` => c }":                   {2, 1, 0},
		"a match { case b if c => d }":                {2, 1, 0},
		"a match { case b @ _ => c }":                 {1, 1, 0},
		"a match { case (b) => c }":                   {1, 1, 0},
		"a match { case (b, c) => d }":                {2, 1, 0},
		"a match { case b && c => d }":                {2, 1, 0},
		"try a catch { case b: C => d }":              {2, 1, 0},
		"try a catch case b: C if d => e":             {2, 1, 0},
		"try a finally b":                             {1, 1, 0},
		"a.map { case (b, c) => d }":                  {2, 0, 0},
		"a.map { case 1 => b; case 2 => c }":          {3, 1, 0},
		"a.map(b => if (b) c)":                        {2, 1, 0},
		"a && b":                                      {2, 0, 1},
		"a && (b || c)":                               {3, 0, 2},
		"a `&&` b":                                    {2, 0, 1},
		"a.&&(b)":                                     {2, 0, 1},
		"a && b(c || d)":                              {3, 0, 2},
		"a && b.exists(c => c || d)":                  {3, 0, 1},
		"a && b.exists(_ || d)":                       {3, 0, 1},
		"a && b.exists(c || _.d(_))":                  {3, 0, 1},
		"a && f(_)":                                   {2, 0, 1},
		"a && { b || c }":                             {3, 0, 1},
		"a && (if (b || c) d else e)":                 {4, 1, 1},
		"new A { def g = if (a && b) c }":             {1, 0, 0},
		"{ @nowarn(\"a && b\") val c = d; if (c) e }": {2, 1, 0},
		"{ // if (a && b)\n a }":                      {1, 0, 0},
		"s\"if ${if (a && b) c}\"":                    {3, 1, 1},
	} {
		f := measureCode(t, "object A { def f = "+body+" }").Functions[0]
		if f.Values[format.Complexity] != want.complexity || f.Values[format.Nesting] != want.nesting || f.Values[format.Conditional] != want.conditional {
			t.Errorf("%s: got %v, want %v", body, f.Values, want)
		}
	}
}

// Scala has no rule for where a { can be, and tree-sitter reads some of these in another way than Scala does.
func TestBraceOnItsOwnLine(t *testing.T) {
	for _, before := range []string{
		"new B", "new B[C]", "new B(1)", "new B(1) with C", "throw new B", "a.map", "a(b)", "if (a)", "if (a) // why", "if (a) b else", "while (a)", "for (a <- b)",
		"a match", "try", "if (a)\n  // why",
	} {
		// Everything in the braces is as deep as in the braces on the same line. What comes after them is not in them.
		same := strings.NewReplacer("\n  // why", "", " // why", "").Replace(before)
		code := func(before string) string {
			return "object A {\n  def f = {\n    " + before + "{ case a =>\n      if (b) { if (c) { d } }\n    }\n    if (c) d\n  }\n\n  def g = 1\n}"
		}
		got, want := measureCode(t, code(before+"\n    ")).Functions, measureCode(t, code(same+" ")).Functions
		if len(got) != 2 || len(want) != 2 || got[1].Name != "A.g" {
			t.Fatalf("%s: got %v and %v", before, got, want)
		}
		for rule, value := range want[0].Values {
			if rule == format.Length { // the line with the brace
				value++
			}
			if got[0].Values[rule] != value {
				t.Errorf("%s: %s is %d, and %d on one line", before, rule, got[0].Values[rule], value)
			}
		}
	}
	// As the body of a function, too.
	f := measureCode(t, "object A {\n  def f(a: B): C = new D[E]\n  {\n    if (a) { if (b) c }\n  }\n}").Functions
	if len(f) != 1 || f[0].LastLine != 5 || f[0].Values[format.Nesting] != 2 {
		t.Errorf("got %v", f)
	}
	// After a blank line it's a block of its own.
	f = measureCode(t, "object A {\n  def f = a\n\n  {\n    if (a) b\n  }\n}").Functions
	if len(f) != 1 || f[0].LastLine != 2 {
		t.Errorf("after a blank line: got %v", f)
	}
}

// Lines that start with { and where joining them with the line before would change the code.
func TestBraceThatStartsSomething(t *testing.T) {
	block := func(before string) string {
		return "object A:\n  def f(x: Int) =\n    " + before + "\n      { if x > 1 then a }\n      if x > 2 then b\n    c\n  def g = 1\n"
	}
	for code, nesting := range map[string]int{
		"object A:\n  def f(x: Int) =\n    { if x > 1 then a }\n    if x > 2 then b\n  def g = 1\n": 1,
		block("if a then"):        2,
		block("if a then b else"): 2,
		block("while a do"):       2,
		block("try"):              2,
		block("val y ="):          1,
		block("b.map: y =>"):      1,
		"object A {\n  def f = {\n    import a._\n    {\n      if (x > 1) c\n    }\n  }\n  def g = 1\n}":                                         1,
		"object A {\n  def f = {\n    if (a) return\n    {\n      if (x > 1) c\n    }\n  }\n  def g = 1\n}":                                      1,
		"object A {\n  def f = {\n    <div>\n      <a href=\"http://a.b\">http://a.b</a>\n      {if (x > 1) x}\n    </div>\n  }\n  def g = 1\n}": 1,
		"object A {\n  import a.b\n  { a }\n  def f = { if (a) b }\n  def g = 1\n}":                                                              1,
	} {
		f := measureCode(t, code).Functions
		if len(f) != 2 || f[0].Values[format.Nesting] != nesting || f[1].Name != "A.g" {
			t.Errorf("%s: got %v", code, f)
		}
	}
	f := measureCode(t, "object A {\n  def f(a: B /* why */)\n  { b }\n  def g(a: B /* why */\n    { type C = Int }) = 1\n}").Functions
	if len(f) != 2 || f[1].Parameters[0] != "B { type C = Int }" {
		t.Errorf("got %v", f)
	}
}

// Words that Scala 3 has a use for, and that can still be names.
func TestSoftKeywords(t *testing.T) {
	for _, body := range []string{"inline(a)", "b(inline(a))", "inline\"a\"", "{ val extension = b; extension.c(extension) }", "a match {\ncase extension: B =>\n  extension\ncase c => c\n}"} {
		measureCode(t, "def f = "+body)
	}
	if got := measureCode(t, "object A { inline def f(inline a: Int) = inline (a) match { case b => 1 }\nextension (a: Int) def g(b: C) = 1 }").Functions; len(got) != 2 || len(got[1].Parameters) != 2 {
		t.Errorf("got %v", got)
	}

	f := measureCode(t, "extension (x: Int)\n  def f(y: Int) = 1\nend extension\nextension (x: Long)\n  def g(y: Int) = 1\n").Functions
	if len(f) != 2 || len(f[1].Parameters) != 2 {
		t.Errorf("got %v", f)
	}

	report := measureCode(t, "@JsonSerialize(using = classOf[A])\nclass B { def f(a: C)(using D) = g(using = 1) }")
	if got := report.Functions[0].Values[format.Arguments]; got != 1 {
		t.Errorf("got %d", got)
	}
}

func TestLength(t *testing.T) {
	for code, want := range map[string]int{
		"def f: Int":                           0,
		"def f = a":                            1,
		"def f = {}":                           0,
		"def f = { a }":                        1,
		"def f = {\n  a\n\n  // b\n  c\n}":     2,
		"def f() {\n  a\n}":                    1,
		"def f =\n{\n  a\n}":                   1,
		"def f = (\n  a &&\n  b\n)":            2,
		"def f = a {\n  b\n}":                  3,
		"def f =\n  a\n  /* b\n  */\n  c":      2,
		"def f = \"\"\"a\n\n  b\"\"\"":         3,
		"def f = s\"\"\"a\n\n  ${b}\"\"\"":     3,
		"def f(a: Int,\n  b: Int): Int =\n  a": 1,
	} {
		if got := measureCode(t, code).Functions[0].Values[format.Length]; got != want {
			t.Errorf("%s: got %d, want %d", code, got, want)
		}
	}
}

func TestFunctions(t *testing.T) {
	for code, want := range map[string]string{
		"object A { class B { def f(a: Int, b: => C) = 1 } }":           "A.B.f [Int => C] 2",
		"package a.b\ntrait A { def f: Int }":                           "A.f [] 0",
		"class A { override def f(a: Int) = 1 }":                        "A.f [Int] <nil>",
		"class A { def this(a: Int) = this() }":                         "A.this [Int] 1",
		"def f(a: Int)(implicit b: C, d: E) = 1":                        "f [Int C E] 1",
		"def f(a: Int)(using C)(b: D*) = 1":                             "f [Int C D*] 2",
		"def f(a: B[C, // d\n  E]) = 1":                                 "f [B[C, E]] 1",
		"extension (a: Int) def f(b: C) = 1":                            "f [Int C] 1",
		"extension (a: Int) { def f(b: C) = 1 }":                        "f [Int C] 1",
		"given Ord[Int] with { def f = 1 }":                             "Ord[Int].f [] 0",
		"given a: Ord[Int] with { def f = 1 }":                          "a.f [] 0",
		"object `a b` { def `c d` = 1 }":                                "a b.c d [] 0",
		"object A { val b = { def f = 1; f } }":                         "A.f [] 0",
		"class A(b: Int, c: Int, d: Int, e: Int, g: Int) { def f = 1 }": "A.f [] 0",
		"object A { type B = { def f: Int } }":                          "A.B.f [] 0",
		"object A { def f(a: Int = { def g = 1; g }) = 1 }":             "A.f [Int] 1, A.f.g [] 0",
	} {
		var got []string
		for _, f := range measureCode(t, code).Functions {
			arguments := "<nil>"
			if n, ok := f.Values[format.Arguments]; ok {
				arguments = fmt.Sprint(n)
			}
			got = append(got, fmt.Sprint(f.Name, " ", f.Parameters, " ", arguments))
		}
		if strings.Join(got, ", ") != want {
			t.Errorf("%s: got %s, want %s", code, strings.Join(got, ", "), want)
		}
	}
}

func TestLines(t *testing.T) {
	for code, want := range map[string]string{
		"def f = 1":                              "1 1:1 1",
		"  def f =\n    1\n\n// a\ndef g = 1":    "1 1:3 2",
		"/** a\n  */\n@b\ndef f = 1":             "1 4:1 4",
		"val a = 1 // b\n// c\ndef f = 1":        "2 3:1 3",
		"// a\n\ndef f = 1":                      "3 3:1 3",
		"val å = \"😀\"; def f = 1":               "1 1:15 1",
		"@a @b private def f = {\n  1\n} // c\n": "1 1:7 3",
		"def f =\n  a match\n    case 1 => 2\n  end match\nend f\nval b = 1": "1 1:1 4",
	} {
		f := measureCode(t, code).Functions[0]
		if got := fmt.Sprintf("%d %d:%d %d", f.DocLine, f.FirstLine, f.Column, f.LastLine); got != want {
			t.Errorf("%s: got %s, want %s", code, got, want)
		}
	}
}

const many = "def f(a: Int, b: Int, c: Int, d: Int, e: Int) = 1"

func TestAccepted(t *testing.T) {
	const accepted, open = "&{why false}", "<nil>"
	for code, want := range map[string]string{
		many: open,
		"// pejla:accept arguments; why\n" + many:                                                                   accepted,
		"/* pejla:accept arguments; why */\n" + many:                                                                accepted,
		"// pejla:accept nesting, arguments; why\n" + many:                                                          accepted,
		"// pejla:accept arguments; why\n@a\n" + many:                                                               accepted,
		"// pejla:accept arguments\n" + many:                                                                        "&{ false}",
		"// pejla:accept arguments; why\nobject A {\n  " + many + "\n}":                                             accepted,
		"// pejla:accept nesting; why\n" + many:                                                                     open,
		"// pejla:accept arguments why\n" + many:                                                                    open,
		"// pejla:accept; why\n" + many:                                                                             open,
		"// pejla:accept arguments; why\ndef g = 1\n" + many:                                                        open,
		"// pejla:accept arguments; why\ndef f(a: Int, b: Int, c: Int, d: Int, e: Int) = a match {\ncase b => c\n}": accepted,
		many + " // pejla:accept arguments; why":                                                                    open,
		many + "\n// pejla:accept arguments; why":                                                                   open,
		"val a = \"\"\"\n// pejla:accept arguments; why\n\"\"\"\n" + many:                                           open,
		"// scalafix:off Pejla.arguments; why\n" + many:                                                             open,
		"@SuppressWarnings(Array(\"scalafix:Pejla.arguments\"))\n" + many:                                           open,
		"// scalafix:on all\n" + many:                                                                               open, // stopped the review when Scalafix read it
		"// scalafix:off (; why\n" + many:                                                                           open, // the same
	} {
		report := measureCode(t, code)
		if len(report.Problems) != 1 {
			t.Fatalf("%s: %v", code, report.Problems)
		}
		if got := fmt.Sprint(report.Problems[0].Places[0].Accepted); got != want {
			t.Errorf("%s: got %s, want %s", code, got, want)
		}
	}
}

// Every limit, and the value just below it.
func TestLimits(t *testing.T) {
	code := func(rule string, n int) string {
		switch rule {
		case format.Complexity:
			return "def f = {" + strings.Repeat(" if (a) b;", n-1) + " }"
		case format.Nesting:
			return "def f = " + strings.Repeat("if (a) { ", n) + "b" + strings.Repeat(" }", n)
		case format.Arguments:
			return "def f(" + strings.Repeat("a: Int, ", n-1) + "a: Int) = 1"
		case format.Length:
			return "def f = {\n" + strings.Repeat("a\n", n) + "}"
		case format.Conditional:
			return "def f = a" + strings.Repeat(" && a", n)
		}
		return ""
	}
	for _, l := range limits.Scala {
		if p := measureCode(t, code(l.Rule, l.Value-1)).Problems; len(p) != 0 {
			t.Errorf("%s below the limit: %v", l.Rule, p)
		}
		p := measureCode(t, code(l.Rule, l.Value)).Problems
		if len(p) != 1 || p[0].Rule != l.Rule || p[0].Value != l.Value || p[0].Limit != l.Value || p[0].Linter != "pejla" {
			t.Errorf("%s at the limit: %v", l.Rule, p)
		}
	}
}

// None of these may look healthy. The other file is still measured.
func TestBroken(t *testing.T) {
	for code, want := range map[string]string{
		"object A {\n  def f((a: Int) = 1\n}":   "a.scala: 2:",
		"object A {\n  def f = 1":               "a.scala: ",
		"object A {\n  /* never ends\n}":        "a.scala: ",
		"object A {\n  val a = \"never ends\n}": "a.scala: 2:",
		"object A { def f = if (a }":            "a.scala: 1:",
		"def f = 1\rdef g = 1":                  "carriage return",
		"def f = 1\r":                           "carriage return",
		"def f = 1\r\r\n":                       "carriage return",
		"\x00\x01":                              "a.scala: ",
		"\uFEFF= // x\n":                        "a.scala: 1:1",
		"def f = 1\n\xff\xfe":                   "a.scala: ",
	} {
		all := []files.File{{Name: "a.scala", Code: []byte(code)}, {Name: "b.scala", Code: []byte("def g = 1\r\n")}}
		report, broken, err := Language.Measure(t.Context(), all, nil)
		if err != nil {
			t.Fatal(err)
		}
		if broken["a.scala"] == nil || !strings.Contains(broken["a.scala"].Error(), want) {
			t.Errorf("%q: got %v, want %s", code, broken["a.scala"], want)
		}
		if len(report.Functions) != 1 || report.Functions[0].File != "b.scala" || len(broken) != 1 {
			t.Errorf("%q: %v %v", code, report.Functions, broken)
		}
	}
}

func TestStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := Language.Measure(ctx, []files.File{{Name: "a.scala"}}, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestNoFiles(t *testing.T) {
	if report, _, err := Language.Measure(t.Context(), nil, nil); err != nil || len(report.Linters) > 0 {
		t.Errorf("%v %v", report, err)
	}
	if got := measureCode(t, "").Linters; len(got) != 1 || got[0].Name != Language.Parser || got[0].Version == "" {
		t.Errorf("got %v", got)
	}
}

// A generated expression must not take all of the stack or time.
func TestLongExpression(t *testing.T) {
	f := measureCode(t, "def f = a"+strings.Repeat(" && a", 5000)).Functions[0]
	if f.Values[format.Conditional] != 5000 {
		t.Errorf("got %v", f.Values)
	}
	// Each level must not double the work.
	f = measureCode(t, "def f = a && "+strings.Repeat("g(", 1000)+"b || _"+strings.Repeat(")", 1000)).Functions[0]
	if f.Values[format.Conditional] != 1 {
		t.Errorf("got %v", f.Values)
	}
}

// The rule for Scalafix has limits of its own, for those who use it without pejla.
func TestSameLimitsInRule(t *testing.T) {
	var defaults []string
	for _, l := range limits.Scala {
		defaults = append(defaults, fmt.Sprintf("%s: Int = %d", l.Rule, l.Value))
	}
	rule, err := os.ReadFile("../../scalafix/src/main/scala/Pejla.scala")
	if err != nil {
		t.Fatal(err)
	}
	if want := "case class Limits(" + strings.Join(defaults, ", ") + ")"; !strings.Contains(string(rule), want) {
		t.Errorf("no %q in the rule", want)
	}
}
