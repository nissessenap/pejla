package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/format"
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

func TestReview(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	write := func(name, code string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(code), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.go", before)
	for _, args := range []string{"init -q -b main", "add .", "-c user.name=t -c user.email=t@example.com commit -qm base"} {
		if out, err := exec.Command("git", strings.Fields(args)...).CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", args, err, out)
		}
	}
	pejla := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := run(t.Context(), append([]string{"review"}, args...), &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	if code, out, _ := pejla("--base", "main", "--fail"); code != exitOK || !strings.Contains(out, "Problems: 0. Go functions touched: 0.") {
		t.Errorf("no change: exit %d\n%s", code, out)
	}

	write("a.go", strings.ReplaceAll(before, "_ = 1", "_ = 2"))
	code, out, _ := pejla("--base", "main")
	want := `a.go:3 touched
  arguments 5, should be below 5

Problems: 1. Go functions touched: 2.
Accepted problems not shown: 1. List them with --accepted.
Accepted by a comment that doesn't name what it accepts, so it may be about something else: 1.
Measured with revive`
	if code != exitOK || !strings.HasPrefix(out, want) {
		t.Errorf("exit %d\n%s", code, out)
	}
	if code, _, _ := pejla("--base", "main", "--fail"); code != exitProblems {
		t.Errorf("--fail: exit %d", code)
	}
	if _, out, _ := pejla("--base", "main", "--accepted"); !strings.Contains(out, `arguments 5, should be below 5, accepted: "the interface needs it"`) {
		t.Errorf("--accepted:\n%s", out)
	}

	_, out, _ = pejla("--base", "main", "--json")
	var report format.Report
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if report.Format != 1 || len(report.Functions) != 2 || len(report.Problems) != 2 || report.Skipped == nil {
		t.Errorf("--json:\n%s", out)
	}

	// Only the accepted one is left, so it counts only when it's shown.
	write("a.go", before)
	write("b.go", "package a\n\n//nolint:revive\nfunc b(a, b, c, d, e int) {}\n")
	if code, _, _ := pejla("--base", "main", "--fail"); code != exitOK {
		t.Errorf("accepted: exit %d", code)
	}
	if code, _, _ := pejla("--base", "main", "--fail", "--accepted"); code != exitProblems {
		t.Errorf("--accepted --fail: exit %d", code)
	}

	write("b.go", "package a\nfunc {\n")
	for name, args := range map[string][]string{
		"broken file": {"--base", "main"}, "unknown base": {"--base", "nope"}, "no base": {}, "extra argument": {"--base", "main", "x"},
	} {
		if code, out, stderr := pejla(args...); code != exitError || out != "" || stderr == "" {
			t.Errorf("%s: exit %d, %q, %q", name, code, out, stderr)
		}
	}
}
