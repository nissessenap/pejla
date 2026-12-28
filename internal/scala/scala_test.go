package scala

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/limits"
	rule "github.com/NissesSenap/pejla/scalafix"
)

// These use a script in place of Scalafix. The real one is in cmd/pejla/scala_test.go.

// fake puts a scalafix on the PATH that answers --version, and otherwise runs the script.
func fake(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	code := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 0.14.10; exit; fi\nfor code; do :; done\n" + script + "\n"
	if err := os.WriteFile(filepath.Join(dir, "scalafix"), []byte(code), 0o700); err != nil { //nolint:gosec // it must be possible to run it
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
}

const (
	healthy = `echo "{\"file\":\"$code/./0.scala\",\"functions\":[{\"name\":\"f\",\"first_line\":1,\"column\":1,\"last_line\":1,\"values\":{\"complexity\":1,\"arguments\":1}}]}" >> "$PEJLA_LIST"`
	many    = `echo "{\"file\":\"$code/./0.scala\",\"functions\":[{\"name\":\"f\",\"first_line\":1,\"column\":1,\"last_line\":1,\"values\":{\"complexity\":1,\"arguments\":5}}]}" >> "$PEJLA_LIST"`
	report  = `echo "$code/./0.scala:1:1: error: [Pejla.arguments] arguments 5"`
)

func measureOne() (string, error) {
	report, broken, err := Measure(context.Background(), []files.File{{Name: "a.scala"}})
	if err != nil {
		return "", err
	}
	if len(broken) > 0 {
		return "", broken["a.scala"]
	}
	return fmt.Sprintf("%d %d", len(report.Functions), len(report.Problems)), nil
}

func TestMeasure(t *testing.T) {
	for name, c := range map[string]struct{ script, want string }{
		"healthy":      {healthy, "1 0"},
		"problem":      {many + "\n" + report + "\nexit 64", "1 1"},
		"only Scala 2": {`case "$*" in *"--scala-version 3 "*) echo "$code/0.scala:3:4: error: what?"; exit 2;; esac` + "\n" + healthy, "1 0"},
	} {
		t.Run(name, func(t *testing.T) {
			fake(t, c.script)
			if got, err := measureOne(); err != nil || got != c.want {
				t.Errorf("got %s, %v", got, err)
			}
		})
	}
}

// None of these may look healthy, or as if someone accepted the problem.
func TestScalafixErrors(t *testing.T) {
	for name, c := range map[string]struct{ script, want string }{
		"fails":                       {`echo "out of memory" >&2; exit 1`, "out of memory"},
		"broken":                      {`echo "$code/0.scala:3:4: error: what?"; exit 2`, "a.scala: can't be read as Scala 3: 3:4: what?, and as Scala 2.13: 3:4: what?"},
		"fails after a problem":       {many + "\n" + report + "\nexit 65", "exit status 65"},
		"can't use the rule":          {"exit 4", "docs/guide.md"},
		"would download":              {`echo "mode $COURSIER_MODE"; exit 1`, "mode offline"},
		"says nothing":                {"", "said nothing about a.scala"},
		"problem in another format":   {many + "\necho \"0.scala: too many arguments\"; exit 64", "exit code 64"},
		"problem without a trace":     {many, "didn't report arguments 5, and no comment accepts it"},
		"problem without a value":     {healthy + "\n" + `echo "$code/0.scala:1:1: error: [Pejla.length] length 90"; exit 64`, "not in the list"},
		"problem, but exit code 0":    {many + "\n" + report, "exit code 0"},
		"broken, but exit code 0":     {`echo "$code/0.scala:3:4: error: what?"`, "exit code 0"},
		"parsed, and still an error":  {healthy + "\n" + `echo "$code/0.scala:3:4: error: what?"; exit 2`, "what?"},
		"another file":                {strings.Replace(healthy, "0.scala", "1.scala", 1), "unexpected file"},
		"a list that isn't JSON":      {`echo "a.scala:1:1: old" > "$PEJLA_LIST"`, "the list from the Scala rule"},
		"a function without a number": {strings.Replace(healthy, `\"complexity\":1,`, "", 1), "no values for f"},
	} {
		t.Run(name, func(t *testing.T) {
			fake(t, c.script)
			if got, err := measureOne(); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %s, %v", got, err)
			}
		})
	}
}

func TestOldNewline(t *testing.T) {
	fake(t, healthy)
	for code, bad := range map[string]bool{"a\r\nb\n": false, "a\rb": true, "a\r": true, "a\r\r\n": true} {
		_, broken, err := Measure(t.Context(), []files.File{{Name: "a.scala", Code: []byte(code)}})
		if err != nil || (broken["a.scala"] != nil) != bad {
			t.Errorf("%q: %v, %v", code, broken, err)
		}
	}
}

func TestFind(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := measureOne(); err == nil || !strings.Contains(err.Error(), "docs/guide.md") {
		t.Errorf("not installed: %v", err)
	}
	if report, _, err := Measure(t.Context(), nil); err != nil || len(report.Linters) > 0 {
		t.Errorf("without files it isn't needed: %v", err)
	}
}

func TestNoVersion(t *testing.T) {
	dir := t.TempDir()
	for _, script := range []string{"echo what", "exit 1", "echo 0.14.10; exit 1"} {
		if err := os.WriteFile(filepath.Join(dir, "scalafix"), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil { //nolint:gosec // as above
			t.Fatal(err)
		}
		t.Setenv("PATH", dir)
		if _, err := measureOne(); err == nil || !strings.Contains(err.Error(), "--version") {
			t.Errorf("%s: %v", script, err)
		}
	}
}

// A function on lines 5-9, with a problem that Scalafix didn't show.
func TestAccepted(t *testing.T) {
	const none = "<nil>"
	for _, c := range []struct {
		comments   []comment
		suppressed []string
		want       string
	}{
		{nil, nil, none},
		{[]comment{{5, 1, " scalafix:ok Pejla.nesting; why"}}, nil, "&{why false}"},
		{[]comment{{9, 1, " scalafix:ok Pejla.length, Pejla.nesting ; why "}}, nil, "&{why false}"},
		{[]comment{{5, 1, "scalafix:ok"}}, nil, "&{ true}"},
		{[]comment{{5, 1, " scalafix:ok; why"}}, nil, "&{why true}"},
		{[]comment{{5, 1, " scalafix:ok Pejla; why"}}, nil, "&{why true}"},
		{[]comment{{5, 1, " scalafix:ok Pejla.length; why"}, {5, 1, " scalafix:okay"}}, nil, none},
		{[]comment{{20, 1, " scalafix:ok Pejla.nesting; the class"}}, nil, "&{the class false}"},
		{[]comment{{1, 1, " scalafix:off Pejla.nesting; why"}}, nil, "&{why false}"},
		{[]comment{{1, 1, " scalafix:off Pejla.nesting; first"}, {2, 1, " scalafix:on Pejla.nesting"}, {3, 1, " scalafix:off; second"}}, nil, "&{second true}"},
		{[]comment{{1, 1, " scalafix:off Pejla.nesting"}, {2, 1, " scalafix:on"}}, nil, none},
		{[]comment{{1, 1, " scalafix:off Pejla.nesting; why"}, {2, 1, " scalafix:on Pejla.length"}, {7, 1, " scalafix:on"}}, nil, "&{why false}"},
		{[]comment{{6, 1, " scalafix:off Pejla.nesting; below"}}, nil, none},
		{[]comment{{1, 1, " scalafix:off Pejla.nesting; why"}, {5, 30, " scalafix:on Pejla.nesting"}}, nil, "&{why false}"},
		{[]comment{{1, 1, " scalafix:off Pejla.nesting; why"}, {5, 30, " scalafix:off Pejla.nesting; other"}}, nil, "&{why false}"},
		{nil, []string{"unused", "scalafix:Pejla.nesting"}, "&{ false}"},
		{nil, []string{"all"}, "&{ true}"},
		{nil, []string{"Pejla"}, "&{ true}"},
		{nil, []string{"unused", "(", "Pejla.length"}, none},
	} {
		r := &result{Comments: c.comments}
		got := fmt.Sprint(r.accepted(function{FirstLine: 5, Column: 3, LastLine: 9, Suppressed: c.suppressed}, "nesting"))
		if got != c.want {
			t.Errorf("%v %v: got %s, want %s", c.comments, c.suppressed, got, c.want)
		}
	}
}

// The rule has limits of its own, for those who run it without pejla.
func TestSameLimitsInRule(t *testing.T) {
	var defaults []string
	for _, l := range limits.Scala {
		defaults = append(defaults, fmt.Sprintf("%s: Int = %d", l.Rule, l.Value))
	}
	if want := "case class Limits(" + strings.Join(defaults, ", ") + ")"; !strings.Contains(string(rule.Rule), want) {
		t.Errorf("no %q in the rule", want)
	}
}
