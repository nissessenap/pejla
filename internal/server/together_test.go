package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/score"
)

func changed(pairs ...format.Together) *format.Document {
	return &format.Document{Report: &format.Report{Format: 4}, Together: pairs}
}

func TestTogetherOf(t *testing.T) {
	if togetherOf(7, &format.Document{Report: &format.Report{Format: 3}}, nil) != nil {
		t.Error("an old report has none, and we don't know that")
	}
	files := []score.Measured{{Name: "x/busy.go", Commits: 100}, {Name: "a.go", Commits: 40}, {Name: "x/b.go", Commits: 40}, {Name: "y/b.go", Commits: 10}, {Name: "old.go"}}
	got := togetherOf(7, changed(
		format.Together{Files: []string{"a.go", "x/b.go"}, Commits: 19},
		format.Together{Files: []string{"a.go", "x/busy.go"}, Commits: 11}, // too little of both
		format.Together{Files: []string{"old.go", "x/busy.go"}, Commits: 9},
		format.Together{Files: []string{"x/b.go", "y/b.go"}, Commits: 5},
		format.Together{Files: []string{"a.go", "y/b.go"}, Commits: 4},
	), files)
	text := ""
	for _, n := range got.Names {
		text += fmt.Sprintf("%s at %d to %s\n", n.Name, n.Y, n.To)
	}
	for _, a := range got.Arcs {
		text += fmt.Sprintf("%s %s: %d, %d%%, mostly %t, from %d to %d, wide %g\n", a.One, a.Other, a.Commits, a.Part, a.Mostly, a.From, a.To, a.Wide)
	}
	if want := `a.go at 18 to /repos/7/file?path=a.go
x/b.go at 54 to /repos/7/file?path=x%2Fb.go
y/b.go at 90 to /repos/7/file?path=y%2Fb.go
a.go x/b.go: 19, 47%, mostly false, from 18 to 54, wide 9
x/b.go y/b.go: 5, 50%, mostly true, from 54 to 90, wide 2.4
`; text != want {
		t.Errorf("got %s", text)
	}
}

func TestTogetherHasRoomForTen(t *testing.T) {
	var pairs []format.Together
	var files []score.Measured
	for i := range 12 {
		files = append(files, score.Measured{Name: fmt.Sprintf("%02d.go", i), Commits: 9})
		if i%3 > 0 {
			pairs = append(pairs, format.Together{Files: []string{files[i-1].Name, files[i].Name}, Commits: 9})
		}
	}
	// Three groups of three have room, and of the fourth only the pair that would be the tenth and eleventh doesn't.
	if got := togetherOf(7, changed(pairs...), files); len(got.Names) != 9 || len(got.Arcs) != 6 {
		t.Errorf("%d names and %d arcs", len(got.Names), len(got.Arcs))
	}
}

func TestSideBySide(t *testing.T) {
	order := sideBySide([]arc{{One: "a", Other: "z"}, {One: "b", Other: "c"}, {One: "c", Other: "z"}, {One: "m", Other: "n"}})
	if got := strings.Join(order, " "); got != "a z c b m n" {
		t.Errorf("got %s", got)
	}
}

func TestTogetherOnPage(t *testing.T) {
	files := []score.Measured{{Name: "<a>.go", Commits: 9}, {Name: "b.go", Commits: 9}}
	for want, document := range map[string]*format.Document{
		"No two files have changed together often": changed(),
		"&lt;a&gt;.go and b.go: 8 commits</title>": changed(format.Together{Files: []string{"<a>.go", "b.go"}, Commits: 8}),
	} {
		var page strings.Builder
		if err := templates.ExecuteTemplate(&page, "graphs", details{Together: togetherOf(7, document, files)}); err != nil {
			t.Fatal(err)
		}
		if got := page.String(); !strings.Contains(got, want) || strings.Contains(got, "<a>") || strings.Contains(got, "style=") {
			t.Errorf("no %q in %s", want, got)
		}
	}
}
