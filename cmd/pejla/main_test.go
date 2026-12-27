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

Problems: 1. Go functions touched: 2.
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
		{"no change", before, "package a\n", "--base main --fail", exitOK, "Problems: 0. Go functions touched: 0."},
		{"warn", changed, "package a\n", "--base main", exitOK, problemText},
		{"fail", changed, "package a\n", "--base main --fail", exitProblems, problemText},
		{"show accepted", changed, "package a\n", "--base main --accepted", exitOK, `below 5, accepted: "the interface needs it"`},
		{"only accepted", before, accepted, "--base main --fail", exitOK, "Problems: 0. Go functions touched: 1."},
		{"count accepted", before, accepted, "--base main --fail --accepted", exitProblems, "Problems: 1."},
		{"broken file", before, "package a\nfunc {\n", "--base main", exitError, "b.go:2"},
		{"unknown base", before, "package a\n", "--base nope", exitError, `base "nope"`},
		{"no base", before, "package a\n", "", exitError, "needs either --base <ref> or --all"},
		{"empty base", before, "package a\n", "--base=", exitError, "--base is empty"},
		{"both", before, "package a\n", "--base main --all", exitError, "needs either --base <ref> or --all"},
		{"all, empty base", before, "package a\n", "--base= --all", exitError, "needs either --base <ref> or --all"},
		{"all, nothing changed", before, "package a\n", "--all", exitOK, "a.go:7 other\n  arguments 5, should be below 5\n\nProblems: 2. Go functions: 3.\n"},
		{"all, fail", before, "package a\n", "--all --fail", exitProblems, "Problems: 2."},
		{"all, new file", "package a\n", accepted, "--all --fail --accepted", exitProblems, "Problems: 1. Go functions: 1."},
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
			if exit == exitError && stdout != "" {
				t.Errorf("an error, but also a report:\n%s", stdout)
			}
		})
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
	if got := []int{report.Format, len(report.Functions), len(report.Problems)}; !slices.Equal(got, []int{1, 2, 2}) {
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
