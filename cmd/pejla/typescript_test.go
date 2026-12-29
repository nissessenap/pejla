package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const tsBefore = `import { a } from "./a";

export const Price = ({ orders }: Props) => <ul>{orders.map((o) => <li>{o.a && o.b && o.c && o.d}</li>)}</ul>;

// pejla:accept arguments; the callers have all of them
export function total(a: number, b: number, c: number, d: number, e: number) {
  return a + b + c + d + e;
}

class Shop {
  private open = (a: number, b: number, c: number, d: number, e: number) => a;
}
`

// tsRepo gives a repo with the file on main.
func tsRepo(t *testing.T) {
	t.Helper()
	inRepo(t)
	write(t, "shop.tsx", tsBefore)
	git(t, "add", ".")
	git(t, "commit", "-qm", "shop")
}

func TestTypeScriptAll(t *testing.T) {
	tsRepo(t)
	if err := os.MkdirAll("node_modules/x", 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join("node_modules", "x", "x.ts"), tsBefore)
	write(t, "api.ts", "// @generated\n"+tsBefore)
	exit, stdout, stderr := execute(t, "review", "--all", "--accepted")
	if exit != exitOK {
		t.Fatalf("exit %d: %s", exit, stderr)
	}
	for _, want := range []string{
		"shop.tsx:3 (no name, column 61)\n  conditional 3, should be below 3, see line 3\n",
		"shop.tsx:6 total\n  arguments 5, should be below 5, accepted: \"the callers have all of them\"\n",
		"shop.tsx:11 Shop.open\n  arguments 5, should be below 5\n",
		"Files skipped: 1 generated, 1 excluded.", "Measured with", "typescript 7.",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("no %q in\n%s", want, stdout)
		}
	}
}

// Only what the change touched, also when functions around it have no name.
func TestTypeScriptChange(t *testing.T) {
	tsRepo(t)
	change(t, "shop.tsx", "./a", "./b")
	reviewed(t, exitOK, "Functions touched: 0.")

	change(t, "shop.tsx", "=> a;", "=> b;")
	reviewed(t, exitProblems, "shop.tsx:11 Shop.open\n  arguments 5, should be below 5\n\nProblems: 1. Functions touched: 1.\n")

	change(t, "shop.tsx", "o.c", "o.d")
	reviewed(t, exitProblems, "shop.tsx:3 (no name, column 61)\n  conditional 3", "Problems: 2. Functions touched: 3.\n")
}

func TestTypeScriptNoLongerAccepted(t *testing.T) {
	tsRepo(t)
	change(t, "shop.tsx", "// pejla:accept arguments; the callers have all of them\n", "")
	reviewed(t, exitProblems, "shop.tsx:5 total\n  arguments 5")
}

// A copy in another kind of TypeScript file, where a regular expression, a template and JSX have what looks like comments.
func TestTypeScriptCopies(t *testing.T) {
	tsRepo(t)
	code := func(name string) string {
		return "export const " + name + " = 1;\n\nexport function links(text: string, all: string[]) {\n  const found = [];\n  // each\n  for (const part of text.split(/[/*\"]/)) {\n" +
			"    if (part.startsWith(`//${name(\"`\")}`)) {\n      found.push(part.slice(1, 2));\n    }\n  }\n  if (found.length === 0) {\n    return all;\n  }\n" +
			"  const longest = Math.max(...found.map((f) => f.length));\n  return [...found, ...all].filter((f) => f.length < longest);\n}\n"
	}
	write(t, "a.ts", code("a"))
	write(t, "b.scala", "object A { /* never ends\n")
	write(t, "broken.ts", "function f((a) {}\n")
	git(t, "add", ".")
	git(t, "commit", "-qm", "one")

	write(t, "b.mts", code("b"))
	const copies = "b.mts:3-16\na.ts:3-16\n  copy 14, should be below 10\n\nProblems: 1."
	reviewed(t, exitError, copies, "because of an error: broken.ts\n") // its functions could be like those in b.mts
	if err := os.Remove("broken.ts"); err != nil {
		t.Fatal(err)
	}
	reviewed(t, exitProblems, copies)

	write(t, "a.ts", strings.Replace(code("a"), "export function", "// pejla:accept copy; twins\nexport function", 1))
	write(t, "b.mts", strings.Replace(code("b"), "export function", "// pejla:accept copy; twins\nexport function", 1))
	reviewed(t, exitOK, "Accepted problems not shown: 1.")
}

// JSX that is copied to a place with another indentation, by someone on Windows. The text can have
// words and signs that mean something in code.
func TestTypeScriptCopiedJSX(t *testing.T) {
	tsRepo(t)
	code := func(indent string) string {
		text := "export const A = () => (\n<>\n"
		for i := range 15 {
			text += fmt.Sprintf("%s<p class={x%d}>\n%s  function of ) class\n%s  interface on two lines\n%s</p>\n", indent, i, indent, indent, indent)
		}
		return text + "</>\n);\n"
	}
	write(t, "a.tsx", code("  "))
	write(t, "b.tsx", strings.ReplaceAll(code("      "), "\n", "\r\n"))
	reviewed(t, exitProblems, "a.tsx:1-64\nb.tsx:1-64\n  copy 64")
}

func TestTypeScriptBrokenFile(t *testing.T) {
	tsRepo(t)
	change(t, "shop.tsx", "=> a;", "=> b;")
	write(t, "b.ts", "function f((a) {}\n")
	reviewed(t, exitError, "b.ts: 1: ", "shop.tsx:11 Shop.open", "because of an error: b.ts\n")
}
