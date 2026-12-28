package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/gittest"
)

const before = `package a

func touched(a, b, c, d, e int) {
	_ = 1
}

func other(a, b, c, d, e int) {}

//nolint:revive // the interface needs it
func fine(a, b, c, d, e int) {
	_ = 1
}
`

const problemText = `a.go:3 touched
  arguments 5, should be below 5

Problems: 1. Functions touched: 2.
Accepted problems not shown: 1. List them with --accepted.
Accepted by a comment that doesn't name what it accepts, so it may be about something else: 1.
Measured with revive`

var changed = strings.ReplaceAll(before, "_ = 1", "_ = 2")

func TestReview(t *testing.T) {
	inRepo(t)
	const accepted = "package a\n\n//nolint:revive\nfunc b(a, b, c, d, e int) {}\n"

	for _, c := range []struct {
		name, a, b string // the files a.go and b.go
		args       string
		exit       int
		want       string // in the output, or in the error for exit code 2
	}{
		{"no change", before, "package a\n", "--base main --fail", exitOK, "Problems: 0. Functions touched: 0."},
		{"warn", changed, "package a\n", "--base main", exitOK, problemText},
		{"fail", changed, "package a\n", "--base main --fail", exitProblems, problemText},
		{"show accepted", changed, "package a\n", "--base main --accepted", exitOK, `below 5, accepted: "the interface needs it"`},
		{"only accepted", before, accepted, "--base main --fail", exitOK, "Problems: 0. Functions touched: 1."},
		{"count accepted", before, accepted, "--base main --fail --accepted", exitProblems, "Problems: 1."},
		{"broken file", before, "package a\nfunc {\n", "--base main", exitError, "b.go:2"},
		{"unknown base", before, "package a\n", "--base nope", exitError, `base "nope"`},
		{"no base", before, "package a\n", "", exitError, "needs either --base <ref> or --all"},
		{"empty base", before, "package a\n", "--base=", exitError, "--base is empty"},
		{"both", before, "package a\n", "--base main --all", exitError, "needs either --base <ref> or --all"},
		{"all, empty base", before, "package a\n", "--base= --all", exitError, "needs either --base <ref> or --all"},
		{"all, nothing changed", before, "package a\n", "--all", exitOK, "a.go:7 other\n  arguments 5, should be below 5\n\nProblems: 2. Functions: 3.\n"},
		{"all, fail", before, "package a\n", "--all --fail", exitProblems, "Problems: 2."},
		{"all, new file", "package a\n", accepted, "--all --fail --accepted", exitProblems, "Problems: 1. Functions: 1."},
		{"all, healthy", "package a\n", accepted, "--all --fail", exitOK, "Accepted problems not shown: 1."},
		{"all, broken file", before, "package a\nfunc {\n", "--all", exitError, "b.go:2"},
		{"extra argument", before, "package a\n", "--base main x", exitError, "no other arguments"},
	} {
		t.Run(c.name, func(t *testing.T) {
			write(t, "a.go", c.a)
			write(t, "b.go", c.b)
			exit, stdout, stderr := pejla(t, c.args)
			if exit != c.exit {
				t.Errorf("exit %d, want %d", exit, c.exit)
			}
			if !strings.Contains(stdout+stderr, c.want) {
				t.Errorf("got\n%s%s", stdout, stderr)
			}
			if broken := strings.Contains(c.name, "broken file"); exit == exitError && (stdout != "") != broken {
				t.Errorf("only an error about a file comes with a report:\n%s", stdout)
			}
		})
	}
}

// What is wrong in one file doesn't hide the problems in another, and is an error in every kind of output.
func TestBrokenFile(t *testing.T) {
	inRepo(t)
	t.Setenv(summaryEnv, "")
	write(t, "a.go", changed)
	write(t, "b.go", "package a\nfunc {\n")
	const problem, listed = "a.go:3 touched\n  arguments 5", "NOT CHECKED, or only partly, because of an error: b.go\n"
	for args, want := range map[string][]string{
		"--base main":          {problem, listed},
		"--base main --fail":   {problem, listed},
		"--all":                {problem, listed},
		"--base main --github": {problem, listed, "::warning file=a.go,line=3"},
		"--base main --json":   {`"function": "touched"`, "\"file\": \"b.go\",\n      \"reason\": \"broken\"\n"},
	} {
		t.Run(args, func(t *testing.T) {
			exit, stdout, stderr := pejla(t, args)
			checkOutput(t, stdout, want...)
			checkOutput(t, stderr, "could not check everything: b.go:2")
			if exit != exitError {
				t.Errorf("exit %d", exit)
			}
		})
	}
	write(t, "b.go", "package a\n")
	exit, stdout, _ := pejla(t, "--base main")
	if exit != exitOK || strings.Contains(stdout, "NOT CHECKED") {
		t.Errorf("after the fix: exit %d\n%s", exit, stdout)
	}
}

// checkOutput looks for each of the texts.
func checkOutput(t *testing.T, output string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(output, w) {
			t.Errorf("no %q in\n%s", w, output)
		}
	}
}

func TestEscape(t *testing.T) {
	if got := escape("a\n::error::\x1b[31m\u202e å.go"); got != `a\n::error::\x1b[31m\u202e å.go` {
		t.Error(got)
	}
}

func TestJSON(t *testing.T) {
	inRepo(t)
	write(t, "a.go", changed)
	_, stdout, _ := pejla(t, "--base main --json")
	var report format.Report
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatal(err)
	}
	if got := []int{report.Format, len(report.Functions), len(report.Problems)}; !slices.Equal(got, []int{format.Version, 2, 2}) {
		t.Errorf("format, functions, problems: %v\n%s", got, stdout)
	}
	if !strings.Contains(stdout, `"skipped": []`) {
		t.Error("an empty list is not written as []")
	}
}

// inRepo moves to a new repo with a.go in it.
func inRepo(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	gittest.Isolate(t)
	write(t, "a.go", before)
	git(t, "init", "-q", "-b", "main")
	git(t, "add", ".")
	git(t, "commit", "-qm", "base")
}

func git(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, name, code string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
}

func pejla(t *testing.T, args string) (exit int, stdout, stderr string) {
	t.Helper()
	var out, errs bytes.Buffer
	exit = run(t.Context(), append([]string{"review"}, strings.Fields(args)...), &out, &errs)
	return exit, out.String(), errs.String()
}
