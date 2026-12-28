package scala

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/syntax"
)

// These compare with Scalafix, which has a real Scala parser, and our rule for it in the folder scalafix. pejla itself
// doesn't use it. Scalafix must be on the PATH.

// listed is a function as the rule writes it. See scalafix/README.md.
type listed struct {
	Name       string         `json:"name"`
	Parameters []string       `json:"parameters"`
	DocLine    int            `json:"doc_line"`
	FirstLine  int            `json:"first_line"`
	Column     int            `json:"column"`
	LastLine   int            `json:"last_line"`
	Values     map[string]int `json:"values"`
	Lines      map[string]int `json:"lines"`
}

func needScalafix(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("scalafix"); err != nil {
		if os.Getenv("PEJLA_NEEDS_SCALAFIX") != "" {
			t.Fatal(err)
		}
		t.Skip("scalafix is not installed")
	}
}

// TestSameAsScalafix is for all the syntax that we could think of.
func TestSameAsScalafix(t *testing.T) {
	needScalafix(t)
	if onlyUs := compare(t, readAll(t, "testdata/same"), nil); onlyUs > 0 {
		t.Error("Scalafix must be able to read all of these")
	}
}

// TestSameAsScalafixInRepos is for real code: every folder in PEJLA_REPOS. known.txt has the files where they differ, with
// the functions, or "unreadable".
func TestSameAsScalafixInRepos(t *testing.T) {
	repos := os.Getenv("PEJLA_REPOS")
	if repos == "" && os.Getenv("PEJLA_NEEDS_SCALAFIX") != "" {
		t.Fatal("PEJLA_REPOS is not set")
	}
	if repos == "" {
		t.Skip("PEJLA_REPOS is not set")
	}
	needScalafix(t)
	known := map[string]string{}
	text, err := os.ReadFile("testdata/known.txt")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(text)) {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, reason, ok := strings.Cut(strings.TrimSpace(line), ": ")
		if !ok {
			t.Fatalf("no reason in known.txt: %s", line)
		}
		known[name], _, _ = strings.Cut(reason, ": ")
	}
	// If it's more, something is wrong with Scalafix.
	if onlyUs := compare(t, readAll(t, repos), known); onlyUs > 160 {
		t.Errorf("Scalafix can't read %d files that pejla can", onlyUs)
	}
}

func readAll(t *testing.T, dir string) []files.File {
	t.Helper()
	var all []files.File
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || filepath.Ext(path) != ".scala" {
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
		t.Fatalf("no Scala in %s", dir)
	}
	return all
}

// compare is an error for each file with a difference that isn't known, and for each known one without. It gives the number of files
// that Scalafix can't read and pejla can.
func compare(t *testing.T, all []files.File, known map[string]string) (onlyUs int) {
	t.Helper()
	theirs := scalafix(t, all)
	ours, code, broken := pejla(t, all)
	functions, neither := 0, 0
	for _, f := range all {
		if theirs[f.Name] == nil { // not Scala to Scalafix, so there is nothing to compare with
			if broken[f.Name] == nil {
				onlyUs++
			} else {
				neither++
			}
			continue
		}
		functions += len(theirs[f.Name])
		found, details := "", ""
		if err := broken[f.Name]; err != nil {
			found, details = "unreadable", err.Error()
		} else {
			found, details = differences(ours[f.Name], theirs[f.Name], code[f.Name])
		}
		if known[f.Name] != found {
			t.Errorf("%s: known is %q, but found %q: %s", f.Name, known[f.Name], found, details)
		}
		delete(known, f.Name)
	}
	for name := range known {
		t.Errorf("%s is in known.txt, but Scalafix can't read it, or it's not in the repos", name)
	}
	t.Logf("%d functions in %d files. %d other files only pejla could read, and %d neither.", functions, len(theirs), onlyUs, neither)
	return onlyUs
}

// pejla gives what we count in each file, and which lines have code.
func pejla(t *testing.T, all []files.File) (map[string][]listed, map[string]map[int]bool, map[string]error) {
	t.Helper()
	report, broken, err := Measure(t.Context(), all)
	if err != nil {
		t.Fatal(err)
	}
	ours := map[string][]listed{}
	for _, f := range report.Functions {
		ours[f.File] = append(ours[f.File], listed{f.Name, f.Parameters, f.DocLine, f.FirstLine, f.Column, f.LastLine, f.Values, map[string]int{}})
	}
	return ours, addLines(t, all, ours), broken
}

// addLines is for the lines to look at, which a report has only for problems. It gives the lines with code in each file.
func addLines(t *testing.T, all []files.File, ours map[string][]listed) map[string]map[int]bool {
	t.Helper()
	code := map[string]map[int]bool{}
	for _, file := range all {
		if ours[file.Name] == nil {
			continue
		}
		prepared, err := prepare(file.Code)
		if err != nil {
			t.Fatal(err)
		}
		root, err := syntax.Parse(language, file.Code, prepared)
		if err != nil {
			t.Fatal(err)
		}
		code[file.Name] = map[int]bool{}
		root.CodeLines(code[file.Name])
		for i, f := range functionsIn(root) {
			_, lines := f.measure()
			maps.DeleteFunc(lines, func(_ string, line int) bool { return line == 0 })
			ours[file.Name][i].Lines = lines
		}
	}
	return code
}

// alike takes away what we don't want to be the same: Scalafix ends a function without braces after the comments below it,
// and leaves out parentheses at the end of a type.
func alike(ours, theirs *listed, code map[int]bool) {
	for theirs.LastLine > ours.LastLine && !code[theirs.LastLine] {
		theirs.LastLine--
	}
	for _, types := range [][]string{ours.Parameters, theirs.Parameters} {
		for i := range types {
			types[i] = strings.NewReplacer("(", "", ")", "").Replace(types[i])
		}
	}
}

// differences gives the names of the functions that aren't the same, or nothing if all are, and what is not the same.
func differences(ours, theirs []listed, code map[int]bool) (found, details string) {
	order := func(a, b listed) int {
		return cmp.Or(cmp.Compare(a.FirstLine, b.FirstLine), cmp.Compare(a.Column, b.Column))
	}
	slices.SortFunc(ours, order)
	slices.SortFunc(theirs, order)
	if len(ours) != len(theirs) {
		return "another number", fmt.Sprintf("\n  pejla    %+v\n  Scalafix %+v", ours, theirs)
	}
	var names []string
	for i := range ours {
		alike(&ours[i], &theirs[i], code)
		if us, them := fmt.Sprintf("%+v", ours[i]), fmt.Sprintf("%+v", theirs[i]); us != them {
			names = append(names, ours[i].Name)
			details += "\n  pejla    " + us + "\n  Scalafix " + them
		}
	}
	return strings.Join(names, ", "), details
}

// scalafix gives the functions in the files that it can read, as Scala 3 or else 2.13. Most Scala 2 code is also valid Scala 3.
// The other way around, code without braces can be read as something else without an error.
func scalafix(t *testing.T, all []files.File) map[string][]listed {
	t.Helper()
	found := map[string][]listed{}
	for _, dialect := range []string{"3", "2.13"} {
		left := slices.DeleteFunc(slices.Clone(all), func(f files.File) bool { return found[f.Name] != nil })
		if len(left) > 0 {
			maps.Copy(found, runScalafix(t, dialect, left))
		}
	}
	return found
}

func runScalafix(t *testing.T, dialect string, all []files.File) map[string][]listed {
	t.Helper()
	rule, err := filepath.Abs("../../scalafix/src/main/scala/Pejla.scala")
	if err != nil {
		t.Fatal(err)
	}
	dir, list := t.TempDir(), filepath.Join(t.TempDir(), "list")
	for i, f := range all {
		if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(i)+".scala"), f.Code, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), "scalafix", "--syntactic", "--scala-version", dialect, "--charset", "UTF-8", "--rules", "file:"+rule, dir)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PEJLA_LIST="+list)
	out, err := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code&^(2|64) != 0 { // files that it can't read, and problems
		t.Fatalf("%v: %s", err, out)
	}
	return readList(t, list, all)
}

// readList gives the functions in each file that is in the list.
func readList(t *testing.T, list string, all []files.File) map[string][]listed {
	t.Helper()
	lines, err := os.ReadFile(list)
	if err != nil && !errors.Is(err, fs.ErrNotExist) { // it's missing if no file could be read
		t.Fatal(err)
	}
	found := map[string][]listed{}
	for line := range bytes.Lines(lines) {
		var file struct {
			File      string   `json:"file"`
			Functions []listed `json:"functions"`
		}
		if err := json.Unmarshal(line, &file); err != nil {
			t.Fatal(err)
		}
		i, err := strconv.Atoi(strings.TrimSuffix(filepath.Base(file.File), ".scala"))
		if err != nil {
			t.Fatal(err)
		}
		found[all[i].Name] = file.Functions
	}
	return found
}
