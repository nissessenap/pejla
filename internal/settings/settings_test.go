package settings

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/limits"
)

func TestExcludes(t *testing.T) {
	for _, c := range []struct{ pattern, yes, no string }{
		{"sample", "sample/a.go, sample/deep/a.go", "samples/a.go, x/sample/a.go, sample.go"},
		{"sample/", "sample/a.go", "samples/a.go"},
		{"sample/**", "sample/a.go, sample/deep/a.go", "a.go"},
		{"a/b.go", "a/b.go", "b.go, x/a/b.go, a/b.gox"},
		{"*.pb.go", "a.pb.go", "x/a.pb.go, a.go"},
		{"**/*.pb.go", "a.pb.go, x/y/a.pb.go", "a.go"},
		{"**/testdata", "testdata/a.scala, x/testdata/y/a.scala", "x/testdata.scala"},
		{"src/*/gen", "src/a/gen/a.go", "src/a/b/gen/a.go"},
		{"{a,b}/x", "a/x/a.go, b/x/a.go", "c/x/a.go"},
		{"å b", "å b/a.go", "a.go"},
	} {
		s, err := Parse([]byte("exclude: ['" + c.pattern + "']"))
		if err != nil {
			t.Errorf("%s: %v", c.pattern, err)
			continue
		}
		for name := range strings.SplitSeq(c.yes, ", ") {
			if !s.Excludes(name) {
				t.Errorf("%s doesn't exclude %s", c.pattern, name)
			}
		}
		for name := range strings.SplitSeq(c.no, ", ") {
			if s.Excludes(name) {
				t.Errorf("%s excludes %s", c.pattern, name)
			}
		}
	}
}

func TestParseNothing(t *testing.T) {
	for _, code := range []string{"", "# only a comment\n", "exclude:\n", "exclude: []\n", "---\n"} {
		if s, err := Parse([]byte(code)); err != nil || s.Excludes("a.go") {
			t.Errorf("%q: %+v %v", code, s, err)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for code, want := range map[string]string{
		"excludes: [a]":                   "excludes",
		"exclude: [a]\nexclude: [b]":      "exclude",
		"exclude: a: b":                   "",
		"exclude: {a: b}":                 "",
		"- a":                             "",
		"exclude:\n  - **/testdata":       "",
		"exclude: [a]\n---\nexclude: b":   "",
		"exclude: [a]\n---\nexclude: []":  "more than one YAML document",
		"exclude: ['']":                   "from the root",
		"exclude: [/a]":                   "from the root",
		"exclude: [./a]":                  "from the root",
		"exclude: [.]":                    "from the root",
		"exclude: [../a]":                 "from the root",
		"exclude: ['!a']":                 "can't start with !",
		"exclude: ['[a']":                 "not valid",
		"limits: {lenght: 100}":           "can't set the limit lenght: the rules with a limit are complexity, nesting, ",
		"limits: {cognitive: 15}":         "can't set the limit cognitive",
		"limits: {length: 0}":             "0 is not at least 1",
		"limits: {length: -1}":            "-1 is not at least 1",
		"limits: {length: }":              "0 is not at least 1",
		"limits: {length: off}":           "",
		"limits: {length: 80.5}":          "",
		"limits: {similar: 49}":           "49 is not a percentage from 50 to 100",
		"limits: {similar: 101}":          "101 is not a percentage",
		"limits: {length: 90, length: 9}": "length",
		"limits: [length]":                "",
	} {
		s, err := Parse([]byte(code))
		if err == nil {
			t.Errorf("%q: no error, but %+v", code, s)
			continue
		}
		if got := err.Error(); !strings.HasPrefix(got, File+": ") || !strings.Contains(got, want) {
			t.Errorf("%q: got %s", code, got)
		}
	}
}

func TestLimits(t *testing.T) {
	s, err := Parse([]byte("limits:\n  length: 100 # lines\n  similar: 100\n  arguments: 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := (limits.Changed{"length": 100, "similar": 100, "arguments": 1}); !maps.Equal(s.Limits, want) {
		t.Errorf("got %v, want %v", s.Limits, want)
	}
}

func TestRead(t *testing.T) {
	const exclude = "exclude: [a]"
	for name, c := range map[string]struct {
		prepare func() error
		want    string // the patterns, or the error
	}{
		"no file": {func() error { return nil }, "[]"},
		"a file":  {func() error { return os.WriteFile(File, []byte(exclude), 0o600) }, "[a]"},
		"a link": {func() error {
			return errors.Join(os.WriteFile("other", []byte(exclude), 0o600), os.Symlink("other", File))
		}, ".pejla.yml is not a regular file"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := c.prepare(); err != nil {
				t.Fatal(err)
			}
			if got := read(t); got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

// read gives the patterns in the current folder, or the error.
func read(t *testing.T) string {
	t.Helper()
	root, err := os.OpenRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	s, err := Read(root)
	if err != nil {
		return err.Error()
	}
	return fmt.Sprint(s.Exclude)
}
