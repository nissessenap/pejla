package python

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
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/NissesSenap/pejla/internal/copies"
	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/syntax"
)

// These compare with two others that read the code in their own way. pejla itself uses neither.
//
//   - Python's own parser, with testdata/reference.py, which counts by the same rules as we do. So everything must be the same.
//   - ruff, which many use. It counts some things in another way, which ruffOf takes care of.
//
// python3 must be at least 3.15, to read all the samples, and ruff is on the PATH.

// listed is a function as reference.py writes it.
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

func needTools(t *testing.T) {
	t.Helper()
	err := exec.CommandContext(t.Context(), "python3", "-c", "import sys; sys.exit(sys.version_info < (3, 15))").Run()
	if err == nil {
		_, err = exec.LookPath("ruff")
	}
	if err != nil && os.Getenv("PEJLA_NEEDS_PYTHON") != "" {
		t.Fatal(err)
	}
	if err != nil {
		t.Skip("needs Python 3.15 or later, and ruff: ", err)
	}
}

// TestSameAsPythonAndRuff is for all the syntax that we could think of.
func TestSameAsPythonAndRuff(t *testing.T) {
	needTools(t)
	compare(t, "testdata/same", map[string]string{"plus.py": "ruff can't read it"})
}

// TestSameAsPythonAndRuffInVersions is for what each version of Python added.
func TestSameAsPythonAndRuffInVersions(t *testing.T) {
	needTools(t)
	const dir = "../../cmd/pejla/testdata/versions/python"
	unreadable, err := filepath.Glob(dir + "/unreadable/*.py")
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]string{}
	for _, name := range unreadable {
		known["unreadable/"+filepath.Base(name)] = "unreadable"
	}
	compare(t, dir, known)
}

// TestSameAsPythonAndRuffInRepos is for real code: every folder in PEJLA_PYTHON_REPOS. known.txt has the files where they differ.
func TestSameAsPythonAndRuffInRepos(t *testing.T) {
	repos := os.Getenv("PEJLA_PYTHON_REPOS")
	if repos == "" && os.Getenv("PEJLA_NEEDS_PYTHON") != "" {
		t.Fatal("PEJLA_PYTHON_REPOS is not set")
	}
	if repos == "" {
		t.Skip("PEJLA_PYTHON_REPOS is not set")
	}
	needTools(t)
	text, err := os.ReadFile("testdata/known.txt")
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]string{}
	for line := range strings.Lines(string(text)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			name, what, _ := strings.Cut(line, ": ")
			known[name], _, _ = strings.Cut(what, ": ")
		}
	}
	compare(t, repos, known)
}

// compare is an error for each file with a difference that isn't known, and for each known one without.
func compare(t *testing.T, dir string, known map[string]string) {
	t.Helper()
	names := pythonFiles(t, dir)
	var python map[string][]listed
	var ruff map[string][]ruffProblem
	var wait sync.WaitGroup
	wait.Go(func() { python = runReference(t, dir, names) })
	wait.Go(func() { ruff = runRuff(t, dir) })
	ours, broken := pejla(t, dir, names)
	wait.Wait()

	functions, neither := 0, 0
	for _, name := range names {
		functions += len(python[name])
		found, details := "", ""
		switch {
		case python[name] == nil && broken[name] != nil:
			neither++
		case python[name] == nil:
			found = "only pejla can read it"
		case broken[name] != nil:
			found, details = "unreadable", broken[name].Error()
		case len(python[name]) > 0 && !slices.ContainsFunc(ruff[name], func(p ruffProblem) bool { return p.rule == "complex-structure" }):
			found, details = differences(ours[name], python[name], nil)
			found = cmp.Or(found, "ruff can't read it")
		default:
			found, details = differences(ours[name], python[name], ruff[name])
		}
		if known[name] != found {
			t.Errorf("%s: known is %q, but found %q: %s", name, known[name], found, details)
		}
		delete(known, name)
	}
	for name := range known {
		t.Errorf("%s is in known.txt, but not in the repos", name)
	}
	t.Logf("%d functions in %d files. %d of the files nobody could read.", functions, len(names), neither)
}

func pythonFiles(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || filepath.Ext(path) != ".py" {
			return err
		}
		name, err := filepath.Rel(dir, path)
		names = append(names, filepath.ToSlash(name))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatalf("no Python in %s", dir)
	}
	return names
}

// ourFunction has what ruff would say too.
type ourFunction struct {
	listed
	ruff ruffValues
}

// pejla gives what we count in each file.
func pejla(t *testing.T, dir string, names []string) (map[string][]ourFunction, map[string]error) {
	t.Helper()
	ours, broken := map[string][]ourFunction{}, map[string]error{}
	var mutex sync.Mutex
	var wait sync.WaitGroup
	for some := range slices.Chunk(names, 1+len(names)/runtime.NumCPU()) {
		wait.Go(func() {
			for _, name := range some {
				functions, err := pejlaFile(t, dir, name)
				mutex.Lock()
				ours[name], broken[name] = functions, err
				mutex.Unlock()
			}
		})
	}
	wait.Wait()
	return ours, broken
}

// pejlaFile gives an error if we can't read the file.
func pejlaFile(t *testing.T, dir, name string) ([]ourFunction, error) {
	code, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Error(err)
		return nil, nil
	}
	file := files.File{Name: name, Code: code}
	report, broken, err := Language.Measure(t.Context(), []files.File{file}, nil)
	if err != nil || broken[name] != nil {
		return nil, cmp.Or(err, broken[name])
	}
	pieces, err := copies.Python.PiecesOf(file)
	if err != nil {
		return nil, err
	}
	root, err := parse(code, pieces)
	if err != nil {
		return nil, err
	}
	var all []ourFunction
	for i, n := range root.All(isFunction) {
		f := function{n}
		_, lines := f.measure()
		maps.DeleteFunc(lines, func(_ string, line int) bool { return line == 0 })
		r := report.Functions[i]
		all = append(all, ourFunction{
			listed{r.Name, r.Parameters, r.DocLine, r.FirstLine, r.Column, r.LastLine, r.Values, lines}, ruffOf(f),
		})
	}
	return all, nil
}

// differences says what is not the same, or nothing if all is. ruff is nil if it can't read the file.
func differences(ours []ourFunction, python []listed, ruff []ruffProblem) (found, details string) {
	slices.SortFunc(ours, func(a, b ourFunction) int { return order(a.listed, b.listed) })
	slices.SortFunc(python, order)
	if len(ours) != len(python) {
		return "another number", fmt.Sprintf("\n  pejla  %+v\n  Python %+v", ours, python)
	}
	var names []string
	for i, f := range ours {
		us, them := fmt.Sprintf("%+v", withoutParentheses(f.listed)), fmt.Sprintf("%+v", withoutParentheses(python[i]))
		if us != them {
			details += "\n  pejla  " + us + "\n  Python " + them
		}
		ruffs := ""
		if ruff != nil {
			ruffs = f.ruff.differences(f.listed, ruff)
		}
		details += ruffs
		if us != them || ruffs != "" {
			names = append(names, f.Name)
		}
	}
	return strings.Join(names, ", "), details
}

func order(a, b listed) int {
	return cmp.Or(cmp.Compare(a.FirstLine, b.FirstLine), cmp.Compare(a.Column, b.Column))
}

// withoutParentheses is as Python leaves out those around a type, with the spaces in them.
func withoutParentheses(f listed) listed {
	f.Parameters = slices.Clone(f.Parameters)
	for i := range f.Parameters {
		f.Parameters[i] = strings.NewReplacer("(", "", ")", "", " ", "").Replace(f.Parameters[i])
	}
	return f
}

// runReference gives the functions in the files that Python can read.
func runReference(t *testing.T, dir string, names []string) map[string][]listed {
	script, err := filepath.Abs("testdata/reference.py")
	if err != nil {
		t.Error(err)
		return nil
	}
	cmd := exec.CommandContext(t.Context(), "python3", script)
	cmd.Dir, cmd.Stdin = dir, strings.NewReader(strings.Join(names, "\n"))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	lines := slices.Collect(bytes.Lines(out))
	if err != nil || len(lines) != len(names) {
		t.Errorf("%v: %d lines for %d files: %s", err, len(lines), len(names), &stderr)
		return nil
	}
	found := map[string][]listed{}
	for i, line := range lines {
		var functions []listed
		if err := json.Unmarshal(line, &functions); err != nil {
			t.Error(err)
		}
		found[names[i]] = functions
	}
	return found
}

// ruffProblem is on the line of the name for a function, and for nesting on that of the outermost block.
type ruffProblem struct {
	line, value int
	rule        string
}

var ruffLine = regexp.MustCompile(`^(.+?):(\d+):\d+: (complex-structure|too-many-parameters|too-many-nested-blocks): .*\((\d+) > 0\)$`)

func runRuff(t *testing.T, dir string) map[string][]ruffProblem {
	cmd := exec.CommandContext(t.Context(), "ruff", "check", "--isolated", "--ignore-noqa", "--no-respect-gitignore", "--no-cache", "--preview", "--exit-zero", "--quiet",
		"--target-version", "py315", "--output-format", "concise", "--select", "C901,PLR0913,PLR1702", "--config", "exclude = []",
		"--config", "lint.mccabe.max-complexity = 0", "--config", "lint.pylint.max-args = 0", "--config", "lint.pylint.max-nested-blocks = 0", ".")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Errorf("ruff: %v", err)
		return nil
	}
	found := map[string][]ruffProblem{}
	for lines := bufio.NewScanner(bytes.NewReader(out)); lines.Scan(); {
		m := ruffLine.FindStringSubmatch(lines.Text())
		if m == nil {
			continue // the file has an error
		}
		line, _ := strconv.Atoi(m[2])
		value, _ := strconv.Atoi(m[4])
		name := filepath.ToSlash(m[1])
		found[name] = append(found[name], ruffProblem{line, value, m[3]})
	}
	if len(found) == 0 {
		t.Error("ruff found nothing")
	}
	return found
}

// ruffValues is what we expect from ruff. A value that can't be compared is less than 0.
type ruffValues struct{ complexity, arguments, nesting int }

// ruffIgnores is for the names of arguments that ruff thinks are not used: _a, but not _a_.
var ruffIgnores = regexp.MustCompile(`^(_+|_\w*[a-zA-Z0-9])(\W|$)`)

// ruffOf starts from our own values. For complexity, ruff counts neither and, or, a if b else c nor the if in a comprehension. It counts the else
// of a try, and all of the functions inside. It leaves out *args, **kwargs and names that start with _ from the arguments. Its nesting has with but
// not match, starts at the outermost block in the file, and doesn't look at a class in a function.
func ruffOf(f function) ruffValues {
	v := ruffValues{f.complexity(), 0, -1}
	inside := branchesOnlyOurs(f.Node)
	v.complexity -= inside
	for _, n := range f.All(isFunction)[1:] {
		other := function{n}
		if enclosing(other) == f.Node {
			v.complexity += ruffOf(other).complexity
		}
	}
	for _, p := range f.parameters() {
		if !strings.HasPrefix(p.Text, "*") && !ruffIgnores.MatchString(p.Text) {
			v.arguments++
		}
	}
	if first := f.Get("parameters").Children[1]; f.isMethod() && strings.HasPrefix(first.Text, "*") {
		v.arguments = max(v.arguments-1, 0) // ruff thinks that self is one of the others
	}
	if f.hasDecorator("override") || f.hasDecorator("overload") {
		v.arguments = -1
	}
	if !isInBlock(f) && !hasOtherLevels(f.Node) {
		v.nesting, _ = f.nesting()
	}
	return v
}

func enclosing(f function) *syntax.Node {
	n := f.Parent
	for !isFunction(n) {
		n = n.Parent
	}
	return n
}

func branchesOnlyOurs(n *syntax.Node) int {
	total := 0
	switch {
	case n.Kind == "boolean_operator" || n.Kind == "conditional_expression" || n.Kind == "if_clause" && n.Parent.Kind != "case_clause":
		total++
	case n.Kind == "try_statement" && n.Child("else_clause") != nil:
		total--
	}
	for _, c := range own(n) {
		total += branchesOnlyOurs(c)
	}
	return total
}

func isInBlock(f function) bool {
	for n := f.Parent; n != nil; n = n.Parent {
		if isLevel(n) || n.Kind == "with_statement" {
			return true
		}
	}
	return false
}

func hasOtherLevels(n *syntax.Node) bool {
	return slices.ContainsFunc(n.Children, func(c *syntax.Node) bool {
		return c.Kind == "with_statement" || c.Kind == "match_statement" || isDefinition(c) || hasOtherLevels(c)
	})
}

func (v ruffValues) differences(f listed, all []ruffProblem) string {
	got := ruffValues{}
	for _, p := range all {
		switch {
		case p.rule == "too-many-nested-blocks" && f.FirstLine <= p.line && p.line <= f.LastLine:
			got.nesting = max(got.nesting, p.value)
		case p.line == f.FirstLine && p.rule == "complex-structure":
			got.complexity = p.value
		case p.line == f.FirstLine && p.rule == "too-many-parameters":
			got.arguments = p.value
		}
	}
	if v.arguments < 0 {
		got.arguments = v.arguments
	}
	if v.nesting < 0 {
		got.nesting = v.nesting
	}
	if got == v {
		return ""
	}
	return fmt.Sprintf("\n  %s: ruff has %+v, but we expected %+v", f.Name, got, v)
}
