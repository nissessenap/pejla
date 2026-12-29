package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/format"
)

// A repo changes some of the limits, and the others stay as they are.
func TestChangedLimits(t *testing.T) {
	inRepo(t)
	write(t, "a.go", "package a\n\nfunc five(a, b, c, d, e int) bool {\n\treturn a > 1 && b > 1 && c > 1 && d > 1\n}\n")
	write(t, "a.py", "def five(a, b, c, d, e):\n    return a and b and c and d\n")
	write(t, "a.scala", "object A {\n  def five(a: Int, b: Int, c: Int, d: Int, e: Int) = a > 1 && b > 1 && c > 1 && d > 1\n}\n")
	write(t, "a.ts", "function five(a: boolean, b: boolean, c: boolean, d: boolean, e: boolean) {\n  return a && b && c && d;\n}\n")
	const arguments, conditional = "arguments 5, should be below 5", "conditional 3, should be below 3"
	for _, c := range []struct {
		settings               string
		arguments, conditional int // how many problems
	}{
		{"exclude: []\n", 4, 4},
		{"limits:\n  arguments: 6\n", 0, 4},
		{"limits:\n  arguments: 6\n  conditional: 4\n", 0, 0},
	} {
		write(t, ".pejla.yml", c.settings)
		got := ran(t, "review --all", exitOK)
		if a, b := strings.Count(got, arguments), strings.Count(got, conditional); a != c.arguments || b != c.conditional {
			t.Errorf("%s: %d and %d problems, want %d and %d:\n%s", c.settings, a, b, c.arguments, c.conditional, got)
		}
	}
	write(t, ".pejla.yml", "limits:\n  length: 1\n")
	if got := ran(t, "review --all", exitOK, "length 1, should be below 1"); strings.Count(got, "length 1, ") < 4 {
		t.Errorf("not every language has the lower limit:\n%s", got)
	}
}

// The report has the limits in the commit, and not those on disk.
func TestLimitsInCommit(t *testing.T) {
	inRepo(t)
	write(t, "a.go", "package a\n\nfunc five(a, b, c, d, e int) bool { return a > 1 && b > 1 && c > 1 }\n")
	write(t, ".pejla.yml", "limits:\n  arguments: 6\n  conditional: 2\n")
	git(t, "add", ".")
	git(t, "commit", "-qm", "limits")
	write(t, ".pejla.yml", "")
	report := ran(t, "report --dry-run", exitOK, `"limit": 2`)
	if strings.Contains(report, `"limit": 5`) || !strings.Contains(sentLimits(t, report), "Go arguments 6 5") {
		t.Errorf("the report has the old limit:\n%s", report)
	}
}

// A new limit is not a reason to list a function that nobody touched, but --all does.
func TestLowerLimit(t *testing.T) {
	inRepo(t)
	write(t, "a.go", "package a\n\nfunc three(a, b, c int) {}\n\nfunc other() {}\n")
	git(t, "add", ".")
	git(t, "commit", "-qm", "before")
	git(t, "checkout", "-qb", "work")
	write(t, ".pejla.yml", "limits:\n  arguments: 3\n")
	write(t, "a.go", "package a\n\nfunc three(a, b, c int) {}\n\nfunc other() { _ = 1 }\n")
	reviewed(t, exitOK, "Problems: 0. Functions touched: 1.")
	ran(t, "review --all", exitOK, "arguments 3, should be below 3")
	write(t, "a.go", "package a\n\nfunc three(a, b, c int) { _ = 1 }\n\nfunc other() {}\n")
	reviewed(t, exitProblems, "arguments 3, should be below 3")
}

// With the limits for copies and similar functions, the same code is a problem or not.
func TestLimitForCopies(t *testing.T) {
	code, twin := sample(t, "bad/copy.go"), sample(t, "bad/copy_twin.go")
	inRepo(t)
	write(t, "a.go", "package a\n")
	write(t, "shipping.go", code)
	write(t, "returns.go", twin)
	for settings, want := range map[string]string{
		"":                                  "copy 17, should be below 10",
		"limits: {copy: 17}":                "copy 17, should be below 17",
		"limits: {copy: 18, similar: 75}":   "Problems: 0.",
		"limits: {copy: 11, similar: 100}":  "copy 17, should be below 11",
		"limits: {copy: 100, similar: 100}": "Problems: 0.",
	} {
		write(t, ".pejla.yml", settings)
		ran(t, "review --all", exitOK, want)
	}
	git(t, "checkout", "-qb", "work")
	write(t, ".pejla.yml", "limits: {copy: 11}")
	reviewed(t, exitProblems, "copy 17, should be below 11")
	write(t, ".pejla.yml", "limits: {copy: 18}")
	reviewed(t, exitOK, "Problems: 0.")
}

// sentLimits gives the language, rule, value and default of each.
func sentLimits(t *testing.T, report string) string {
	t.Helper()
	var document format.Document
	if err := json.Unmarshal([]byte(report), &document); err != nil {
		t.Fatal(err)
	}
	var sent []string
	for _, l := range document.Report.Limits {
		sent = append(sent, strings.TrimSpace(fmt.Sprintf("%s %s %d %d", l.Language, l.Rule, l.Value, l.Default)))
	}
	return strings.Join(sent, ", ")
}

// All limits are sent, but only for languages that the repo has files in. Copies have no language.
func TestSentLimits(t *testing.T) {
	inRepo(t)
	write(t, "a.go", "package a\n\nfunc a() {}\n")
	write(t, "a.py", "def a():\n    pass\n")
	write(t, ".pejla.yml", "limits: {length: 80, copy: 20, file-length: 500}")
	git(t, "add", ".")
	git(t, "commit", "-qm", "limits")
	want := "Go complexity 9 9, Go nesting 4 4, Go arguments 5 5, Go length 80 80, Go conditional 3 3, Go file-length 500 1000, " +
		"Python complexity 9 9, Python nesting 4 4, Python arguments 5 5, Python length 80 70, Python conditional 3 3, Python file-length 500 600, " +
		"copy 20 10, similar 75 75"
	if got := sentLimits(t, ran(t, "report --dry-run", exitOK)); got != want {
		t.Errorf("sent the limits %s", got)
	}
}

// What has no comment must be too short to be a copy, with the limit that the repo has.
func TestAcceptWithLimit(t *testing.T) {
	inRepo(t)
	one := "def one(a):\n" + strings.ReplaceAll(differentLines(12), "\t", "    ")
	two := "def two(a):\n" + strings.ReplaceAll(differentLines(6), "\t", "    a = a.")
	const comment = "# pejla:accept copy; x\n"
	write(t, "a.py", comment+one+two)
	write(t, "b.py", comment+one+two)
	ran(t, "review --all", exitOK, "Accepted problems not shown: 2.") // the other one is in a.go
	write(t, ".pejla.yml", "limits: {copy: 7}")
	ran(t, "review --all", exitOK, "copy 20, should be below 7")

	// It isn't new when the change is elsewhere in the file, as the old version has the same limit.
	write(t, "a.py", comment+one+two+"def other():\n    return 1\n")
	git(t, "add", ".")
	git(t, "commit", "-qm", "before")
	git(t, "checkout", "-qb", "work")
	write(t, "a.py", comment+one+two+"def other():\n    return 2\n")
	reviewed(t, exitOK, "Problems: 0. Functions touched: 1.")
}
