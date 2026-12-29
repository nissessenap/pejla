package git

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// inRepoNow gives how many commits touched the lines from the one that starts with "func name" to the next "}".
func inRepoNow(t *testing.T, dir string, files ...string) string {
	t.Helper()
	head, err := Head(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	asked := map[string][]Lines{}
	names := map[string][]string{}
	for _, file := range files {
		code, err := head.Read(t.Context(), file)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(code), "\n") {
			if name, ok := strings.CutPrefix(line, "func "); ok {
				names[file] = append(names[file], name)
				asked[file] = append(asked[file], Lines{First: i + 1})
			}
			if line == "}" {
				asked[file][len(asked[file])-1].Last = i + 1
			}
		}
	}
	got, err := head.Touched(t.Context(), asked, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, file := range files {
		for i, name := range names[file] {
			all = append(all, fmt.Sprintf("%s %d", name, got[file][i]))
		}
	}
	return strings.Join(all, ", ")
}

func TestTouched(t *testing.T) {
	dir, git, write := repo(t)
	commit := func(file, code string) {
		t.Helper()
		write(file, code)
		git("add", ".")
		git("commit", "-q", "--allow-empty", "-m", "work")
	}
	one := func(name string, body ...string) string {
		return "func " + name + "\n" + strings.Join(body, "\n") + "\n}\n"
	}
	a, b, c := one("a", "1", "2", "3", "4"), one("b", "5", "6", "7", "8"), one("c", "9", "10")
	t.Setenv("GIT_COMMITTER_DATE", "2001-01-01T00:00:00Z") // too old to count
	commit("x.go", a+"\n"+b)
	if err := os.Unsetenv("GIT_COMMITTER_DATE"); err != nil {
		t.Fatal(err)
	}
	commit("x.go", c+"\n"+a+"\n"+b) // moves a and b down, and doesn't touch them
	a = one("a", "1", "two", "3", "4")
	commit("x.go", c+"\n"+a+"\n"+b)
	b = one("b", "5", "7", "8") // only removes
	commit("x.go", c+"\n"+a+"\n"+b)
	git("mv", "x.go", "with space\t.go")
	a = one("a", "1", "two", "3", "4", "more")
	commit("with space\t.go", c+"\n"+a+"\n"+b)

	git("checkout", "-qb", "work")
	b = one("b", "5", "7", "8", "9")
	commit("with space\t.go", c+"\n"+a+"\n"+b)
	b = one("b", "5", "7", "8", "ten")
	commit("with space\t.go", c+"\n"+a+"\n"+b)
	git("checkout", "-q", "main")
	git("merge", "-q", "--no-ff", "--no-edit", "work") // counts once
	ran := evilConfig(t, dir, git, write)

	if got, want := inRepoNow(t, dir, "with space\t.go"), "c 1, a 2, b 2"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("a command from the config ran")
	}
}

// Another file with the same name was there before.
func TestTouchedStopsWhereFileIsNew(t *testing.T) {
	dir, git, write := repo(t)
	code := "func a\n1\n}\n"
	for range 2 {
		write("a.go", code)
		git("add", ".")
		git("commit", "-qm", "new")
		git("rm", "-q", "a.go")
		git("commit", "-qm", "gone")
	}
	write("a.go", code)
	git("add", ".")
	git("commit", "-qm", "new")
	if got := inRepoNow(t, dir, "a.go"); got != "a 1" {
		t.Errorf("got %s", got)
	}
}

func TestTouchedAfterNewSuffix(t *testing.T) {
	dir, git, write := repo(t)
	for _, code := range []string{"1", "2", "3"} {
		write("a.js", "func a\n"+code+"\nx\ny\nz\n}\n")
		git("add", ".")
		git("commit", "-qm", "work")
	}
	git("mv", "a.js", "a.ts")
	git("commit", "-qm", "move")
	head, err := Head(t.Context(), dir, ".ts")
	if err != nil {
		t.Fatal(err)
	}
	got, err := head.Touched(t.Context(), map[string][]Lines{"a.ts": {{1, 6}}}, time.Now())
	if err != nil || !slices.Equal(got["a.ts"], []int{3}) {
		t.Errorf("%v %v", got, err)
	}
}

func TestTouchedInPartialClone(t *testing.T) {
	origin, git, write := repo(t)
	for _, code := range []string{"1", "2"} {
		write("a.go", "func a\n"+code+"\n}\n")
		git("add", ".")
		git("commit", "-qm", "work")
	}
	git("config", "uploadpack.allowFilter", "true")
	dir := t.TempDir()
	git("clone", "-q", "--filter=blob:none", "file://"+origin, dir)
	head, err := Head(t.Context(), dir, ".go")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := head.Touched(t.Context(), map[string][]Lines{"a.go": {{1, 3}}}, time.Now()); err == nil || !strings.Contains(err.Error(), "remove filter") {
		t.Errorf("%v %v", got, err)
	}
}

func TestTouchedNothing(t *testing.T) {
	dir, git, _ := repo(t)
	git("commit", "-q", "--allow-empty", "-m", "one")
	head, err := Head(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := head.Touched(t.Context(), nil, time.Now()); err != nil || len(got) > 0 {
		t.Errorf("%v %v", got, err)
	}
	head.ID = "nope"
	if _, err := head.Touched(t.Context(), map[string][]Lines{"a.go": {{1, 2}}}, time.Now()); err == nil {
		t.Error("no error from git")
	}
}

func TestLinesBefore(t *testing.T) {
	for _, c := range []struct {
		hunk     string
		at, want Lines
	}{
		{"@@ -1,2 +1,5 @@", Lines{10, 20}, Lines{7, 17}},  // above
		{"@@ -30 +30,5 @@", Lines{10, 20}, Lines{10, 20}}, // below
		{"@@ -9,3 +8,0 @@", Lines{9, 20}, Lines{12, 23}},  // removed right above
		{"@@ -21,3 +20,0 @@", Lines{9, 20}, Lines{9, 20}}, // removed right below
		{"@@ -12,3 +11,0 @@", Lines{9, 20}, Lines{9, 23}}, // removed inside
		{"@@ -11,0 +12,3 @@", Lines{9, 20}, Lines{9, 17}}, // added inside
		{"@@ -9 +9 @@", Lines{9, 20}, Lines{9, 20}},       // another first line
		{"@@ -20,2 +20 @@", Lines{9, 20}, Lines{9, 21}},   // another last line
		{"@@ -8,0 +9,12 @@", Lines{9, 20}, Lines{}},       // all of it is new
		{"@@ -9,2 +9,40 @@", Lines{20, 30}, Lines{}},      // new, among more that is
		{"@@ -9 +9,6 @@", Lines{9, 9}, Lines{9, 9}},       // replaced, with more added below
		{"@@ -9,2 +9,7 @@", Lines{9, 11}, Lines{9, 10}},   // the same, with more lines
		{"@@ -9,2 +9,7 @@", Lines{13, 15}, Lines{}},       // and this is what was added
		{"@@ -9,12 +9,2 @@", Lines{9, 10}, Lines{9, 20}},  // much shorter now
		{"@@ -5,20 +5,20 @@", Lines{9, 20}, Lines{9, 20}}, // all of it was replaced
		{"@@ -8,0 +9,2 @@", Lines{9, 20}, Lines{9, 18}},   // the start is new
		{"@@ -18,0 +19,4 @@", Lines{9, 20}, Lines{9, 18}}, // the end is new
		{"@@ -1,2 +1,5 @@", Lines{}, Lines{}},             // it wasn't there
	} {
		h, err := newHunk(c.hunk)
		if err != nil {
			t.Fatal(err)
		}
		p := patch{Change: Change{}.with(h)}
		if got := p.linesBefore(c.at); got != c.want {
			t.Errorf("%s: %v was %v, want %v", c.hunk, c.at, got, c.want)
		}
	}
}

func TestReadPatchesErrors(t *testing.T) {
	const file = "\x00\ndiff --git a/x b/x\n--- a/x\n+++ b/x\n"
	for _, out := range []string{"what\n", file + "@@ what\n", file + "@@ -1 +1 @@\n-a\n", file + "@@ -1 +1 @@\n a\n", "\x00\ndiff --git a/x b/x\n--- \"a/x\n", "\x00\ndiff --git a/x b/x\n--- x\n"} {
		if err := readPatches(strings.NewReader(out), func([]patch) {}); err == nil {
			t.Errorf("no error for %q", out)
		}
	}
	var names []string
	good := file + "@@ -1 +1 @@\n-a\n+\x00\n\\ No newline at end of file\n\n\x00\ndiff --git a/y b/z\nrename from y\nrename to \"\\303\\245\"\n"
	if err := readPatches(strings.NewReader(good), func(commit []patch) {
		for _, p := range commit {
			names = append(names, p.was+" "+p.name)
		}
	}); err != nil || !slices.Equal(names, []string{"x x", "y å"}) {
		t.Errorf("%q %v", names, err)
	}
}
