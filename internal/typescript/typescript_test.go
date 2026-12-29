package typescript

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/limits"
)

// These say how we count. That ESLint gets the same is tested in compare_test.go.

func measureFile(t *testing.T, name, code string) *format.Report {
	t.Helper()
	report, broken, err := Language.Measure(t.Context(), []files.File{{Name: name, Code: []byte(code)}}, nil)
	if err != nil || len(broken) > 0 {
		t.Fatalf("%v %v in %s", err, broken, code)
	}
	return report
}

func measureCode(t *testing.T, code string) *format.Report {
	t.Helper()
	return measureFile(t, "a.tsx", code)
}

// Each has only the body of a function.
func TestCounts(t *testing.T) {
	for body, want := range map[string]struct{ complexity, nesting, conditional int }{
		"a":                                    {1, 0, 0},
		"if (a) b; else c":                     {2, 1, 0},
		"if (a) b; else if (c) d; else e":      {3, 1, 0},
		"if (a) b; else { if (c) d }":          {3, 2, 0},
		"if (a) if (b) c":                      {3, 2, 0},
		"while (a) b":                          {2, 1, 0},
		"do a; while (b)":                      {2, 1, 0},
		"for (;;) a":                           {2, 1, 0},
		"for (const a in b) c":                 {2, 1, 0},
		"for (const a of b) c":                 {2, 1, 0},
		"switch (a) { case 1: b; default: c }": {2, 1, 0},
		"switch (a) { case 1: case 2: b }":     {3, 1, 0},
		"try { a } catch { b }":                {2, 1, 0},
		"try { a } finally { b }":              {1, 1, 0},
		"a ? b : c":                            {2, 0, 0},
		"a ? b : c ? d : e":                    {3, 0, 0},
		"a && b":                               {2, 0, 1},
		"a && (b || c)":                        {3, 0, 2},
		"a && !(b || c)":                       {3, 0, 2},
		"a ?? b":                               {2, 0, 0},
		"(a && b) ?? (c && d)":                 {4, 0, 1},
		"a && f(b || c)":                       {3, 0, 2},
		"a && b.some((c) => c || d)":           {2, 0, 1},
		"a && (b || c ? d : e)":                {4, 0, 1},
		"a && b ? c && d : e":                  {4, 0, 1},
		"a && <b>{c && <d />}</b>":             {3, 0, 1},
		"<a b={c && d && e} />":                {3, 0, 2},
		"`${a && b && c}`":                     {3, 0, 2},
		"a ||= b":                              {2, 0, 0},
		"a &&= b":                              {2, 0, 0},
		"a ??= b":                              {2, 0, 0},
		"a?.b":                                 {2, 0, 0},
		"a?.b.c?.[d]?.()":                      {4, 0, 0},
		"const { a = 1, b: [c = 2] } = d":      {3, 0, 0},
		"[a = 1] = b":                          {2, 0, 0},
		"({ a = 1, b: c = 2 } = d)":            {3, 0, 0},
		"for ([a = 1] of b) c":                 {3, 1, 0},
		"a = [b = 1]":                          {1, 0, 0},
		"a = { b: (c = 1) }":                   {1, 0, 0},
		"const a = (b: C extends D ? E : F) => 1":                   {1, 0, 0},
		"class A { b = c && d; static { if (e) f } }":               {1, 0, 0},
		"class A { [b && c]() { if (d) e } }":                       {2, 0, 1},
		"class A { @b(c && d) e() { if (f) g } }":                   {2, 0, 1},
		"const a = { b() { if (c) d }, get e() { return f && g } }": {1, 0, 0},
		"if (a) { b(() => { if (c) d }) }":                          {2, 1, 0},
		"/* if (a && b) */ c":                                       {1, 0, 0},
		"\"if (a && b)\"":                                           {1, 0, 0},
		"/if (a && b)/.test(c)":                                     {1, 0, 0},
	} {
		f := measureCode(t, "function f() { "+body+" }").Functions[0]
		if f.Values[format.Complexity] != want.complexity || f.Values[format.Nesting] != want.nesting || f.Values[format.Conditional] != want.conditional {
			t.Errorf("%s: got %v, want %v", body, f.Values, want)
		}
	}
}

func TestLength(t *testing.T) {
	for code, want := range map[string]int{
		"function f() {}":                             0,
		"function f() { a }":                          1,
		"function f() {\n  a\n\n  // b\n  c\n}":       2,
		"function f()\n{\n  a\n}":                     1,
		"const f = () => a":                           1,
		"const f = () => ({\n  a,\n  b,\n})":          4,
		"const f = () => (\n  a &&\n  b\n)":           2,
		"const f = () => {\n  a\n  /* b\n  */\n  c }": 2,
		"function f(a: number,\n  b: number) {\n a }": 1,
		"const f = () => `a\n\n  b`":                  3,
		"const f = () => `a\n\n  ${b(\n\nc)}\n\n`":    6,
		"const f = () => <a>\n\n  b\n\n  {c}\n</a>":   4,
	} {
		if got := measureCode(t, code).Functions[0].Values[format.Length]; got != want {
			t.Errorf("%s: got %d, want %d", code, got, want)
		}
	}
}

// It only holds the tests, as a class does with its methods.
func TestDescribe(t *testing.T) {
	for call, want := range map[string]bool{
		"describe('a', () => {})": false, "describe.only('a', function () {})": false, "describe.each([1])('a', () => {})": false,
		"test.describe('a', () => {})": false, "suite('a', () => {})": false, "context('a', () => {})": false,
		"it('a', () => {})": true, "context.run(() => {})": true, "f(describe, () => {})": true, "describe('a', b(() => {}))": true,
	} {
		if _, got := measureCode(t, call).Functions[0].Values[format.Length]; got != want {
			t.Errorf("%s: length is measured: %v", call, got)
		}
	}
}

// The name, the types of the parameters, and the number of arguments.
func TestFunctions(t *testing.T) {
	for code, want := range map[string]string{
		"function f(a: number, b?: Map<string, A>, ...c: B[]) {}":                          "f [number Map<string, A> B[]] 3",
		"function f(a, { b }, [c]: D) {}":                                                  "f [  D] 3",
		"function f(this: A, b: { c: D; // why\n e: F }) {}":                               "f [A { c: D; e: F }] 1",
		"function f(a: A): void\nfunction f(a: any) {}":                                    "f [any] 1",
		"declare function f(a: A): void":                                                   "",
		"interface A { b(): void; c: () => void }":                                         "",
		"abstract class A { abstract b(): void; c() {} }":                                  "A.c [] 0",
		"class A { constructor(private a: B) {} }":                                         "A.constructor [B] 1",
		"class A { get b() { return 1 } set b(c: D) {} }":                                  "A.b [] 0, A.b [D] 1",
		"class A { override b(c: D) {} }":                                                  "A.b [D] <nil>",
		"class A { #b() {} static 'c d'() {} [Symbol.iterator]() {} [e]() {} [f()]() {} }": "A.#b [] 0, A.c d [] 0, A.[Symbol.iterator] [] 0, A.[e] [] 0,  [] 0",
		"class A { b = () => 1 }":                                                          "A.b [] 0",
		"const f = () => 1":                                                                "f [] 0",
		"const f = (() => 1) as A satisfies B":                                             "f [] 0",
		"const f = function g() {}":                                                        "g [] 0",
		"const a = { b() {}, c: () => 1, d: { e() {} } }":                                  "a.b [] 0, a.c [] 0, a.d.e [] 0",
		"const a = class { b() {} }":                                                       "a.b [] 0",
		"exports.f = () => 1; a.b.g = () => 1":                                             "f [] 0, g [] 0",
		"a = b || (() => 1)":                                                               " [] 0",
		"a.map((b) => 1)":                                                                  " [] 1",
		"export default () => 1":                                                           " [] 0",
		"export default function () {}":                                                    " [] 0",
		"function f() { return () => { function g() {} } }":                                "f [] 0,  [] 0, f.g [] 0",
		"namespace A.B { export function f() {} }":                                         "A.B.f [] 0",
		"const f = memo(() => 1)":                                                          "f [] 0",
		"const f = memo(() => { const g = () => 1 }, (a, b) => a === b)":                   "f [] 0, f.g [] 0,  [ ] 2",
		"const f = React.memo(React.forwardRef<A, B>((a, b) => 1)) as C":                   "f [ ] 2",
		"const f = memo(function g() {})":                                                  "g [] 0",
		"const f = useCallback(async () => {}, [a])":                                       "f [] 0",
		"const f = memo(); memo(() => 1)":                                                  " [] 0",
		"const f = memo(g(() => 1)), h = a.memo(() => 1), i = a.map(() => 1)":              " [] 0,  [] 0,  [] 0",
		"const f = useMemo(() => () => 1, [])":                                             " [] 0,  [] 0",
		"export default memo(() => 1)":                                                     " [] 0",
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
			t.Errorf("%s: got %q, want %q", code, strings.Join(got, ", "), want)
		}
	}
}

// Where the function starts together with its comments, where itself does, and its last line.
func TestLines(t *testing.T) {
	for code, want := range map[string]string{
		"function f() {}":                                        "1 1:1 1",
		"\ufefffunction f() {}":                                  "1 1:1 1",
		"#!/usr/bin/env node\n// a\nfunction f() {}":             "1 3:1 3",
		"/** a\n */\nexport async function f() {\n} // b":        "1 3:1 4",
		"// a\n\nfunction f() {}":                                "3 3:1 3",
		"// a\nexport const f = async () => {\n}":                "1 2:18 3",
		"// a\nconst f =\n  () => 1":                             "1 3:3 3",
		"// a\nconst b = 1, f = () => 1":                         "1 2:18 2",
		"const å = '😀', f = () => 1":                             "1 1:21 1",
		"class A {\n  // a\n  @b()\n  // c\n  private f() {}\n}": "2 5:3 5",
		"class A {\n  // a\n  @b() private f = () => 1\n}":       "2 3:20 3",
		"a(\n  // b\n  () => 1,\n)":                              "2 3:3 3",
		"/* pejla\n */ const f = () => 1":                        "1 2:15 2",
	} {
		f := measureCode(t, code).Functions[0]
		if got := fmt.Sprintf("%d %d:%d %d", f.DocLine, f.FirstLine, f.Column, f.LastLine); got != want {
			t.Errorf("%q: got %s, want %s", code, got, want)
		}
	}
}

const many = "function f(a, b, c, d, e) {}"

func TestAccepted(t *testing.T) {
	const accepted, open = "&{why false}", "<nil>"
	for code, want := range map[string]string{
		many: open,
		"// pejla:accept arguments; why\n" + many:                                                                   accepted,
		"/** What it does. */\n// pejla:accept arguments; why\nexport " + many:                                      accepted,
		"// pejla:accept nesting, arguments; why\n" + many:                                                          accepted,
		"// pejla:accept nesting; why\n" + many:                                                                     open,
		"// pejla:accept arguments why\n" + many:                                                                    open,
		"// pejla:accept arguments; why\nfunction g() {}\n" + many:                                                  open,
		"// pejla:accept arguments; why\nfunction g()\n{\n}\n" + many:                                               open,
		"// pejla:accept arguments; why\nexport const f = (a, b, c, d, e) => {\n}":                                  accepted,
		"// pejla:accept arguments; why\nclass A {\n  f(a, b, c, d, e) {}\n}":                                       accepted,
		"// pejla:accept arguments; why\n@A({\n  b: `\nc`,\n})\nclass A {\n  f(a, b, c, d, e) {}\n}":                accepted,
		"// pejla:accept arguments; why\nif (a) {\n} else {\n  (a, b, c, d, e) => 1\n}":                             accepted,
		"g(\n  // pejla:accept arguments; why\n  (a, b, c, d, e) => 1,\n)":                                          accepted,
		"// pejla:accept arguments; why\nconst A = b<\n  C,\n  D\n>((a, b, c, d, e) => {\n})":                       accepted,
		"// pejla:accept arguments; why\nconst a = <p>\n  ({n}) First {n})\n  <b c={(a, b, c, d, e) => 1} />\n</p>": accepted,
		"// pejla:accept arguments; why\n@A()\n@B.c<D<E>>()\nclass F { f(a, b, c, d, e) {} }":                       accepted,
		many + " // pejla:accept arguments; why":                                                                    open,
		"const a = `\n// pejla:accept arguments; why\n`\n" + many:                                                   open,
		"const a = <a>\n// pejla:accept arguments; why\n</a>\n" + many:                                              open,
		"// eslint-disable-next-line max-params -- why\n" + many:                                                    open,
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
			return "function f() {" + strings.Repeat(" if (a) b;", n-1) + " }"
		case format.Nesting:
			return "function f() { " + strings.Repeat("if (a) { ", n) + strings.Repeat(" }", n+1)
		case format.Arguments:
			return "function f(" + strings.Repeat("a, ", n) + ") {}"
		case format.Length:
			return "function f() {\n" + strings.Repeat("a\n", n) + "}"
		case format.Conditional:
			return "function f() { a" + strings.Repeat(" && a", n) + " }"
		case format.FileLength:
			return strings.Repeat("a\n", n-1) + "a"
		}
		return ""
	}
	for _, l := range limits.TypeScript {
		if p := measureCode(t, code(l.Rule, l.Value-1)).Problems; len(p) != 0 {
			t.Errorf("%s below the limit: %v", l.Rule, p)
		}
		p := measureCode(t, code(l.Rule, l.Value)).Problems
		if len(p) != 1 || p[0].Rule != l.Rule || p[0].Value != l.Value || p[0].Limit != l.Value || p[0].Linter != "pejla" {
			t.Errorf("%s at the limit: %v", l.Rule, p)
		}
	}
}

// Only a comment above all code is about the file.
func TestFileLength(t *testing.T) {
	const comment = "// pejla:accept file-length; why\n"
	lines := strings.Repeat("a\n", 1000)
	for code, want := range map[string]string{
		lines:                                "1000 <nil>",
		"\n\n" + lines + "\n":                "1003 <nil>",
		comment + lines:                      "1001 &{why false}",
		"#!/bin/a\n// b\n" + comment + lines: "1003 &{why false}",
		"a\n" + comment + lines:              "1002 <nil>",
	} {
		p := measureCode(t, code).Problems[0]
		at := p.Places[0]
		if got := fmt.Sprint(p.Value, " ", at.Accepted); got != want || at.Function != nil || at.FirstLine != 1 || at.LastLine != p.Value {
			t.Errorf("got %s %+v, want %s", got, at, want)
		}
	}
}

// None of these may look healthy. The other file is still measured.
func TestBroken(t *testing.T) {
	for code, want := range map[string]string{
		"function f((a) {}":           "a.ts: 1: ",
		"function f() {\n":            "a.ts: ",
		"a\n/* never ends":            "a.ts: 2: ",
		"a\nconst b = 'never ends\n":  "a.ts: 2: ",
		"a\nconst b = `never ends\n":  "a.ts: ",
		"<<<<<<< HEAD\na\n=======\nb": "a.ts: 1: ",
		"const a = <b>c</b>":          "a.ts: 1: ", // only in .tsx
		"const a = 010":               "a.ts: 1: ", // and assert after an import, both gone since TypeScript 6
		"a\rb":                        "carriage return",
		"\x00\x01":                    "a.ts: ",
		"a\n\xff\xfe":                 "UTF-8",
	} {
		all := []files.File{{Name: "a.ts", Code: []byte(code)}, {Name: "b.ts", Code: []byte("const f = <T>(a) => <b>a\r\n")}}
		report, broken, err := Language.Measure(t.Context(), all, nil)
		if err != nil {
			t.Fatal(err)
		}
		if broken["a.ts"] == nil || !strings.Contains(broken["a.ts"].Error(), want) {
			t.Errorf("%q: got %v, want %s", code, broken["a.ts"], want)
		}
		if len(report.Functions) != 1 || report.Functions[0].File != "b.ts" || len(broken) != 1 {
			t.Errorf("%q: %v %v", code, report.Functions, broken)
		}
	}
}

func TestStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := Language.Measure(ctx, []files.File{{Name: "a.ts"}}, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestGenerated(t *testing.T) {
	for code, want := range map[string]bool{
		"/* @generated */\na":                                    true,
		"// @generated by protoc-gen-es v2\na":                   true,
		"/**\n * What it is.\n * @generated\n */\na":             true,
		"// Copyright\n\n/* eslint-disable */\n// @generated\na": true,
		"// Code generated by a. DO NOT EDIT.\na":                true,
		"":                           false,
		"a // @generated":            false,
		"a\n// @generated":           false,
		"// See @generated files\na": false, "\ufeff// @generated\na": true,
		"// @generatedish\na":                   false,
		"// @generated types come from b.ts\na": false,
		"// Generated code is in b.ts\na":       false,
		"const a = '// @generated'":             false,
	} {
		if got := Generated([]byte(code)); got != want {
			t.Errorf("%q: got %v", code, got)
		}
	}
	report := measureCode(t, "// @generated\n"+many)
	if len(report.Functions) != 0 || len(report.Skipped) != 1 || report.Skipped[0].Reason != format.Generated {
		t.Errorf("got %+v", report)
	}
}

// The bridge must use a release, and not what Microsoft is working on.
func TestVersion(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(Language.Version) {
		t.Errorf("%s is not a release", Language.Version)
	}
}

func TestExcluded(t *testing.T) {
	for name, want := range map[string]bool{"node_modules/a/b.ts": true, "a/node_modules/b.ts": true, "node_modules.ts": false, "src/a.ts": false} {
		if Excluded(name) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
}

// The format has no zero bytes, and a name must not stop the whole report.
func TestUnusualNames(t *testing.T) {
	functions := measureCode(t, "const a = { '\\0': () => 1, '\\ud800': () => 2, 'å b': (a: \"http://x\", b: /* c */ `//${C}`) => 3 }").Functions
	if got := []string{functions[0].Name, functions[1].Name, functions[2].Name}; got[0] != `a.\x00` || !utf8.ValidString(got[1]) || got[2] != "a.å b" {
		t.Errorf("got %q", got)
	}
	if got := functions[2].Parameters; !slices.Equal(got, []string{`"http://x"`, "`//${C}`"}) {
		t.Errorf("got %q", got)
	}
}

// Many functions on one line, as in minified code.
func TestLongLine(t *testing.T) {
	functions := measureCode(t, "const x = [ /* 😀 */ "+strings.Repeat("()=>{x()},", 20_000)+"]").Functions
	if got := functions[len(functions)-1].Column; got != 22+19_999*10 {
		t.Errorf("got %d", got)
	}
	if n := len(measureCode(t, "const a = 1"+strings.Repeat(", b = () => 1", 20_000)).Functions); n != 20_000 {
		t.Errorf("got %d", n)
	}
}

// Code that a program wrote must not take all of the stack or time.
func TestLongExpression(t *testing.T) {
	f := measureCode(t, "const f = () => a"+strings.Repeat(" && a", 5000)).Functions[0]
	if f.Values[format.Conditional] != 5000 {
		t.Errorf("got %v", f.Values)
	}
	if n := len(measureCode(t, strings.Repeat("a(() => ", 1000)+"b"+strings.Repeat(")", 1000)).Functions); n != 1000 {
		t.Errorf("got %d", n)
	}
}
