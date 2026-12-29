package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/format"
)

// changed gives a report with that many commits to each file, half of them in a month that is long ago.
func changed(commits map[string]int, pairs ...format.Together) *format.Document {
	d := &format.Document{Report: &format.Report{Format: 4}, Together: pairs}
	for file, n := range commits {
		d.Churn = append(d.Churn, format.Churn{File: file, Commits: map[string]int{"2020-01": n / 2, "2020-06": n - n/2}})
	}
	return d
}

func TestTogetherOf(t *testing.T) {
	if togetherOf(7, &format.Document{Report: &format.Report{Format: 3}}) != nil {
		t.Error("an old report has none, and we don't know that")
	}
	commits := map[string]int{"x/busy.go": 100, "a.go": 40, "x/b.go": 40, "y/b.go": 10}
	got := togetherOf(7, changed(commits,
		format.Together{Files: []string{"a.go", "x/b.go"}, Commits: 19},
		format.Together{Files: []string{"a.go", "x/busy.go"}, Commits: 11}, // too little of both
		format.Together{Files: []string{"x/b.go", "y/b.go"}, Commits: 5},
		format.Together{Files: []string{"a.go", "y/b.go"}, Commits: 4},
	))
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
	commits := map[string]int{}
	name := func(i int) string { return fmt.Sprintf("%02d.go", i) }
	for i := range 12 {
		commits[name(i)] = 9
		if i%3 > 0 {
			pairs = append(pairs, format.Together{Files: []string{name(i - 1), name(i)}, Commits: 9})
		}
	}
	// Three groups of three have room, and then there is only room for one more name.
	if got := togetherOf(7, changed(commits, pairs...)); len(got.Names) != 9 || len(got.Arcs) != 6 {
		t.Errorf("%d names and %d arcs", len(got.Names), len(got.Arcs))
	}
}

func TestShortNames(t *testing.T) {
	files := []string{"one/api/handler.go", "two/api/handler.go", "db/store.go", "my-store.go", "handler.go", "a/b/only.go"}
	if got := strings.Join(shortNames(files), " "); got != "one/api/handler.go two/api/handler.go store.go my-store.go handler.go only.go" {
		t.Errorf("got %s", got)
	}
}

func TestSideBySide(t *testing.T) {
	order := sideBySide([]arc{{One: "a", Other: "z"}, {One: "b", Other: "c"}, {One: "c", Other: "z"}, {One: "m", Other: "n"}})
	if got := strings.Join(order, " "); got != "a z c b m n" {
		t.Errorf("got %s", got)
	}
}

func TestTogetherOnPage(t *testing.T) {
	commits := map[string]int{"<a>.go": 9, "b.go": 9}
	for want, document := range map[string]*format.Document{
		"No two files have changed together often": changed(commits),
		"&lt;a&gt;.go and b.go: 8 commits</title>": changed(commits, format.Together{Files: []string{"<a>.go", "b.go"}, Commits: 8}),
	} {
		var page strings.Builder
		if err := templates.ExecuteTemplate(&page, "graphs", details{Together: togetherOf(7, document)}); err != nil {
			t.Fatal(err)
		}
		if got := page.String(); !strings.Contains(got, want) || strings.Contains(got, "<a>") || strings.Contains(got, "style=") {
			t.Errorf("no %q in %s", want, got)
		}
	}
}
