package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func repo(t *testing.T) (dir string, git func(args ...string), write func(name, text string)) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	dir = t.TempDir()
	git = func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write = func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	return dir, git, write
}

// evilConfig sets all that could hide a change or run a command. If a command runs, the file it returns exists.
func evilConfig(t *testing.T, dir string, git func(...string), write func(string, string)) string {
	t.Helper()
	write(".gitattributes", "edit filter=evil diff=evil\nbinary -diff\n")
	ran := filepath.Join(dir, "ran")
	for _, key := range []string{"filter.evil.clean", "diff.evil.command", "diff.evil.textconv", "diff.external", "core.fsmonitor"} {
		git("config", key, "touch '"+ran+"'; true")
	}
	for key, value := range map[string]string{
		"filter.evil.required": "true", "diff.noprefix": "true", "color.ui": "always", "diff.interHunkContext": "50",
	} {
		git("-c", "core.fsmonitor=", "config", key, value)
	}
	t.Setenv("GIT_DIFF_OPTS", "--unified=9")
	return ran
}

func TestChanges(t *testing.T) {
	dir, git, write := repo(t)
	const ten = "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"
	write("edit", ten)
	write("gone", ten)
	write("old", ten)
	write("same", ten)
	write("ett åäö\t.go", ten)
	write("binary", ten)
	write("comment", "1\n//nolint\n3\n4\n")
	git("add", ".")
	git("commit", "-qm", "base")
	git("checkout", "-qb", "work")

	write("edit", "1\nTWO\n3\n4\n7\n8\n9\n10") // changed 2 and the end, removed 5 and 6
	write("ett åäö\t.go", "0\n"+ten)
	write("binary", "0\n"+ten)
	write("comment", "1\n3\n4\n")
	write("new", "1\n")
	git("rm", "-q", "gone")
	git("mv", "old", "moved")
	ran := evilConfig(t, dir, git, write)

	root, changes, err := Changes(t.Context(), dir, "main")
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := filepath.EvalSymlinks(dir); root != want {
		t.Errorf("root %s, want %s", root, want)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("git ran a command from the config")
	}
	for _, name := range []string{"gone", "old", "same"} {
		if _, ok := changes[name]; ok {
			t.Errorf("%s is listed", name)
		}
	}
	for _, c := range []struct {
		file        string
		first, last int
		want        bool
	}{
		{"edit", 1, 1, false},
		{"edit", 2, 2, true},
		{"edit", 3, 4, false}, // ends right above the removed lines
		{"edit", 5, 7, false}, // starts right below them
		{"edit", 4, 5, true},  // has them inside
		{"edit", 8, 8, true},
		{"ett åäö\t.go", 1, 1, true},
		{"ett åäö\t.go", 2, 11, false},
		{"binary", 1, 1, true},
		{"comment", 1, 1, false},
		{"comment", 2, 2, true}, // lost the comment above it
		{"moved", 1, 10, false},
		{"new", 1, 1, true},
	} {
		if got := changes[c.file].Touches(c.first, c.last); got != c.want {
			t.Errorf("%s %d-%d: %v, want %v (%+v)", c.file, c.first, c.last, got, c.want, changes[c.file])
		}
	}
}

func TestSubmodule(t *testing.T) {
	sub, subGit, subWrite := repo(t)
	subWrite("a", "1\n")
	subWrite(".gitattributes", "a filter=evil\n")
	subGit("add", ".")
	subGit("commit", "-qm", "base")
	dir, git, _ := repo(t)
	git("-c", "protocol.file.allow=always", "submodule", "--quiet", "add", sub, "sub.go")
	git("commit", "-qm", "base")
	ran := filepath.Join(dir, "ran")
	git("-C", "sub.go", "config", "filter.evil.clean", "touch '"+ran+"'; cat")
	git("-C", "sub.go", "commit", "-q", "--allow-empty", "-m", "moved")
	if err := os.WriteFile(filepath.Join(dir, "sub.go", "a"), []byte("2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	os.Remove(ran) // git ran it for the test
	_, changes, err := Changes(t.Context(), dir, "main")
	if err != nil || len(changes) > 0 {
		t.Errorf("%v %v", changes, err)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("git ran a command from the submodule's config")
	}
}

func TestRemovedComments(t *testing.T) {
	// What is left has package on line 2, and functions on 4 and 6.
	for removed, want := range map[string][2]bool{ // is a touched, is b
		"":                        {false, false},
		"// more":                 {false, false},
		"//nolint:x // y":         {true, true},
		"// nolint":               {true, true},
		"//revive:disable:x":      {true, true},
		"//revive:disable-line:x": {false, false},
	} {
		patch := "+++ b/a\n@@ -2 +1,0 @@\n-" + removed + "\n"
		changes := map[string]Change{"a": {}}
		if err := parsePatch([]byte(patch), changes); err != nil {
			t.Fatal(err)
		}
		c := changes["a"]
		if got := [2]bool{c.Touches(4, 4) || c.LostNolint(2), c.Touches(6, 6) || c.LostNolint(2)}; got != want {
			t.Errorf("%q: %v", removed, got)
		}
		if c.LostNolint(1) {
			t.Errorf("%q: counts for what is above it", removed)
		}
	}
}

func TestPartialClone(t *testing.T) {
	origin, git, write := repo(t)
	write("a", "1\n")
	git("add", ".")
	git("commit", "-qm", "base")
	write("a", "2\n")
	git("commit", "-qam", "work")
	git("config", "uploadpack.allowFilter", "true")
	dir := t.TempDir()
	git("clone", "-q", "--filter=blob:none", "file://"+origin, dir)
	if _, _, err := Changes(t.Context(), dir, "HEAD~1"); err == nil {
		t.Error("git fetched what was missing")
	}
}

func TestChangesErrors(t *testing.T) {
	dir, git, write := repo(t)
	write("a", "1\n")
	git("add", ".")
	git("commit", "-qm", "base")
	git("checkout", "-q", "--orphan", "unrelated")
	git("commit", "-qm", "unrelated")
	for _, base := range []string{"nope", "--output=x", "", "main"} { // main has no commit in common
		if _, _, err := Changes(t.Context(), dir, base); err == nil {
			t.Errorf("base %q gave no error", base)
		}
	}
	if _, _, err := Changes(t.Context(), t.TempDir(), "main"); err == nil {
		t.Error("no error outside a repo")
	}
}

func TestParsePatchErrors(t *testing.T) {
	for name, patch := range map[string]string{
		"conflict":     "* Unmerged path a\n",
		"too short":    "+++ b/a\n@@ -1 +1,2 @@\n-x\n+y\n",
		"other line":   "+++ b/a\n@@ -1 +1 @@\n?\n",
		"unknown file": "+++ b/z\n",
		"bad header":   "+++ b/a\n@@ what @@\n",
	} {
		if err := parsePatch([]byte(patch), map[string]Change{"a": {}}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
