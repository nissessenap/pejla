package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/score"
)

func (f *fixture) save(t *testing.T, run identity.Run, at time.Time) {
	t.Helper()
	f.saveCommit(t, run, "0123456789012345678901234567890123456789", at)
}

func (f *fixture) saveCommit(t *testing.T, run identity.Run, commit string, at time.Time) {
	t.Helper()
	month := time.Now().UTC().Format(format.Month)
	const evil = `<script>alert(1)</script>`
	text := fmt.Sprintf(`{"commit": %[4]q, "time": %[1]q,
"report": {"format": 7, "linters": [], "limits": [], "skipped": [],
"functions": [{"file": "shop/a#b?.go", "name": %[2]q, "parameters": [], "first_line": 10, "column": 1, "last_line": 90, "values": {"complexity": 18}},
  {"file": "b.go", "name": "ok", "parameters": [], "first_line": 1, "column": 1, "last_line": 2, "values": {"complexity": 9}}],
"problems": [
  {"rule": "complexity", "value": 18, "limit": 9, "linter": "revive", "places": [{"file": "shop/a#b?.go", "function": %[2]q, "first_line": 10, "column": 1, "last_line": 90}]},
  {"rule": "nesting", "value": 5, "limit": 4, "linter": "revive", "places": [{"file": "shop/a#b?.go", "function": %[2]q, "first_line": 10, "column": 1, "last_line": 90, "line": 33}]},
  {"rule": "complexity", "value": 9, "limit": 9, "linter": "revive", "places": [{"file": "b.go", "function": "ok", "first_line": 1, "column": 1, "last_line": 2, "accepted": {"reason": "hidden", "general": false}}]},
  {"rule": "copy", "value": 12, "limit": 10, "linter": "pejla", "places": [
    {"file": "b.go", "first_line": 1, "column": 1, "last_line": 12, "accepted": {"reason": %[2]q, "general": false}}, {"file": "shop/a#b?.go", "first_line": 30, "column": 1, "last_line": 41}]}]},
"churn": [{"file": "shop/a#b?.go", "commits": {%[3]q: 7}}],
"people": [{"file": "shop/a#b?.go", "commits": {"Ada": 2, %[2]q: 5}}]}`, at.Format(time.RFC3339), evil, month, commit)
	document, err := format.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Save(t.Context(), &run, document); err != nil {
		t.Fatal(err)
	}
}

// look gets a page, and checks what should be in it and what shouldn't.
func (f *fixture) look(t *testing.T, path string, want, not []string) {
	t.Helper()
	status, body := f.ask("GET", path, "", nil)
	if status != http.StatusOK {
		t.Fatalf("%s: %d %s", path, status, body)
	}
	for _, w := range want {
		if !strings.Contains(body, w) {
			t.Errorf("%s: no %q in\n%s", path, w, body)
		}
	}
	for _, n := range append(not, "<script", "ZgotmplZ") {
		if strings.Contains(body, n) {
			t.Errorf("%s: %q should not be in\n%s", path, n, body)
		}
	}
}

func TestPages(t *testing.T) {
	f := newFixture(t)
	f.look(t, "/", []string{"No repo has sent a report yet"}, []string{"<table"})
	f.save(t, identity.Run{RepoID: 7, Repo: "acme/shop", ID: 1, Attempt: 1}, time.Now())
	f.look(t, "/", []string{`<a href="/repos/7">acme/shop</a>`, "Worst in Complexity", "<code>shop/a#b?.go</code>"}, []string{"Old numbers", "<code>b.go</code>"})
	const github = "https://github.com/acme/shop/blob/0123456789012345678901234567890123456789/"
	f.look(t, "/repos/7", []string{
		"2 functions in commit", "</code> has complexity 18", "3 problems, 7 commits in 12 months", "Complexity 18</strong>, should be below 9", "1 accepted problem is not listed", "should be below 4, see line 33",
		`href="` + github + `shop/a%23b%3F.go#L10"`, "line 10 &lt;script&gt;alert(1)&lt;/script&gt;",
		"b.go:1-12", "accepted: &lt;script&gt;",
	}, []string{"hidden", "Old numbers"})

	if _, body := f.ask("GET", "/repos/7", "", nil); strings.Count(body, "line 10 ") != 1 {
		t.Errorf("the two problems of the function are not together:\n%s", body)
	}

	// Another repo takes the name, so there is nothing to link to.
	f.save(t, identity.Run{RepoID: 8, Repo: "acme/shop", ID: 2, Attempt: 1}, time.Now().AddDate(0, 0, -31))
	f.look(t, "/", []string{"Repo 7, whose name another repo has now", "Old numbers"}, nil)
	f.look(t, "/repos/7", []string{"Repo 7, whose name"}, []string{"github.com"})
	f.look(t, "/repos/8", []string{"Has the repo stopped sending?"}, nil)
}

func TestNoScripts(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"/", "/style.css", "/sora.woff2"} {
		answer := httptest.NewRecorder()
		f.handler.ServeHTTP(answer, httptest.NewRequest("GET", path, nil))
		if policy := answer.Header().Get("Content-Security-Policy"); !strings.HasPrefix(policy, "default-src 'none'; style-src 'self'; font-src 'self';") {
			t.Errorf("%s: %d, policy %q", path, answer.Code, policy)
		}
	}
}

func TestFont(t *testing.T) {
	f := newFixture(t)
	answer := httptest.NewRecorder()
	f.handler.ServeHTTP(answer, httptest.NewRequest("GET", "/sora.woff2", nil))
	if kind := answer.Header().Get("Content-Type"); answer.Code != http.StatusOK || kind != "font/woff2" || !strings.HasPrefix(answer.Body.String(), "wOF2") {
		t.Errorf("%d, %s", answer.Code, kind)
	}
}

func TestWorstOf(t *testing.T) {
	at := []format.Place{{File: "a.go", FirstLine: 1, Function: new("Run")}}
	long, deep := format.Problem{Rule: format.Length, Value: 90, Limit: 80, Places: at}, format.Problem{Rule: format.Nesting, Value: 8, Limit: 4, Places: at}
	copied := format.Problem{Rule: format.Copy, Value: 99, Limit: 10, Places: at}
	for _, c := range []struct {
		problems []format.Problem
		want     worst
	}{
		{[]format.Problem{long, deep}, worst{"Run", "nesting 8"}}, {[]format.Problem{long}, worst{"Run", "length 90"}}, {[]format.Problem{long, deep, copied}, worst{"", "Copy 99"}},
	} {
		if got := *worstOf(c.problems); got != c.want {
			t.Errorf("got %+v, want %+v", got, c.want)
		}
	}
}

// The first ones are next to the map, and only those that someone changes have a number on it.
func TestAddFiles(t *testing.T) {
	var toFix []score.File
	for i := range numbered + 2 {
		toFix = append(toFix, score.File{Name: fmt.Sprintf("a/b/%d.go", i), Commits: 9 - i, Problems: []format.Problem{{Rule: format.FileLength, Value: 1000, Limit: 1000, Places: []format.Place{{}}}}})
	}
	toFix[4].Commits = 0
	describe := func(toFix []score.File) string {
		var d details
		d.addFiles(7, toFix, func(string, int) string { return "" })
		got := ""
		for _, f := range d.First {
			got += fmt.Sprintf("%d %s %s, on the map %d\n", f.Place, f.Folder, f.Base, f.Number)
		}
		return got + fmt.Sprintf("and %d from %d", len(d.Rest), d.RestFrom)
	}
	if got, want := describe(toFix), `1 a/b/ 0.go, on the map 1
2 a/b/ 1.go, on the map 2
3 a/b/ 2.go, on the map 3
4 a/b/ 3.go, on the map 4
5 a/b/ 4.go, on the map 0
and 2 from 6`; got != want {
		t.Errorf("got %s", got)
	}
	if got, want := describe(toFix[:1]), "1 a/b/ 0.go, on the map 1\nand 0 from 2"; got != want {
		t.Errorf("one file: %s", got)
	}
}

func TestPageErrors(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"/repos/1", "/repos/x", "/repos/", "/repos/99999999999999999999"} {
		if status, _ := f.ask("GET", path, "", nil); status != http.StatusNotFound {
			t.Errorf("%s: %d", path, status)
		}
	}
	f.store.Close()
	for _, path := range []string{"/", "/repos/1"} {
		if status, body := f.ask("GET", path, "", nil); status != http.StatusInternalServerError || strings.Contains(body, "pool") {
			t.Errorf("%s without a database: %d %s", path, status, body)
		}
	}
}

func TestScoreText(t *testing.T) {
	for score, want := range map[float64]string{10: "10", 9.99: "9.9", 5.54: "5.5", 1.04: "1.0"} {
		if got := scoreText(score, true); got != want {
			t.Errorf("%v: %s", score, got)
		}
	}
	if got := scoreText(3, false); got != "–" {
		t.Error(got)
	}
}

// All of these start on line 1, but are not the same.
func TestGroupedWithoutName(t *testing.T) {
	var problems []format.Problem
	for _, at := range []format.Place{{Column: 1}, {Column: 16, Function: new("")}, {Column: 16, Function: new("")}, {Column: 99, Function: new("")}} {
		at.File, at.FirstLine = "a.ts", 1
		problems = append(problems, format.Problem{Places: []format.Place{at}})
	}
	groups := grouped(problems, func(string, int) string { return "" })
	if len(groups) != 3 || len(groups[1].Problems) != 2 || groups[0].Places[0].Name != "line 1" || groups[1].Places[0].Name != "line 1 (no name, column 16)" {
		t.Errorf("got %+v", groups)
	}
}
