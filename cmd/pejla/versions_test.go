package main

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/format"
)

// testdata/versions has a folder for each language, with one file for each version that pejla supports. Its name is the version,
// and it has the syntax that is new since the one before. Above each function is what pejla should say about it:
//
//	// want name: arguments 2, complexity 3
//
// All values but 0 are there. The folder unreadable has code that pejla can't read.

var wanted = regexp.MustCompile(`(?m)^\s*(?://|#) want (.+)$`)

// versionFiles gives the files that match, relative to testdata.
func versionFiles(t *testing.T, pattern string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("testdata", "versions", pattern))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no files in %s", pattern)
	}
	for i, file := range files {
		files[i] = strings.TrimPrefix(file, "testdata"+string(filepath.Separator))
	}
	return files
}

func TestLanguageVersions(t *testing.T) {
	for _, file := range versionFiles(t, "*/*.*") {
		t.Run(file, func(t *testing.T) {
			code := sample(t, file)
			var want, got []string
			for _, match := range wanted.FindAllStringSubmatch(code, -1) {
				want = append(want, match[1])
			}
			if len(want) == 0 {
				t.Fatal("the file doesn't say what to expect")
			}
			inRepo(t)
			write(t, filepath.Base(file), code)
			for _, f := range reportOf(t, exitOK).Functions {
				got = append(got, valuesOf(f))
			}
			if !slices.Equal(got, want) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

// valuesOf gives a function as it's written in the files.
func valuesOf(f format.Function) string {
	var values []string
	for _, rule := range slices.Sorted(maps.Keys(f.Values)) {
		if f.Values[rule] != 0 {
			values = append(values, fmt.Sprint(rule, " ", f.Values[rule]))
		}
	}
	return f.Name + ": " + strings.Join(values, ", ")
}

// Code that pejla can't read is never a pass, and the other files are still checked. When a file here can be read, pejla has
// become better: move what is in it to the file for its version, and take it away from docs/languages.md.
func TestUnreadableSyntax(t *testing.T) {
	bad := sample(t, "bad/arguments.go")
	for _, file := range versionFiles(t, "*/unreadable/*") {
		t.Run(file, func(t *testing.T) {
			code := sample(t, file)
			inRepo(t)
			name := filepath.Base(file)
			write(t, name, code)
			write(t, "shop.go", bad)
			reviewed(t, exitError, "NOT CHECKED, or only partly, because of an error: "+name+"\n", "shop.go:")
		})
	}
}

var validIn = regexp.MustCompile(`^// Valid in Go ([\d.]+), but not in ([\d.]+)\.\n`)

// The first line of each file says which version its code is new in. compile-scala.sh and compile-python.sh do the same for theirs.
func TestGoVersionsAreNew(t *testing.T) {
	for _, file := range versionFiles(t, "go/*.go") {
		t.Run(file, func(t *testing.T) {
			code := sample(t, file)
			versions := validIn.FindStringSubmatch(code)
			if versions == nil {
				t.Fatal("the first line doesn't say which version it's for")
			}
			if err := compileGo(code, versions[1]); err != nil {
				t.Error(err)
			}
			if err := compileGo(code, versions[2]); err == nil || !strings.Contains(err.Error(), "requires go"+versions[1]) {
				t.Errorf("want an error that it's too new for %s, got %v", versions[2], err)
			}
		})
	}
}

func compileGo(code, version string) error {
	fset := token.NewFileSet()
	tree, err := parser.ParseFile(fset, "", code, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	config := types.Config{GoVersion: "go" + version, Importer: importer.ForCompiler(fset, "source", nil)}
	_, err = config.Check("versions", fset, []*ast.File{tree}, nil)
	return err
}
