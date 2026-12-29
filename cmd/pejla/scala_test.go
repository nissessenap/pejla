package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sampleApp gives a new repo with the Gradle project in scalafix/sample committed on main.
func sampleApp(t *testing.T) {
	t.Helper()
	app, err := filepath.Abs("../../scalafix/sample")
	if err != nil {
		t.Fatal(err)
	}
	inRepo(t)
	for _, name := range []string{"build.gradle", "settings.gradle", sampleFile} {
		code, err := fs.ReadFile(os.DirFS(app), name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		write(t, name, string(code))
	}
	git(t, "add", ".")
	git(t, "commit", "-qm", "sample app")
	git(t, "checkout", "-qb", "work")
}

const sampleFile = "src/main/scala/Sample.scala"

// change replaces some text in a file.
func change(t *testing.T, file, before, after string) {
	t.Helper()
	code, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(code), before) {
		t.Fatalf("no %q in %s", before, file)
	}
	write(t, file, strings.Replace(string(code), before, after, 1))
}

func TestScalaAll(t *testing.T) {
	sampleApp(t)
	write(t, "a.go", changed)
	exit, stdout, stderr := execute(t, "review", "--all", "--accepted")
	if exit != exitOK {
		t.Fatalf("exit %d: %s", exit, stderr)
	}
	got, rest, _ := strings.Cut(stdout, "\n\n")
	_, got, _ = strings.Cut(got, sampleFile) // the Go problems are first
	want := `:5 Sample.manyArguments
  arguments 5, should be below 5
FILE:7 Sample.deep
  nesting 4, should be below 4, see line 11
FILE:16 Sample.complex
  complexity 9, should be below 9
FILE:28 Sample.longCondition
  conditional 3, should be below 3, see line 28
FILE:31 Sample.accepted
  arguments 5, should be below 5, accepted: "the callers need all of them"
  conditional 3, should be below 3, see line 31
FILE:34 Sample.acceptedForScalafix
  arguments 5, should be below 5`
	if want = strings.ReplaceAll(want, "FILE", sampleFile); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	for _, w := range []string{"revive 1.", "tree-sitter-scala 0."} {
		if !strings.Contains(rest, w) {
			t.Errorf("no %q in %s", w, rest)
		}
	}
	if !strings.HasPrefix(stdout, "a.go:") {
		t.Errorf("no Go problems first in\n%s", stdout)
	}
}

// Only what the change touched, in both languages.
func TestScalaChange(t *testing.T) {
	sampleApp(t)
	reviewed(t, exitOK, "Functions touched: 0.")

	change(t, sampleFile, "= a + b + c + d + e", "= a + b + c + d - e")
	change(t, sampleFile, "if (a > b) a else b", "if (a < b) b else a")
	out := reviewed(t, exitProblems, sampleFile+":5 Sample.manyArguments\n  arguments 5, should be below 5\n\nProblems: 1. Functions touched: 2.\n")
	if !strings.Contains(out, "Not checked yet: the length of Scala files.") {
		t.Errorf("doesn't say what is left out:\n%s", out)
	}

	write(t, "a.go", changed)
	reviewed(t, exitProblems, "a.go:", sampleFile+":5 Sample.manyArguments")
}

// The comment above accepted two functions. The lines of the functions are the same when it's gone.
func TestScalaNoLongerAccepted(t *testing.T) {
	sampleApp(t)
	const f = "  def f(a: Int, b: Int, c: Int, d: Int, e: Int) = 1\n"
	const overload = "  def f(a: Int, b: Int, c: Int, d: Int, e: Long) = 1\n"
	write(t, "F.scala", "object F {\n  // pejla:accept arguments; old\n\n"+f+"\n"+overload+"}\n")
	git(t, "add", ".")
	git(t, "commit", "-qm", "accepted")
	git(t, "branch", "-f", "main")
	reviewed(t, exitOK, "Functions touched: 0.")

	change(t, "F.scala", "  // pejla:accept arguments; old\n\n", "\n")
	reviewed(t, exitProblems, "F.scala:3 F.f\n  arguments 5, should be below 5\n\nProblems: 1. Functions touched: 1.\n")
}

// No line of the functions and the copies changes, but only those in Same.scala were listed before.
func TestScalaNotListedBefore(t *testing.T) {
	sampleApp(t)
	const f = "\n  def f(a: Int, b: Int, c: Int, d: Int, e: Int) = 1\n\n"
	copied := func(line string) string {
		return "\n  def g = {\n" + strings.Repeat("    "+line+"\n", 12) + "  }\n"
	}
	for name, code := range map[string]string{
		"Accepted.scala": "object Old {\n  // pejla:accept arguments\n" + f + "}\n",
		"Broken.scala":   "object Broken {\n  val = 1\n" + f + "}\n",
		"Copy.scala":     "object Copy {\n  val = 1\n" + copied("println(1, 2, 3)") + "}\n",
		"Twin.scala":     "object Twin {\n" + copied("println(1, 2, 3)") + "}\n",
		"Same.scala":     "object Old {\n" + f + copied("save(a.b - c)") + "}\n",
		"Other.scala":    "object Other {\n" + copied("save(a.b - c)") + "}\n",
	} {
		write(t, name, code)
	}
	git(t, "add", ".")
	git(t, "commit", "-qm", "before")
	git(t, "branch", "-f", "main")

	change(t, "Accepted.scala", "Old {\n  // pejla:accept arguments\n", "New {\n")
	change(t, "Broken.scala", "val =", "val x =")
	change(t, "Copy.scala", "val =", "val x =")
	change(t, "Same.scala", "Old", "New")
	out := reviewed(t, exitProblems, "Accepted.scala:3 New.f\n  arguments 5", "Broken.scala:4 Broken.f\n  arguments 5", "\nCopy.scala:", "Problems: 3. Functions touched: 2.")
	if strings.Contains(out, "Same.scala") {
		t.Errorf("lists what only is in a renamed object:\n%s", out)
	}
}

// Code that is only valid in one of Scala 2 and 3, in the same review.
func TestScalaVersions(t *testing.T) {
	sampleApp(t)
	write(t, "Two.scala", "object Two {\n  def f(a: Int) { println(a) }\n  val g = 'symbol\n  def h = <a>{ 1 }</a>\n  def do_() = { do println(1) while (false) }\n}\n")
	write(t, "Three.scala", "object Three:\n  def f(a: Int) =\n    val b = a\n    if b > 1 then 1 else 2\n")
	write(t, "odd name\n::å.scala", "object A { def f = 1 }\n")
	reviewed(t, exitOK, "Problems: 0. Functions touched: 5.")
}

// One file that can't be read doesn't stop the review of the others, in either language.
func TestScalaBrokenFile(t *testing.T) {
	sampleApp(t)
	write(t, "a.go", changed)
	change(t, sampleFile, "= a + b + c + d + e", "= a + b + c + d - e")
	for name, c := range map[string]struct{ code, args string }{
		"a change": {"object B {\n  def f((a: Int) = 1\n}\n", "review --base main"},
		"all":      {"object B {\n  /* never ends\n}\n", "review --all"},
	} {
		t.Run(name, func(t *testing.T) {
			write(t, "B.scala", c.code)
			exit, stdout, stderr := execute(t, strings.Fields(c.args)...)
			if exit != exitError {
				t.Errorf("exit %d", exit)
			}
			checkOutput(t, stderr, "B.scala: ")
			checkOutput(t, stdout, "a.go:3 touched", sampleFile+":5 Sample.manyArguments\n  arguments 5", "because of an error: B.scala\n")
		})
	}
}

// The only file in the change is broken, so nothing was checked.
func TestScalaCannotCheck(t *testing.T) {
	sampleApp(t)
	change(t, sampleFile, "def deep(", "def deep((")
	reviewed(t, exitError, sampleFile+": 7:")
}

// A name in backticks can have any character, and must not change what a terminal shows.
func TestScalaNames(t *testing.T) {
	sampleApp(t)
	write(t, "Odd.scala", "object A {\n  // pejla:accept arguments; why\n  def g(a: Int, b: Int, c: Int, d: Int, e: Int) = 1\n"+
		"  def `f\x1b[31m`(a: Int, b: Int, c: Int, d: Int, e: Int) = 1\n}\n")
	reviewed(t, exitProblems, "Odd.scala:4 A.f\\x1b[31m\n  arguments 5, should be below 5\n\nProblems: 1.")
}

// Two copies that differ in their first line. Comments and a third file in Go make no difference.
func TestScalaCopies(t *testing.T) {
	sampleApp(t)
	code := func(name string) string {
		return "object " + name + " {\n\n  def total(prices: List[Int], member: Boolean): Int = {\n    var sum = 0\n    // each\n    for (price <- prices) {\n      sum += price\n    }\n" +
			"    if (member) {\n      sum -= sum / 10\n    }\n    val limit = Map(\"low\" -> 100, \"high\" -> 1000)\n    val fee = if (sum < limit(\"low\")) 49 else 0\n    println(s\"total ${sum + fee}\")\n    sum + fee\n  }\n\n  private def last" + name + " = 1\n}\n"
	}
	write(t, "A.scala", code("A"))
	write(t, "b.go", "package a\n\n/* never ends\n")
	git(t, "add", ".")
	git(t, "commit", "-qm", "one")
	git(t, "branch", "-f", "main")

	write(t, "B.scala", code("B"))
	reviewed(t, exitProblems, "B.scala:3-16\nA.scala:3-16\n  copy 14, should be below 10\n\nProblems: 1.")

	accepted := func(name string) string {
		return strings.Replace(code(name), "{\n\n", "{\n// pejla:accept copy; twins\n", 1)
	}
	write(t, "A.scala", accepted("A"))
	write(t, "B.scala", accepted("B"))
	reviewed(t, exitOK, "Accepted problems not shown: 1.")

	git(t, "add", ".")
	git(t, "commit", "-qm", "accepted")
	git(t, "branch", "-f", "main")
	write(t, "A.scala", code("A")) // no line of the copy has changed
	reviewed(t, exitProblems, "A.scala:3-16\nB.scala:3-16, accepted: \"twins\"\n  copy 14")
}
