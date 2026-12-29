package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/format"
)

// withCommits gives a file with a function for each of those numbers, starting on lines 1, 2 and so on.
func withCommits(commits ...int) *format.Report {
	r := &format.Report{Format: 5, Functions: []format.Function{{File: "other.go", Name: "other", FirstLine: 1, Commits: 99}}}
	for i, n := range commits {
		r.Functions = append(r.Functions, format.Function{File: "a.go", Name: fmt.Sprintf("f%d", i+1), FirstLine: i + 1, Column: 1, Commits: n, Values: map[string]int{format.Complexity: i}})
	}
	return r
}

func noLink(string, int) string { return "" }

func TestFunctionsOf(t *testing.T) {
	report := withCommits(2, 20, 1, 0, 2, 3, 2)
	problem := func(line int, reason *format.Accepted) format.Problem {
		return format.Problem{Places: []format.Place{{File: "a.go", FirstLine: line, Column: 1, Function: new("x"), Accepted: reason}}}
	}
	report.Problems = []format.Problem{problem(2, nil), problem(6, &format.Accepted{}), {Places: []format.Place{{File: "a.go", FirstLine: 1, Column: 1}}}}
	report.Functions[2].Values = nil
	f := functionsOf(report, "a.go", noLink)
	got := ""
	for _, top := range f.Top {
		got += fmt.Sprintf("%s %d, bad %t, complexity %d %t, wide %g\n", top.Name, top.Commits, top.Bad, top.Complexity, top.Measured, top.Width)
	}
	if want := `f2 20, bad true, complexity 0 false, wide 85
f6 3, bad false, complexity 5 true, wide 12.8
f1 2, bad false, complexity 0 true, wide 8.5
f5 2, bad false, complexity 4 true, wide 8.5
f7 2, bad false, complexity 6 true, wide 8.5
`; got != want {
		t.Errorf("got %s", got)
	}
	if f.Rest != 2 || f.Most != 1 {
		t.Errorf("%d more, at most %d", f.Rest, f.Most)
	}
	if few := functionsOf(withCommits(0, 1), "a.go", noLink); len(few.Top) != 1 || few.Rest != 1 || few.Most != 0 {
		t.Errorf("got %+v", few)
	}
}

func TestNoFunctionsOf(t *testing.T) {
	old := withCommits(1)
	old.Format = 4
	for name, report := range map[string]*format.Report{"too old to know": old, "none changed": withCommits(0, 0), "no functions": withCommits()} {
		if got := functionsOf(report, "a.go", noLink); got != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestFunctionsOnPage(t *testing.T) {
	report := withCommits(3, 1)
	report.Functions[1].Name = "<b>"
	for link, want := range map[string]string{"": "<span class=\"function\"><code>&lt;b&gt;</code>", "https://example.com/a.go#L1": `<a href="https://example.com/a.go#L1"><code>&lt;b&gt;</code></a>`} {
		var page strings.Builder
		if err := templates.ExecuteTemplate(&page, "file.html", filePage{Functions: functionsOf(report, "a.go", func(string, int) string { return link })}); err != nil {
			t.Fatal(err)
		}
		if got := page.String(); !strings.Contains(got, want) || !strings.Contains(got, `aria-label="1 commit"`) || strings.Contains(got, "style=") {
			t.Errorf("no %q in %s", want, got)
		}
	}
}
