package review

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// In all of these the function is the same, but its problem is no longer accepted.
func TestNoLongerAccepted(t *testing.T) {
	const f = "func f(a, b, c, d, e int) {}\n"
	const deep = "func() {\nfor {\nfor {\nfor {\nfor {\n}\n}\n}\n}\n}\n"
	for name, c := range map[string]struct {
		before, after     string
		touched, problems int
	}{
		"removed":                {"package a\n\n//nolint:revive\n" + f, "package a\n\n" + f, 1, 1},
		"blank line":             {"package a\n\n//nolint:revive\n" + f, "package a\n\n//nolint:revive\n\n" + f, 1, 1},
		"taken by another":       {"package a\n\n//nolint:revive\n" + f, "package a\n\n//nolint:revive\nfunc g() {}\n\n" + f, 2, 1},
		"after a changed one":    {"package a\n\nfunc g(a, b, c, d, e int) {}\n\n//nolint:revive\n" + f, "package a\n\nfunc g(a, b, c, d, e int) { _ = 1 }\n\n" + f, 2, 2},
		"above package":          {"//nolint\npackage a\n\n" + f, "package a\n\n" + f, 1, 1},
		"above package, renamed": {"//nolint\npackage a\n\n" + f, "package b\n\n" + f, 1, 1},
		"revive after code":      {"package a\n\nvar x int //revive:disable\n\n" + f, "package a\n\nvar x int\n\n" + f, 1, 1},
		"revive enabled":         {"package a\n//revive:disable\n\nvar x int\n\n" + f, "package a\n//revive:disable\n\n//revive:enable\nvar x int\n\n" + f, 1, 1},
		"above a group":          {"package a\n\n//nolint:nestif\nvar (\nx int\nv = " + deep + ")\n", "package a\n\nvar (\nx int\nv = " + deep + ")\n", 1, 1},
		"old one was broken":     {"package a\n//nolint\n\nfunc {\n\n" + f, "package a\n//nolint\n\n" + f, 1, 1},
		"func below its name":    {"package a\n\n//nolint:nestif\nvar v =\n" + deep, "package a\n\nvar w =\n" + deep, 1, 1},
		"still accepted":         {"//nolint\npackage a\n\n" + f, "//nolint // why\npackage a\n\n" + f, 0, 0},
		"never accepted":         {"package a\n//nolint\n\nvar x int\n\n" + f, "package a\n\nvar x int\n\n" + f, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			write(t, c.before)
			for _, args := range []string{"init -q -b main", "add .", "-c user.name=t -c user.email=t@example.com commit -qm base"} {
				if out, err := exec.Command("git", strings.Fields(args)...).CombinedOutput(); err != nil {
					t.Fatalf("git %s: %v\n%s", args, err, out)
				}
			}
			write(t, c.after)
			report, err := Run(t.Context(), ".", "main")
			if err != nil {
				t.Fatal(err)
			}
			if len(report.Functions) != c.touched || len(report.Problems) != c.problems {
				t.Errorf("%+v", report)
			}
		})
	}
}

func write(t *testing.T, code string) {
	t.Helper()
	if err := os.WriteFile("a.go", []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
}
