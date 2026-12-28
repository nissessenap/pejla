package server

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/score"
)

func TestLevels(t *testing.T) {
	commits := scales[0]
	for n, want := range map[int]int{0: 0, 1: 1, 3: 1, 4: 2, 51: 4, 52: 5, 1000: 5} {
		if got := commits.level(n); got != want {
			t.Errorf("%d commits: level %d, want %d", n, got, want)
		}
	}
	if got := strings.Join(scales[1].legend(), " "); got != "0 1 2–4 5–9 10–19 20 or more" {
		t.Error(got)
	}
}

// describe gives what the map says about each file, without where it is.
func describe(m *fileMap) string {
	text := m.By
	for _, f := range m.Files {
		text += fmt.Sprintf("\n%s level %d, %d problems, first %t, to %q", f.Name, f.Level, f.Problems, f.First, f.To)
	}
	return text
}

func TestMapOf(t *testing.T) {
	files := []score.Measured{{Name: "a/busy.go", Lines: 100, Commits: 30, Problems: 1}, {Name: "a/b/bad.go", Lines: 50, Commits: 2, Problems: 6}, {Name: "ab/quiet.go", Lines: 10, Problems: 1}}
	// A copy in bad.go is also in busy.go, which has nothing else to fix.
	shared := format.Problem{Places: []format.Place{{File: "a/b/bad.go"}, {File: "a/busy.go"}}}
	toFix := []score.File{{Name: "a/b/bad.go", Commits: 2, Problems: []format.Problem{shared}}, {Name: "ab/quiet.go"}}
	for _, c := range []struct{ folder, by, want string }{
		// Nobody changes quiet.go, so it isn't one to start with.
		{"", "unknown", `commits
a/busy.go level 4, 1 problems, first false, to "#fix-1"
a/b/bad.go level 1, 6 problems, first true, to "#fix-1"
ab/quiet.go level 0, 1 problems, first false, to "#fix-2"`},
		{"a", "problems", `problems
a/busy.go level 1, 1 problems, first false, to "#fix-1"
a/b/bad.go level 3, 6 problems, first true, to "#fix-1"`},
	} {
		if got := describe(mapOf(files, toFix, c.folder, c.by)); got != c.want {
			t.Errorf("%q: got %s", c.folder, got)
		}
	}
	if mapOf(files, toFix, "a/b/bad.go", "") != nil || mapOf(nil, nil, "", "") != nil {
		t.Error("a map without files")
	}
}

func TestPathTo(t *testing.T) {
	want := []link{{"All files", "?by=problems&in=#map"}, {"a b", "?by=problems&in=a+b#map"}, {"c", ""}}
	if got := pathTo("a b/c", "problems"); !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
	if got := pathTo("", "problems"); got != nil {
		t.Errorf("got %v", got)
	}
}

func TestMapOfTooManyFiles(t *testing.T) {
	var files []score.Measured
	for i := range mostOnMap + 3 {
		files = append(files, score.Measured{Name: fmt.Sprintf("x/hot/%d.go", i), Lines: 1, Commits: 5})
	}
	files = append(files, score.Measured{Name: "x/old/bad.go", Lines: 1, Commits: 1, Problems: 9}, score.Measured{Name: "x/fix/me.go", Lines: 1, Commits: 1, Problems: 1})
	toFix := []score.File{{Name: "x/fix/me.go", Commits: 1}}

	hot, old := link{"x/hot", mapLink("x/hot", "commits")}, link{"x/old", mapLink("x/old", "commits")}
	for _, c := range []struct {
		folder, by string
		first      []string
		others     []link
	}{
		{"x", "commits", []string{"x/fix/me.go", "x/hot/0.go"}, []link{hot, old}},
		{"", "problems", []string{"x/fix/me.go", "x/old/bad.go"}, []link{{"x", mapLink("x", "problems")}}},
	} {
		m := mapOf(files, toFix, c.folder, c.by)
		if got := []string{m.Files[0].Name, m.Files[1].Name}; !slices.Equal(got, c.first) {
			t.Errorf("%s: %v come first", c.by, got)
		}
		if !slices.Equal(m.Others, c.others) {
			t.Errorf("%s: others %v", c.by, m.Others)
		}
		if len(m.Files) != mostOnMap || m.Hidden != 5 {
			t.Errorf("%s: %d files, %d hidden", c.by, len(m.Files), m.Hidden)
		}
	}
}

func TestHiddenFilesOnPage(t *testing.T) {
	files := []score.Measured{{Name: "x/s/a.go", Lines: 1}}
	for i := range mostOnMap + 2 {
		files = append(files, score.Measured{Name: fmt.Sprintf("x/%d.go", i), Lines: 1, Commits: 1})
	}
	for folder, want := range map[string]string{
		"x": `3 more are left out, 2 of them directly in this folder and the rest in <a href="?by=commits&amp;in=x%2Fs#map"><code>x/s</code></a>.`,
		"":  `3 more are left out, in <a href="?by=commits&amp;in=x#map"><code>x</code></a>.`,
	} {
		var page strings.Builder
		if err := templates.ExecuteTemplate(&page, "map", mapOf(files, nil, folder, "commits")); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(page.String(), want) {
			t.Errorf("%q: no %s", folder, want)
		}
	}
}

// git can't have both, but a report can.
func TestMapOfFileAndFolderWithTheSameName(t *testing.T) {
	m := mapOf([]score.Measured{{Name: "a", Lines: 1}, {Name: "a/b.go", Lines: 1}}, nil, "", "")
	if smallest := min(m.Files[0].R, m.Files[1].R); smallest == 0 {
		t.Errorf("got %+v", m)
	}
}

func TestShortened(t *testing.T) {
	for name, want := range map[string]string{"åäö": "åäö", "åäöå": "åä…"} {
		if got := shortened(name, 3); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestMapOnPage(t *testing.T) {
	f := newFixture(t)
	f.save(t, identity.Run{RepoID: 7, Repo: "acme/shop", ID: 1, Attempt: 1}, time.Now())
	f.look(t, "/repos/7", []string{
		`<title>shop/a#b?.go: 3 problems, 7 commits in 12 months, 90 lines</title>`, `class="file level-2 first"`, `href="#fix-1"`, `id="fix-1"`,
		`href="?by=commits&amp;in=shop#map"`, `<strong aria-current="true">Commits</strong>`, "<title>b.go: 1 problem, 0 commits",
	}, []string{`aria-label="Folder"`, `style="`})
	f.look(t, "/repos/7?in=shop&by=problems", []string{`class="file level-2 first"`, `<strong aria-current="true">shop</strong>`}, []string{"<title>b.go"})
	if status, _ := f.ask("GET", "/repos/7?in=%3Cscript%3E", "", nil); status != 404 {
		t.Errorf("a folder that isn't there: %d", status)
	}
}
