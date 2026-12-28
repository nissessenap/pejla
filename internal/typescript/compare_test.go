package typescript

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/files"
)

// These compare with ESLint, on typescript-eslint's parser. pejla itself doesn't use them. They need Node, and
// npm ci in testdata/eslint.

// listed is a function as list.mjs writes it.
type listed struct {
	FirstLine int            `json:"first_line"`
	Column    int            `json:"column"`
	LastLine  int            `json:"last_line"`
	Values    map[string]int `json:"values"`
	Lines     map[string]int `json:"lines"`
}

// file is what is in one, or an error if it can't be read.
type file struct {
	File       string   `json:"file"`
	Functions  []listed `json:"functions"`
	FileLength int      `json:"fileLength"`
	Error      string   `json:"error"`
}

func needESLint(t *testing.T) {
	t.Helper()
	if _, err := os.Stat("testdata/eslint/node_modules"); err != nil {
		if os.Getenv("PEJLA_NEEDS_ESLINT") != "" {
			t.Fatal(err)
		}
		t.Skip("ESLint is not installed")
	}
}

// TestSameAsESLint is for all the syntax that we could think of.
func TestSameAsESLint(t *testing.T) {
	needESLint(t)
	compare(t, "testdata/same")
}

// TestSameAsESLintInRepos is for real code: every folder in PEJLA_REPOS, from get-repos.sh.
func TestSameAsESLintInRepos(t *testing.T) {
	repos := os.Getenv("PEJLA_REPOS")
	if repos == "" {
		if os.Getenv("PEJLA_NEEDS_ESLINT") != "" {
			t.Fatal("PEJLA_REPOS is not set")
		}
		t.Skip("PEJLA_REPOS is not set")
	}
	needESLint(t)
	compare(t, repos)
}

// compare is an error for each file with a difference.
func compare(t *testing.T, dir string) {
	t.Helper()
	all := readAll(t, dir)
	theirs := eslint(t, dir, all)
	functions, neither := 0, 0
	for _, f := range all {
		them, ok := theirs[f.Name]
		if !ok {
			t.Fatalf("ESLint says nothing about %s", f.Name)
		}
		us := pejla(f)
		functions += len(us.Functions)
		if us.Error != "" && them.Error != "" {
			neither++
		}
		if d := difference(us, them); d != "" {
			t.Errorf("%s: %s", f.Name, d)
		}
	}
	t.Logf("%d functions in %d files. %d of the files nobody could read.", functions, len(all), neither)
}

func readAll(t *testing.T, dir string) []files.File {
	t.Helper()
	var all []files.File
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || !slices.Contains(Suffixes, filepath.Ext(path)) {
			return err
		}
		code, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		all = append(all, files.File{Name: filepath.ToSlash(name), Code: code})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		t.Fatalf("no TypeScript in %s", dir)
	}
	return all
}

func pejla(f files.File) file {
	read, err := Language.Read(f)
	if err != nil {
		return file{Error: err.Error()}
	}
	got := file{FileLength: bytes.Count(f.Code, []byte("\n"))}
	if !bytes.HasSuffix(f.Code, []byte("\n")) {
		got.FileLength++
	}
	for _, f := range read.Functions {
		maps.DeleteFunc(f.Lines, func(_ string, line int) bool { return line == 0 })
		got.Functions = append(got.Functions, listed{f.FirstLine, f.Column, f.LastLine, f.Values, f.Lines})
	}
	return got
}

// difference gives nothing if they are the same.
func difference(us, them file) string {
	switch {
	case us.Error != "" && them.Error != "":
		return ""
	case us.Error != them.Error:
		return fmt.Sprintf("only one can read it. pejla: %q, ESLint: %q", us.Error, them.Error)
	case us.FileLength != them.FileLength:
		return fmt.Sprintf("lines: pejla %d, ESLint %d", us.FileLength, them.FileLength)
	case len(us.Functions) != len(them.Functions):
		return fmt.Sprintf("functions: pejla %d, ESLint %d", len(us.Functions), len(them.Functions))
	}
	for _, all := range [][]listed{us.Functions, them.Functions} {
		slices.SortFunc(all, func(a, b listed) int {
			return cmp.Or(cmp.Compare(a.FirstLine, b.FirstLine), cmp.Compare(a.Column, b.Column))
		})
	}
	details := ""
	for i := range us.Functions {
		if ours, theirs := fmt.Sprint(us.Functions[i]), fmt.Sprint(them.Functions[i]); ours != theirs {
			details += "\n  pejla  " + ours + "\n  ESLint " + theirs
		}
	}
	return details
}

func eslint(t *testing.T, dir string, all []files.File) map[string]file {
	t.Helper()
	dir, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names strings.Builder
	for _, f := range all {
		fmt.Fprintln(&names, filepath.Join(dir, f.Name))
	}
	cmd := exec.CommandContext(t.Context(), "node", "testdata/eslint/list.mjs")
	cmd.Stdin = strings.NewReader(names.String())
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]file{}
	lines := bufio.NewReader(bytes.NewReader(out))
	for {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			return found
		}
		var f file
		if err := json.Unmarshal(line, &f); err != nil {
			t.Fatal(err)
		}
		name, err := filepath.Rel(dir, f.File)
		if err != nil {
			t.Fatal(err)
		}
		found[filepath.ToSlash(name)] = f
	}
}
