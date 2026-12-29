package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/format"
)

// These tests build pejla and run it as a user would, in a new repo with the code in testdata. pejla, golangci-lint and
// go build ./... all skip testdata, so the bad code there gives no warnings in this repo.

var binary string

func TestMain(m *testing.M) {
	os.Exit(buildAndTest(m))
}

func buildAndTest(m *testing.M) int {
	dir, err := os.MkdirTemp("", "pejla")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir) //nolint:errcheck // only a temporary folder
	binary = filepath.Join(dir, "pejla")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		panic(fmt.Sprintf("go build: %v\n%s", err, out))
	}
	return m.Run()
}

// execute runs the real binary in the current folder.
func execute(t *testing.T, args ...string) (exit int, stdout, stderr string) {
	t.Helper()
	cmd := exec.Command(binary, args...)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	var failed *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &failed) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), out.String(), errs.String()
}

// reviewed runs pejla review --base main --fail, and checks the exit code and what is in the output. With an error there is only
// a report if it says that a file was not checked.
func reviewed(t *testing.T, exit int, want ...string) string {
	t.Helper()
	got, stdout, stderr := execute(t, "review", "--base", "main", "--fail")
	if got != exit {
		t.Errorf("exit %d, want %d", got, exit)
	}
	checkOutput(t, stdout+stderr, want...)
	if exit == exitError && (stdout != "") != strings.Contains(stdout, "NOT CHECKED") {
		t.Errorf("an error, but also a report:\n%s", stdout)
	}
	return stdout
}

// ran runs any command, and checks the exit code and what is in the output. An error must come without a report.
func ran(t *testing.T, args string, exit int, want ...string) string {
	t.Helper()
	got, stdout, stderr := execute(t, strings.Fields(args)...)
	if got != exit {
		t.Errorf("pejla %s: exit %d, want %d", args, got, exit)
	}
	checkOutput(t, stdout+stderr, want...)
	if exit == exitError && stdout != "" {
		t.Errorf("pejla %s: an error, but also a report:\n%s", args, stdout)
	}
	return stdout
}

func sample(t *testing.T, name string) string {
	t.Helper()
	code, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(code)
}

// differentLines gives calls that aren't copies of each other.
func differentLines(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "\tadd(%d)\n", i)
	}
	return b.String()
}

// The bad sample for each rule is exactly at the limit, and the good one is just below it.
func TestSamples(t *testing.T) {
	longFunction := func(lines int) string {
		return "package shop\n\nfunc seed(add func(int)) {\n" + differentLines(lines) + "}\n"
	}
	longFile := func(lines int) string { return "package shop\n" + strings.Repeat("// More.\n", lines-1) }

	for _, c := range []struct {
		rule, linter, function string
		limit                  int
		good, bad              string
	}{
		{format.Complexity, "revive", "shippingCost", 9, sample(t, "good/complexity.go"), sample(t, "bad/complexity.go")},
		{format.Nesting, "revive", "countSold", 4, sample(t, "good/nesting.go"), sample(t, "bad/nesting.go")},
		{format.Arguments, "revive", "label", 5, sample(t, "good/arguments.go"), sample(t, "bad/arguments.go")},
		{format.Conditional, "pejla", "freeShipping", 3, sample(t, "good/conditional.go"), sample(t, "bad/conditional.go")},
		{format.Length, "revive", "seed", 80, longFunction(79), longFunction(80)},
		{format.FileLength, "revive", "", 1000, longFile(999), longFile(1000)},
	} {
		t.Run(c.rule, func(t *testing.T) {
			inRepo(t)
			write(t, "shop.go", c.good)
			report := reportOf(t, exitOK)
			if len(report.Problems) > 0 {
				t.Errorf("the good sample has problems: %+v", report.Problems)
			}
			if c.function != "" { // a file has no value when it's healthy
				if len(report.Functions) != 1 || report.Functions[0].Values[c.rule] != c.limit-1 {
					t.Errorf("want one function just below the limit: %+v", report.Functions)
				}
			}

			write(t, "shop.go", c.bad)
			report = reportOf(t, exitProblems)
			if len(report.Problems) != 1 {
				t.Fatalf("want one problem in the bad sample: %+v", report.Problems)
			}
			p := report.Problems[0]
			got := fmt.Sprintln(p.Rule, p.Value, p.Limit, p.Linter, p.Places[0].File, p.Places[0].FunctionName())
			if want := fmt.Sprintln(c.rule, c.limit, c.limit, c.linter, "shop.go", c.function); got != want {
				t.Errorf("got %s, want %s", got, want)
			}
		})
	}
}

func reportOf(t *testing.T, exit int) format.Report {
	t.Helper()
	got, stdout, stderr := execute(t, "review", "--base", "main", "--fail", "--json")
	if got != exit {
		t.Errorf("exit %d, want %d: %s", got, exit, stderr)
	}
	var report format.Report
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatal(err)
	}
	return report
}

// A change to a file with an old problem, from the first edit until the problem is accepted or fixed.
func TestWorkOnOldCode(t *testing.T) {
	bad, good := sample(t, "bad/nesting.go"), sample(t, "good/nesting.go")
	const other = "\nfunc price(amount int) int { return amount * 2 }\n"
	inRepo(t)
	write(t, "shop.go", bad+other)
	git(t, "add", ".")
	git(t, "commit", "-qm", "old code")
	git(t, "checkout", "-qb", "work")
	if out := reviewed(t, exitOK); out != "Problems: 0. Functions touched: 0.\n" {
		t.Errorf("without changes: %s", out)
	}

	// Another function in the file: the old problem is not listed.
	otherChanged := strings.Replace(other, "* 2", "* 3", 1)
	write(t, "shop.go", bad+otherChanged)
	reviewed(t, exitOK, "Problems: 0. Functions touched: 1.")

	// The function itself, however small the change is. It's the same before and after git add and git commit.
	touched := strings.Replace(bad, "sold++", "sold += 1", 1)
	write(t, "shop.go", touched+otherChanged)
	const problem = "shop.go:3 countSold\n  nesting 4, should be below 4, see line 8\n\nProblems: 1. Functions touched: 2.\n"
	reviewed(t, exitProblems, problem)
	git(t, "add", ".")
	reviewed(t, exitProblems, problem)
	git(t, "commit", "-qm", "work")
	reviewed(t, exitProblems, problem)

	// What others do on main meanwhile is not a part of this change.
	git(t, "checkout", "-q", "main")
	write(t, "a.go", changed)
	git(t, "commit", "-qam", "not ours")
	git(t, "checkout", "-q", "work")
	reviewed(t, exitProblems, problem)

	write(t, "shop.go", strings.Replace(touched, "func", "//nolint:nestif // orders are small\nfunc", 1)+otherChanged)
	reviewed(t, exitOK, "Problems: 0. Functions touched: 2.", "Accepted problems not shown: 1.")
	if _, stdout, _ := execute(t, "review", "--base", "main", "--accepted"); !strings.Contains(stdout, `accepted: "orders are small"`) {
		t.Errorf("no reason in\n%s", stdout)
	}

	write(t, "shop.go", good+otherChanged)
	if out := reviewed(t, exitOK, "Problems: 0. Functions touched: 2."); strings.Contains(out, "Accepted") {
		t.Errorf("it is fixed and not accepted:\n%s", out)
	}
}

// Copying a function, and then accepting it or fixing it.
func TestCopiedCode(t *testing.T) {
	old, twin := sample(t, "bad/copy.go"), sample(t, "bad/copy_twin.go")
	inRepo(t)
	write(t, "shipping.go", old)
	git(t, "add", ".")
	git(t, "commit", "-qm", "old code")
	git(t, "checkout", "-qb", "work")

	write(t, "returns.go", twin)
	reviewed(t, exitProblems, "returns.go:3-19\nshipping.go:3-19\n  copy 17, should be below 10\n\nProblems: 1. Functions touched: 1.\n")
	const warning = "::warning file=returns.go,line=3,title=pejla::copy 17, should be below 10: the same as shipping.go:3-19\n"
	if _, stdout, _ := execute(t, "review", "--base", "main", "--github"); !strings.HasSuffix(stdout, warning) {
		t.Errorf("no warning in\n%s", stdout)
	}

	// Each copy is accepted where it is. One comment isn't enough.
	accept := func(code string) string {
		return strings.Replace(code, "func", "//pejla:accept copy; returns will change soon\nfunc", 1)
	}
	write(t, "returns.go", accept(twin))
	reviewed(t, exitProblems, "returns.go:4-20, accepted: \"returns will change soon\"\nshipping.go:3-19\n  copy 17")
	write(t, "shipping.go", accept(old))
	reviewed(t, exitOK, "Problems: 0.", "Accepted problems not shown: 1.")

	write(t, "shipping.go", old)
	write(t, "returns.go", "package shop\n\nfunc returns(orders []Order, home string) (int, error) { return shipping(orders, home) }\n")
	reviewed(t, exitOK, "Problems: 0.")
}

func TestSkippedFiles(t *testing.T) {
	bad := sample(t, "bad/arguments.go")
	inRepo(t)
	if err := os.MkdirAll("vendor/x", 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, "vendor/x/x.go", bad)
	write(t, "gen.go", "// Code generated by x. DO NOT EDIT.\n\n"+bad)
	if err := os.Symlink("gen.go", "link.go"); err != nil {
		t.Fatal(err)
	}
	reviewed(t, exitOK, "Problems: 0. Functions touched: 0.", "Files skipped: 1 generated, 2 excluded.")
	t.Chdir("vendor") // it's always about the whole repo
	reviewed(t, exitOK, "Files skipped: 1 generated, 2 excluded.")
}

func TestOutsideFunctions(t *testing.T) {
	inRepo(t)
	write(t, "b.go", "package a\n\nvar x = a && b && c && d\n")
	reviewed(t, exitProblems, "b.go:1\n  conditional 3, should be below 3, see line 3\n")
}

func TestVersions(t *testing.T) {
	gomod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	inRepo(t)
	write(t, "a.go", changed)
	report := reportOf(t, exitProblems)
	if len(report.Linters) != 2 || !strings.Contains(string(gomod), "mgechev/revive v"+report.Linters[0].Version+"\n") {
		t.Errorf("%+v is not what is in go.mod", report.Linters)
	}
}

// When pejla can't check everything, that is an error, and never a pass.
func TestCannotCheck(t *testing.T) {
	good, bad := sample(t, "good/arguments.go"), sample(t, "bad/arguments.go")
	for name, c := range map[string]struct {
		breakIt func(t *testing.T)
		want    string
	}{
		"one file of two doesn't parse": {func(t *testing.T) {
			write(t, "good.go", good)
			write(t, "broken.go", bad+"func {\n")
		}, "broken.go:6"},
		"merge conflict": {func(t *testing.T) {
			git(t, "checkout", "-qb", "work")
			write(t, "a.go", good)
			git(t, "commit", "-qam", "ours")
			git(t, "checkout", "-q", "main")
			write(t, "a.go", bad)
			git(t, "commit", "-qam", "theirs")
			git(t, "checkout", "-q", "work")
			if exec.Command("git", "merge", "main").Run() == nil {
				t.Fatal("no conflict")
			}
		}, "a.go:"},
		"changed file is not on disk": {func(t *testing.T) {
			git(t, "checkout", "-qb", "work")
			write(t, "a.go", good)
			git(t, "commit", "-qam", "work")
			git(t, "update-index", "--skip-worktree", "a.go")
			if err := os.Remove("a.go"); err != nil {
				t.Fatal(err)
			}
		}, "a.go is in git but not on disk"},
		"not enough history": {func(t *testing.T) {
			git(t, "checkout", "-qb", "work")
			git(t, "commit", "-q", "--allow-empty", "-m", "work")
			origin, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			git(t, "checkout", "-q", "main")
			git(t, "commit", "-q", "--allow-empty", "-m", "main")
			clone := t.TempDir()
			git(t, "clone", "-q", "--depth=1", "--no-single-branch", "--branch=work", "file://"+origin, clone)
			t.Chdir(clone)
			git(t, "branch", "main", "origin/main")
		}, "is the git history too short?"},
		"not a repo": {func(t *testing.T) { t.Chdir(t.TempDir()) }, "not a git repository"},
		"no git":     {func(t *testing.T) { t.Setenv("PATH", t.TempDir()) }, `"git": executable file not found`},
	} {
		t.Run(name, func(t *testing.T) {
			inRepo(t)
			c.breakIt(t)
			reviewed(t, exitError, c.want)
		})
	}
}

func TestCommandLine(t *testing.T) {
	inRepo(t)
	for _, c := range []struct {
		args string
		exit int
		want string
	}{
		{"", exitError, "needs either --base <ref> or --all"},
		{"what", exitError, `unknown command "what"`},
		{"report --help", exitOK, "Never code."},
		{"review --what", exitError, "not defined: -what"},
		{"--help", exitOK, "Exit code:"},
		{"review --help", exitOK, "Exit code:"},
	} {
		exit, stdout, stderr := execute(t, strings.Fields(c.args)...)
		if exit != c.exit || stdout != "" {
			t.Errorf("pejla %s: exit %d\n%s", c.args, exit, stdout)
		}
		if !strings.Contains(stderr, c.want) {
			t.Errorf("pejla %s: got\n%s", c.args, stderr)
		}
	}
}

// Bad, unreadable and copied code that .pejla.yml excludes makes no difference, in every command.
func TestExclude(t *testing.T) {
	good, bad, copied, twin := sample(t, "good/arguments.go"), sample(t, "bad/arguments.go"), sample(t, "bad/copy.go"), sample(t, "bad/copy_twin.go")
	inRepo(t)
	if err := os.MkdirAll("old/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, "a.go", good)
	write(t, "old/bad.go", bad)
	write(t, "old/deep/broken.go", "package a\nfunc {\n")
	write(t, "Broken.scala", "object A { val = 1 }\n")
	write(t, "shipping.go", copied)
	write(t, "old/returns.go", twin)
	reviewed(t, exitError, "old/bad.go:", "copy 17", "NOT CHECKED, or only partly, because of an error: old/deep/broken.go", "NOT CHECKED, or only partly, because of an error: Broken.scala")

	write(t, ".pejla.yml", "exclude:\n  - old/\n  - '*.scala'\n")
	const none, skipped = "Problems: 0.", "Files skipped: 0 generated, 4 excluded."
	reviewed(t, exitOK, none, skipped)
	ran(t, "review --all --fail", exitOK, none, skipped)

	// The report has the settings in the commit, and not those on disk.
	git(t, "add", ".")
	git(t, "commit", "-qm", "exclude")
	write(t, ".pejla.yml", "")
	report := ran(t, "report --dry-run", exitOK, `"problems": []`)
	if n := strings.Count(report, `"reason": "excluded"`); n != 4 {
		t.Errorf("the report has %d excluded files:\n%s", n, report)
	}
}

// Settings that pejla can't read are an error, and nothing is checked with only some of them.
func TestBadSettings(t *testing.T) {
	inRepo(t)
	write(t, ".pejla.yml", "exlude: [a.go]\n")
	git(t, "add", ".")
	git(t, "commit", "-qm", "misspelled")
	for _, args := range []string{"review --base main", "review --all", "report --dry-run"} {
		ran(t, args, exitError, ".pejla.yml: ", "exlude")
	}
	write(t, ".pejla.yml", "exclude: ['**']\n")
	ran(t, "review --all", exitError, "nothing was checked")
}

// The same as in the report, so that people can say which one they use.
func TestVersion(t *testing.T) {
	inRepo(t)
	version := strings.TrimPrefix(strings.TrimSpace(ran(t, "version", exitOK)), "pejla ")
	if version == "" || version == "unknown" {
		t.Errorf("got %q", version)
	}
	ran(t, "--version", exitOK, "pejla "+version+"\n")
	write(t, "a.go", "package a\n")
	ran(t, "review --all", exitOK, " and pejla "+version+".\n")
}
