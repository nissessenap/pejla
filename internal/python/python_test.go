package python

import (
	"fmt"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/limits"
)

// These say how we count. That it's the same for more code, and as Python and ruff read it, is tested in compare_test.go.

func measureCode(t *testing.T, code string) *format.Report {
	t.Helper()
	report, broken, err := Language.Measure(t.Context(), []files.File{{Name: "a.py", Code: []byte(code)}}, nil)
	if err != nil || len(broken) > 0 {
		t.Fatalf("%v %v in %s", err, broken, code)
	}
	return report
}

// indent puts the lines in a function.
func indent(body string) string {
	return "def f(a):\n    " + strings.ReplaceAll(body, "\n", "\n    ") + "\n"
}

// Each has only the body of a function.
func TestCounts(t *testing.T) {
	for body, want := range map[string]struct{ complexity, nesting, conditional int }{
		"a":                                    {1, 0, 0},
		"if a: b\nelse: c":                     {2, 1, 0},
		"if a: b\nelif c: d":                   {3, 1, 0},
		"if a: b\nelse:\n  if c: d":            {3, 2, 0},
		"if a: b\nelif c:\n  if d: e":          {4, 2, 0},
		"while a: b":                           {2, 1, 0},
		"while a: b\nelse: c":                  {2, 1, 0},
		"for b in a: c":                        {2, 1, 0},
		"for b in a:\n  while c: d":            {3, 2, 0},
		"with a: b":                            {1, 0, 0},
		"try: b\nfinally: c":                   {1, 1, 0},
		"try: b\nexcept C: d\nexcept: e":       {3, 1, 0},
		"try: b\nexcept C: d\nelse: e":         {2, 1, 0},
		"match a:\n  case 1: b\n  case _: c":   {2, 1, 0},
		"match a:\n  case 1: b\n  case c: d":   {2, 1, 0},
		"match a:\n  case c if d: b":           {2, 1, 0},
		"match a:\n  case (b, c): d":           {2, 1, 0},
		"match a:\n  case (b): d":              {1, 1, 0},
		"match a:\n  case b,: d":               {2, 1, 0},
		"match a:\n  case 1 | _: d":            {1, 1, 0},
		"match a:\n  case B(): d":              {2, 1, 0},
		"match a:\n  case b.c: d":              {2, 1, 0},
		"b = c if a else d":                    {2, 0, 0},
		"[b for b in a]":                       {1, 0, 0},
		"[b for b in a if c if d]":             {3, 0, 0},
		"a and b":                              {2, 0, 1},
		"a and (b or not c)":                   {3, 0, 2},
		"a and b(c or d)":                      {3, 0, 2},
		"a and b(lambda: c or d)":              {3, 0, 1},
		"a and (b if c or d else e)":           {4, 0, 1},
		"a and any(b or c for b in a)":         {3, 0, 1},
		"f'{a and b}' + f'{c}'":                {2, 0, 1},
		"'if a and b' # if a and b":            {1, 0, 0},
		"class B:\n  if a: b":                  {2, 1, 0},
		"@b(c and d)\ndef g(): return a and b": {1, 0, 0},
	} {
		f := measureCode(t, indent(body)).Functions[0]
		if f.Values[format.Complexity] != want.complexity || f.Values[format.Nesting] != want.nesting || f.Values[format.Conditional] != want.conditional {
			t.Errorf("%s: got %v, want %v", body, f.Values, want)
		}
	}
}

func TestLength(t *testing.T) {
	for code, want := range map[string]int{
		"def f(): pass": 1,
		"def f(): ...":  1,
		"def f(a,\n  b\n):\n  a\n\n  # b\n  c # d\n":             2,
		"def f():\n  '''Text.\n\n  More.'''\n  a":                1,
		"def f():\n  'a' \"b\"\n  a":                             1,
		"def f():\n  'Text.'":                                    0,
		"def f():\n  ('a' # b\n  )\n  c":                         1,
		"def f():\n  ('a',)":                                     1,
		"def f():\n  f'text {a}'":                                1,
		"def f():\n  a\n  'text'":                                2,
		"def f():\n  a = '''b\n\n  c'''":                         3,
		"def f():\n  a = [\n    1, # b\n    # c\n  ]":            3,
		"def f():\n  @a\n  def g():\n    'Text.'\n    b\n":       3,
		"def f():\n  class A:\n    'Text.'\n    b = 1\n":         2,
		"def f():\n  return a \\\n    + b":                       2,
		"def f():\n  if a:\n    b\n  # c\n# d\ng()\n":            2,
		"def f():\r\n  a\r\n\r\n  b\r\n":                         2,
		"def f(a='''b\nc'''):\n  d":                              1,
		"async def f():\n  async with a:\n    await b\n  return": 3,
	} {
		if got := measureCode(t, code).Functions[0].Values[format.Length]; got != want {
			t.Errorf("%s: got %d, want %d", code, got, want)
		}
	}
}

func TestFunctions(t *testing.T) {
	for code, want := range map[string]string{
		"def f(a, b: int, *c: str, d=1, e: dict[str,\n  int] = {}, **g): pass": `f ["" "int" "str" "" "dict[str, int]" ""] 6`,
		"def f(a, /, b, *, c): pass":                                                                    `f ["" "" ""] 3`,
		"def f(self): pass":                                                                             `f [""] 1`,
		"class A:\n  def f(self, a): pass":                                                              `A.f [""] 1`,
		"class A:\n  def f(): pass":                                                                     `A.f [] 0`,
		"class A:\n  def f(*args): pass":                                                                `A.f [""] 1`,
		"class A:\n  def f(*, a): pass":                                                                 `A.f [""] 1`,
		"class A:\n  @staticmethod\n  def f(a): pass":                                                   `A.f [""] 1`,
		"class A:\n  @classmethod\n  def f(cls, a): pass":                                               `A.f [""] 1`,
		"class A:\n  if a:\n    def f(self, a): pass":                                                   `A.f [""] 1`,
		"class A:\n  @override\n  def f(self, a): pass":                                                 `A.f [""] <nil>`,
		"class A:\n  @typing.override # why\n  def f(self, a): pass":                                    `A.f [""] <nil>`,
		"@overload\ndef f(a: int): ...":                                                                 `f ["int"] <nil>`,
		"class A:\n  class B:\n    def f(self): pass":                                                   `A.B.f [] 0`,
		"def f(a):\n  def g(b): pass":                                                                   `f [""] 1, f.g [""] 1`,
		"class A:\n  def f(self):\n    def g(a): pass":                                                  `A.f [] 0, A.f.g [""] 1`,
		"def f[T: int = str](a: T) -> T: pass":                                                          `f ["T"] 1`,
		"def f(a: int, # b\n  c: d[ # e\n  str]): pass":                                                 `f ["int" "d[ str]"] 2`,
		"def f(a: Literal['b'] | None, c: t.Annotated[list[int], d(e)]): pass":                          `f ["Literal | None" "t.Annotated[list[int]]"] 2`,
		"def f(a: Annotated[Annotated[Literal[1], 2], 3], b: Annotated): pass":                          `f ["Annotated[Annotated[Literal]]" "Annotated"] 2`,
		"def f(a: \"Literal['b']\", c: 'Annotated[d, 1]', e: 'A[\\'b\\']', g: \"\"): pass":              `f ["\"Literal\"" "'Annotated[d]'" "'A[\\'b\\']'" "\"\""] 4`,
		"def f(a: (\"Literal['b', \" \"'c']\"), d: r\"Literal['e']\", g: \"\"\"Literal[1]\"\"\"): pass": `f ["(\"\" \"\")" "\"\"" "\"\"\"Literal\"\"\""] 3`,
		"def f(a: 'Literal[', b: 'x]Literal[1', c: 'Annotated[d, ('): pass":                             `f ["''" "''" "''"] 3`,
		"f = lambda a: a": "",
	} {
		var got []string
		for _, f := range measureCode(t, code).Functions {
			arguments := "<nil>"
			if n, ok := f.Values[format.Arguments]; ok {
				arguments = fmt.Sprint(n)
			}
			got = append(got, fmt.Sprintf("%s %q %s", f.Name, f.Parameters, arguments))
		}
		if strings.Join(got, ", ") != want {
			t.Errorf("%s: got %s, want %s", code, strings.Join(got, ", "), want)
		}
	}
}

func TestLines(t *testing.T) {
	for code, want := range map[string]string{
		"def f(): pass": "1 1:1 1",
		"\n# a\n# b\ndef f():\n  pass\n\n  # c\nd":                        "2 4:1 5",
		"# a\n@b\n# c\n@d(\n)\nasync def f(): pass":                       "1 6:1 6",
		"a # b\n# c\ndef f(): pass":                                       "2 3:1 3",
		"\uFEFFdef f(): pass":                                             "1 1:1 1",
		"\uFEFF# a\ndef f(): pass":                                        "1 2:1 2",
		"# a\n\ndef f(): pass":                                            "3 3:1 3",
		"class A:\n    # å\n    def f(self): pass":                        "2 3:5 3",
		"class A:\n    @b\n# further out\n    def f(self):\n        pass": "2 4:5 5",
	} {
		f := measureCode(t, code).Functions[0]
		if got := fmt.Sprintf("%d %d:%d %d", f.DocLine, f.FirstLine, f.Column, f.LastLine); got != want {
			t.Errorf("%s: got %s, want %s", code, got, want)
		}
	}
}

// The line to look at is that of the deepest block, and of the longest condition.
func TestLineToLookAt(t *testing.T) {
	report := measureCode(t, "def f():\n  if a:\n    if b:\n      for c in d:\n        while e:\n          pass\n  a or b\n  return (a and\n    b and c and d)\n")
	var got []string
	for _, p := range report.Problems {
		got = append(got, fmt.Sprintf("%s %d", p.Rule, p.Places[0].Line))
	}
	if want := "complexity 0, nesting 5, conditional 8"; strings.Join(got, ", ") != want {
		t.Errorf("got %s, want %s", strings.Join(got, ", "), want)
	}
}

const many = "def f(a, b, c, d, e): pass"

func TestAccepted(t *testing.T) {
	const accepted, open = "&{why false}", "<nil>"
	for code, want := range map[string]string{
		many:                                     open,
		"# pejla:accept arguments; why\n" + many: accepted,
		"#pejla:accept nesting, arguments; why\n" + many:                                 accepted,
		"# pejla:accept arguments; why\n@a\n@b.c(\n  1\n)\n" + many:                      accepted,
		"\uFEFF# pejla:accept arguments; why\n" + many:                                   accepted,
		"# pejla:accept arguments; why\n@a(b()).c('d')\n@a[0].b\n@(a or b)\n" + many:     accepted,
		"@a\n# pejla:accept arguments; why\n" + many:                                     accepted,
		"# pejla:accept arguments; why\nclass A:\n  x = 1\n\n  @staticmethod\n  " + many: accepted,
		"# pejla:accept arguments; why\ndef f(\n  a, b, c, d, e\n):\n  pass":             accepted,
		"# pejla:accept arguments\n" + many:                                              "&{ false}",
		"# pejla:accept arguments why\n" + many:                                          open,
		"# pejla:accept nesting; why\n" + many:                                           open,
		"# pejla:accept arguments; why\nx = 1\n" + many:                                  open,
		"# pejla:accept arguments; why\ndef g(): pass\n" + many:                          open,
		many + " # pejla:accept arguments; why":                                          open,
		"'''\n# pejla:accept arguments; why\n'''\n" + many:                               open,
		many + " # noqa: PLR0913":                                                        open,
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

// The comment is on line 1, and the copy goes from line 2 to the end.
func TestAcceptsCopies(t *testing.T) {
	for code, want := range map[string]bool{
		"def f():\n  a\n\n  b\n":                     true,
		"if a:\n  b\nelif c:\n  d\nelse:\n  e\n":     true,
		"try:\n  b\nexcept C:\n  d\nfinally:\n  e\n": true,
		"def f():\n  a\n" + strings.Repeat("b\n", 4): false,
	} {
		file := files.File{Name: "a.py", Code: []byte("# pejla:accept copy; twin\n" + code)}
		accepted, err := Language.AcceptsCopies(file, 10)
		if err != nil {
			t.Fatal(err)
		}
		if got := accepted(format.Copy, 2, 1+strings.Count(code, "\n")) != nil; got != want {
			t.Errorf("%s: got %v", code, got)
		}
	}
}

// Every limit, and the value just below it.
func TestLimits(t *testing.T) {
	code := func(rule string, n int) string {
		switch rule {
		case format.Complexity:
			return indent(strings.Repeat("if a: b\n", n-1))
		case format.Nesting:
			var b strings.Builder
			for i := range n {
				b.WriteString(strings.Repeat(" ", i) + "if a:\n")
			}
			return indent(b.String() + strings.Repeat(" ", n) + "b")
		case format.Arguments:
			return "def f(" + strings.Repeat("a, ", n-1) + "a): pass"
		case format.Length:
			return indent(strings.Repeat("a\n", n))
		case format.Conditional:
			return indent("a" + strings.Repeat(" and a", n))
		case format.FileLength:
			return strings.Repeat("a\n", n-1) + "a"
		}
		return ""
	}
	for _, l := range limits.Python {
		if p := measureCode(t, code(l.Rule, l.Value-1)).Problems; len(p) != 0 {
			t.Errorf("%s below the limit: %v", l.Rule, p)
		}
		p := measureCode(t, code(l.Rule, l.Value)).Problems
		if len(p) != 1 || p[0].Rule != l.Rule || p[0].Value != l.Value || p[0].Limit != l.Value || p[0].Linter != "pejla" {
			t.Errorf("%s at the limit: %v", l.Rule, p)
		}
	}
}

// Only a comment above all code is about the file. The text that describes the file is code here.
func TestFileLength(t *testing.T) {
	const comment = "# pejla:accept file-length; why\n"
	lines := strings.Repeat("a\n", 600)
	for code, want := range map[string]string{
		lines:                          "600 <nil>",
		"\n# b\n" + lines + "\n":       "603 <nil>",
		"#!/bin/a\n" + comment + lines: "602 &{why false}",
		"\uFEFF" + comment + lines:     "601 &{why false}",
		"'b'\n" + comment + lines:      "602 <nil>",
	} {
		p := measureCode(t, code).Problems[0]
		at := p.Places[0]
		if got := fmt.Sprint(p.Value, " ", at.Accepted); got != want || at.Function != nil || at.FirstLine != 1 || at.LastLine != p.Value {
			t.Errorf("got %s %+v, want %s", got, at, want)
		}
	}
}

// None of these may look healthy. tree-sitter alone reads many of them without an error. The other file is still measured.
func TestBroken(t *testing.T) {
	for code, want := range map[string]string{
		"def f(:\n  pass":             "a.py: 1:",
		"def f():\npass":              "2: expected an indented block",
		"def f():":                    "1: expected an indented block",
		"def f():\n  a\n    b":        "3: the indentation",
		"def f():\n    a\n  b":        "3: the indentation",
		"  a":                         "1: the indentation",
		"if a:\n        b\n\tc":       "3: the indentation", // the same with tabs of 8, but not with others
		"if a:\n  if b:\n    c\n   d": "4: the indentation",
		"a = (1":                      "1:5: ( is never closed",
		"a = (1]":                     "1:7: ] closes nothing",
		"a)":                          "1:2: ) closes nothing",
		"a =\nb":                      "2: the line before is not finished",
		"a =":                         "1: the line is not finished",
		"a = 'b":                      "never ends",
		"a = '''b":                    "never ends",
		"a = f'{b'":                   "never ends",
		"try:\n  a\nb":                "1:1: a try without except",
		"print 'a'":                   "1:1: this is Python 2",
		"exec 'a' in b":               "1:1: this is Python 2",
		"def f((a, b)): pass":         "1:7: this is Python 2",
		"raise A, 'b'":                "1:7: this is Python 2",
		"ur'a'":                       "1:1: this is Python 2",
		"a = 1 <> 2":                  "this is Python 2",
		"a = 10L":                     "1:5: this is Python 2",
		"a = 0777":                    "1:5: this is Python 2",
		"a = `b`":                     "1:5: this is Python 2",
		"a =\u00a01":                  "is not a space",
		"x: a: b":                     "1:4: a type can't have a colon",
		"[*]":                         "a.py: 1:",
		"[a, *]":                      "a.py: 1:",
		"a[*]":                        "a.py: 1:",
		"a[**b]":                      "a.py: 1:",
		"[**a for a in b]":            "a.py: 1:",
		"(**a for a in b)":            "a.py: 1:",
		"[a, *b for a in b]":          "a.py: 1:",
		"(+)":                         "a.py: 1:",
		"def f[T=](): pass":           "1:8: nothing after the =",
		"def f[T=, S](): pass":        "1:8: nothing after the =",
		"def f[T=$x](): pass":         "a.py: 1:",
		"x = lazy import a":           "a.py: 1:",
		"a \\\n\n  b":                 "3: the indentation",
		"if a:\n  \\\n    b\n    c":   "4: the indentation", // that of b is 2
		"\uFEFF= # x":                 "1: the line is not finished",
		"\uFEFF: f(a):\n  match not a:\n    case _: b": "a.py: 1:1",
		"a ? b":                         "a.py: 1:",
		"a = 1\rb = 2":                  "carriage return",
		"# coding: latin-1\na = '\xe5'": "not UTF-8",
		"a = 1\n\x00":                   "a.py: ",
		"<<<<<<< HEAD\na = 1\n=======\n>>>>>>> b": "a.py: ",
	} {
		all := []files.File{{Name: "a.py", Code: []byte(code)}, {Name: "b.py", Code: []byte("def g(): pass\r\n")}}
		report, broken, err := Language.Measure(t.Context(), all, nil)
		if err != nil {
			t.Fatal(err)
		}
		if broken["a.py"] == nil || !strings.Contains(broken["a.py"].Error(), want) {
			t.Errorf("%q: got %v, want %s", code, broken["a.py"], want)
		}
		if len(report.Functions) != 1 || report.Functions[0].File != "b.py" || len(broken) != 1 {
			t.Errorf("%q: %v %v", code, report.Functions, broken)
		}
	}
}

// Valid code that looks a bit like what we change before tree-sitter reads it, or like what we reject.
func TestValid(t *testing.T) {
	for _, code := range []string{
		"", "\n", "# a", "\uFEFFa = 1", "\\\n", "a = 1;", "if a: pass; b",
		"\f\ndef f():\n  a\n\f\ndef g(): b",
		"if a:\n\tb\nelse:\n    c",
		"if a:\n  b\n # c\n  d\n   # e\nf",
		"if a:\n  b\\\n.c\n  d",
		"a[\nb:\nc]",
		"f(a,\nb=c)",
		"x = {'a':\n1}",
		"from a import lazy\nfrom b import c",
		"lazy = 1\nimport a",
		"a = (b -\n  case + c)", "a = case + b", "a = -1.+2", "a = 1e+5", "a(+b, c=+d)",
		"def f(*args, **kwargs): return [*args, a], {**kwargs, 'a': 1}, (*args, b)",
		"print >>a, b", "print(a)", "print", "exec(a)",
		"a[*b] = c[1:2, ::3]",
		"def f[T](a=[b for b in c]): pass",
		"from lazy import x", "from a.lazy import b", "raise a.lazy from b", "a; lazy import b", "if a: lazy import b",
		"x = 1 \\\n\ny = 2", "\\\nx = 1",
		"match(a)\nmatch[a] = 1\nmatch[a]: int", "a = 0777. + 0777e1",
	} {
		measureCode(t, code)
	}
}

func TestNoFiles(t *testing.T) {
	if report, _, err := Language.Measure(t.Context(), nil, nil); err != nil || len(report.Linters) > 0 {
		t.Errorf("%v %v", report, err)
	}
	if got := measureCode(t, "").Linters; len(got) != 1 || got[0].Name != "tree-sitter-python" || got[0].Version == "" {
		t.Errorf("got %v", got)
	}
}

// A generated expression must not take all of the stack or time.
func TestLongExpression(t *testing.T) {
	f := measureCode(t, indent("a"+strings.Repeat(" and a", 5000))).Functions[0]
	if f.Values[format.Conditional] != 5000 {
		t.Errorf("got %v", f.Values)
	}
	for _, long := range []string{strings.Repeat("a\n", 20000), "a" + strings.Repeat(" \\\n + a", 20000), `f"{` + strings.Repeat(`a + "b" + `, 10000) + `a}"`} {
		measureCode(t, indent(long))
	}
	f = measureCode(t, indent("a = "+strings.Repeat("[", 1000)+strings.Repeat("]", 1000))).Functions[0]
	if f.Values[format.Length] != 1 {
		t.Errorf("got %v", f.Values)
	}
}

// A comment on a function inside another one says nothing about the outer one, also when that is mostly the inner one.
func TestSimilarAccepted(t *testing.T) {
	file := files.File{Name: "a.py", Code: []byte("def f():\n    # pejla:accept similar; twin\n    def g():\n" + strings.Repeat("        a\n", 20) + "    return g\n")}
	accepted, err := Language.AcceptsCopies(file, 10)
	if err != nil {
		t.Fatal(err)
	}
	if outer, inner := accepted(format.Similar, 1, 24), accepted(format.Similar, 3, 23); outer != nil || inner == nil || inner.Reason != "twin" {
		t.Errorf("outer %v, inner %v", outer, inner)
	}
}
