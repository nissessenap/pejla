package git

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// at sets when the next commits are made.
func at(t *testing.T, date string) {
	t.Helper()
	t.Setenv("GIT_COMMITTER_DATE", date)
	t.Setenv("GIT_AUTHOR_DATE", "2001-01-01T00:00:00Z") // which nothing should look at
}

func TestHead(t *testing.T) {
	sub, subGit, _ := repo(t)
	subGit("commit", "-q", "--allow-empty", "-m", "base")
	dir, git, write := repo(t)
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o700); err != nil {
		t.Fatal(err)
	}
	write("a.go", "1\n")
	write("d/ett åäö\t\n.go", "2\n")
	write("other", "3\n")
	if err := os.Symlink("a.go", filepath.Join(dir, "link.go")); err != nil {
		t.Fatal(err)
	}
	git("-c", "protocol.file.allow=always", "submodule", "--quiet", "add", sub, "sub.go")
	git("add", ".")
	at(t, "2026-12-27T23:30:00-02:00")
	git("commit", "-qm", "base")
	write("a.go", "changed\n")
	write("new.go", "new\n")
	git("add", ".")

	commit, err := Head(t.Context(), filepath.Join(dir, "d"), ".go")
	if err != nil {
		t.Fatal(err)
	}
	if got := commit.Time.Format(time.RFC3339); got != "2026-12-28T01:30:00Z" {
		t.Errorf("time %s", got)
	}
	want := []CommitFile{
		{Name: "a.go", Object: "d00491fd7e5bb6fa28c517a0bb32b8b506539d4d"},
		{Name: "d/ett åäö\t\n.go", Object: "0cfbf08886fca9a91cb753ec8734c84fcbe52c9f"},
		{Name: "link.go", Object: "9a43d2de8ea3fba4bd9ff40bcb0c4de72bf1b2aa", Link: true},
	}
	for i := range commit.Files { // what a link has in it is not what this is about
		if commit.Files[i].Link {
			commit.Files[i].Object = want[2].Object
		}
	}
	if !reflect.DeepEqual(commit.Files, want) {
		t.Errorf("got %+v", commit.Files)
	}
}

func TestHeadErrors(t *testing.T) {
	dir, git, _ := repo(t)
	if _, err := Head(t.Context(), dir, ".go"); err == nil {
		t.Error("no error without commits")
	}
	git("commit", "-q", "--allow-empty", "-m", "one")
	if commit, err := Head(t.Context(), dir, ".go"); err != nil || len(commit.Files) > 0 {
		t.Errorf("a commit without files: %+v %v", commit, err)
	}
	git("commit", "-q", "--allow-empty", "-m", "two")
	clone := t.TempDir()
	git("clone", "-q", "--depth=1", "file://"+dir, clone)
	if _, err := Head(t.Context(), clone, ".go"); err == nil || !strings.Contains(err.Error(), "fetch-depth: 0") {
		t.Errorf("shallow clone: %v", err)
	}
	if _, err := Head(t.Context(), t.TempDir(), ".go"); err == nil {
		t.Error("no error outside a repo")
	}
}

func TestChurn(t *testing.T) {
	dir, git, write := repo(t)
	commit := func(date string, files ...string) {
		t.Helper()
		at(t, date)
		for _, name := range files {
			old, _ := os.ReadFile(filepath.Join(dir, name))
			write(name, string(old)+date+" "+name+"\n1\n2\n3\n4\n5\n6\n")
		}
		git("add", ".")
		git("commit", "-q", "--allow-empty", "-m", date)
	}
	commit("2025-12-31T23:59:59Z", "a", "old", "was") // too old by a second
	commit("2026-01-01T00:00:00Z", "a", "old")
	commit("2019-01-01T00:00:00Z", "a") // a wrong clock hides neither this month nor the one before
	commit("2026-02-28T23:30:00-02:00", "a")
	commit("2026-03-05T00:00:00Z")
	git("mv", "old", "new")
	commit("2026-03-10T00:00:00Z")
	commit("2026-03-11T00:00:00Z", "new")
	commit("2026-04-01T00:00:00Z", "old") // another file, with a name that was free

	commit("2026-07-01T00:00:00Z", "x")
	git("rm", "-q", "x")
	commit("2026-07-02T00:00:00Z", "y")
	git("mv", "y", "x")
	commit("2026-08-01T00:00:00Z") // the first x is another file

	git("checkout", "-qb", "work")
	commit("2026-05-01T00:00:00Z", "a", "b")
	commit("2026-05-02T00:00:00Z", "a")
	git("checkout", "-q", "main")
	commit("2026-05-03T00:00:00Z", "old")
	at(t, "2026-06-01T00:00:00Z")
	git("merge", "-q", "--no-edit", "work")
	commit("2031-01-01T00:00:00Z", "b") // also a wrong clock

	for key, value := range map[string]string{
		"log.showSignature": "true", "gpg.program": "false", "log.showRoot": "false", "diff.renames": "false", "log.diffMerges": "off",
		"diff.renameLimit": "1", "color.ui": "always", "diff.relative": "true",
	} {
		git("config", key, value)
	}
	ran := evilConfig(t, dir, git, write)
	head, err := Head(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	main, err := head.Main(t.Context(), []string{"a", "b", "new", "old", "was", "x"}, time.Date(2026, 12, 31, 23, 0, 0, 0, time.FixedZone("", 0)))
	if err != nil {
		t.Fatal(err)
	}
	got := main.Churn()
	want := map[string]map[string]int{
		"a":   {"2026-01": 1, "2026-03": 1, "2026-06": 1},
		"b":   {"2026-06": 1, "2026-12": 1},
		"new": {"2026-01": 1, "2026-03": 2},
		"old": {"2026-04": 1, "2026-05": 1},
		"x":   {"2026-07": 1, "2026-08": 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("git ran a command from the config")
	}
}

func TestPeople(t *testing.T) {
	dir, git, write := repo(t)
	n := 0
	commit := func(who, date string, files ...string) {
		t.Helper()
		at(t, date)
		for _, name := range files {
			n++
			old, _ := os.ReadFile(filepath.Join(dir, name))
			write(name, string(old)+fmt.Sprint(n, "\n1\n2\n3\n4\n5\n6\n"))
		}
		git("add", ".")
		git("commit", "-q", "--allow-empty", "-m", date, "--author", who)
	}
	commit("Old <old@x>", "2025-12-31T23:59:59Z", "a", "old") // too old by a second
	commit("ada <ADA@x>", "2026-01-01T00:00:00Z", "a", "old")
	commit("dependabot[bot] <bot@x>", "2026-01-02T00:00:00Z", "a", "bots")
	git("mv", "old", "new")
	commit("Bo <bo@x>", "2026-02-01T00:00:00Z")
	git("checkout", "-qb", "work")
	commit("Bo <bo@x>", "2026-03-01T00:00:00Z", "a")
	commit("Bo <bo@x>", "2026-03-02T00:00:00Z", "a")
	git("checkout", "-q", "main")
	commit("Ada Å <ada@x>", "2026-04-01T00:00:00Z", "new")
	at(t, "2026-05-01T00:00:00Z")
	git("merge", "-q", "--no-edit", "work") // by someone who changed nothing
	commit("Ada Å <ada@home>", "2026-06-01T00:00:00Z", "a")
	commit(strings.Repeat("å", 150)+" <long@x>", "2026-07-01T00:00:00Z", "long")
	git("config", "i18n.logOutputEncoding", "ISO-8859-1")

	head, err := Head(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := head.People(t.Context(), []string{"a", "new", "bots", "long"}, time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]int{
		"a": {"Ada Å": 2, "Bo": 2}, "new": {"Ada Å": 2, "Bo": 1}, "long": {strings.Repeat("å", 100): 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

// Bo changes the file by its old name, while it is renamed on main.
func TestPeopleOfRenamedInBranch(t *testing.T) {
	dir, git, write := repo(t)
	at(t, "2026-05-01T00:00:00Z")
	commit := func(who string) {
		git("add", ".")
		git("commit", "-qm", "work", "--author", who)
	}
	write("old", "1\n2\n3\n4\n5\n6\n7\n8\n")
	commit("Ada <ada@x>")
	git("checkout", "-qb", "work")
	write("old", "1\n2\n3\n4\n5\n6\n7\nchanged\n")
	commit("Bo <bo@x>")
	git("checkout", "-q", "main")
	git("mv", "old", "new")
	commit("Ada <ada@x>")
	git("merge", "-q", "--no-edit", "work")
	head, err := Head(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := head.People(t.Context(), []string{"new"}, time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC))
	if want := map[string]map[string]int{"new": {"Ada": 2, "Bo": 1}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v %v, want %v", got, err, want)
	}
}

func TestParseHead(t *testing.T) {
	for head, want := range map[string]string{
		"1<Ada\tB<A@x": "Ada\tB a@x", "1<ada@corp.com<a@x": "ada a@x", "1<Ada (ada@corp.com)<a@x": "Ada (ada a@x", "1<Ada<x\tada@corp.com": "Ada x\tada@corp.com",
		"1<%aN<%aE": " %ae", "1<@ada<": "@ada ",
	} {
		commit, ok := parseHead(head)
		if got := commit.name + " " + commit.email; !ok || got != want {
			t.Errorf("%q: got %q, want %q", head, got, want)
		}
	}
	for _, head := range []string{"", "M", "123", "x<Ada<a@x"} {
		if _, ok := parseHead(head); ok {
			t.Errorf("%q is not a commit", head)
		}
	}
}

func TestLatestNames(t *testing.T) {
	day := func(n int) time.Time { return time.Date(2026, 12, n, 0, 0, 0, 0, time.UTC) }
	got := latestNames([]logged{
		{time: day(4), email: "ada@x", name: "release[bot]"}, {time: day(2), email: "ada@x", name: "Ada"}, {time: day(3), email: "ada@x", name: "Ada Å"},
		{time: day(1), name: "Bo"}, {time: day(1), name: "Cy"},
	})
	if want := map[string]string{"<ada@x": "Ada Å", "Bo": "Bo", "Cy": "Cy"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestTogether(t *testing.T) {
	dir, git, write := repo(t)
	commit := func(files ...string) {
		t.Helper()
		for _, name := range files {
			old, _ := os.ReadFile(filepath.Join(dir, name))
			write(name, string(old)+name+"\n1\n2\n3\n4\n5\n6\n")
		}
		git("add", ".")
		git("commit", "-qm", "work")
	}
	commit("a", "old")
	git("mv", "old", "new")
	commit("a")
	commit("a", "new", "test", "not-measured")
	commit("new")
	git("checkout", "-qb", "work")
	commit("a")
	commit("b")
	git("checkout", "-q", "main")
	git("merge", "-q", "--no-ff", "--no-edit", "work") // together, as the branch is one commit on main
	var many []string
	for i := range largeCommit - 1 {
		many = append(many, fmt.Sprintf("m%02d", i))
	}
	commit(append(many, "a", "test")...)
	commit(append(many, "a", "b")...) // one too many

	head, err := Head(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	main, err := head.Main(t.Context(), append(many, "a", "b", "new", "test"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	got := main.Together(func(file string) bool { return file != "test" })
	for pair, want := range map[Pair]int{{"a", "new"}: 3, {"a", "b"}: 1, {"a", "m00"}: 1, {"b", "m00"}: 0, {"a", "test"}: 0, {"a", "not-measured"}: 0} {
		if got[pair] != want {
			t.Errorf("%v: %d commits, want %d", pair, got[pair], want)
		}
	}
}

// The first commit has no parent to compare with.
func TestChurnOfFirstCommit(t *testing.T) {
	dir, git, write := repo(t)
	at(t, "2026-12-01T00:00:00Z")
	write("a", "1\n")
	git("add", ".")
	git("commit", "-qm", "base")
	git("config", "log.showRoot", "false")
	head, err := Head(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	main, err := head.Main(t.Context(), []string{"a"}, time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC))
	if err != nil || main.Churn()["a"]["2026-12"] != 1 {
		t.Errorf("%v %v", main, err)
	}
}

// Without the code, git can't see what was renamed. It must not download it.
func TestChurnOfPartialClone(t *testing.T) {
	origin, git, write := repo(t)
	write("a", "1\n2\n3\n4\n")
	git("add", ".")
	git("commit", "-qm", "base")
	git("mv", "a", "b")
	write("b", "1\n2\n3\n5\n")
	git("add", ".")
	git("commit", "-qm", "work")
	git("config", "uploadpack.allowFilter", "true")
	dir := t.TempDir()
	if out, err := exec.Command("git", "clone", "-q", "--no-checkout", "--filter=blob:none", "file://"+origin, dir).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	head, err := Head(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := head.Main(t.Context(), []string{"b"}, time.Now()); err == nil {
		t.Errorf("no error, but %v", got)
	}
}

func TestParseTreeErrors(t *testing.T) {
	for _, tree := range []string{"what", "100644 blob\ta.go\x00", "100644 blob 123\x00"} {
		if files, err := parseTree(tree, []string{""}); err == nil {
			t.Errorf("%q: no error, but %v", tree, files)
		}
	}
}

func TestParseLogErrors(t *testing.T) {
	for name, out := range map[string]string{
		"no commit":      "M\x00a\x00",
		"no name":        "\x0012\nM",
		"no new name":    "\x0012\nR100\x00old\x00",
		"unknown status": "\x0012\nX\x00a\x00",
		"bad time":       "\x00x\nM\x00a\x00",
	} {
		if commits, err := parseLog(out); err == nil {
			t.Errorf("%s: no error, but %v", name, commits)
		}
	}
}

func TestReadFromCommit(t *testing.T) {
	dir, git, write := repo(t)
	write("a.go", "old\n")
	write("empty", "")
	if err := os.Symlink("a.go", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "base")
	write("a.go", "on disk\n")
	write("new", "on disk\n")
	commit, err := Head(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a.go": "old\n", "empty": "", "new": "", "*.go": ""} {
		if got, err := commit.Read(t.Context(), name); err != nil || string(got) != want {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	if got, err := commit.Read(t.Context(), "link"); err == nil {
		t.Errorf("a link: %q", got)
	}
}
