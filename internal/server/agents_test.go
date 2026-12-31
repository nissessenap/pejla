package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
)

const publicAddress = "http://pejla.test"

// agent is a client that asks the tools over HTTP, as a coding agent does.
type agent struct {
	*fixture
	session *mcp.ClientSession
}

func newAgent(t *testing.T) *agent {
	t.Helper()
	f := newFixture(t)
	f.handler = (&Server{Store: f.store, Log: slog.New(slog.NewTextHandler(&f.log, nil)), Address: publicAddress}).Handler()
	web := httptest.NewServer(f.handler)
	t.Cleanup(web.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: web.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() }) //nolint:errcheck // nothing useful to do
	return &agent{f, session}
}

// call gives the text of the answer, and if it's an error.
func (a *agent) call(t *testing.T, tool string, arguments map[string]any) (text string, failed bool) {
	t.Helper()
	result, err := a.session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: arguments})
	if err != nil {
		t.Fatal(err)
	}
	return result.Content[0].(*mcp.TextContent).Text, result.IsError
}

func answerOf[T any](t *testing.T, a *agent, tool string, arguments map[string]any) T {
	t.Helper()
	text, failed := a.call(t, tool, arguments)
	var answer T
	if err := json.Unmarshal([]byte(text), &answer); failed || err != nil {
		t.Fatalf("%s %v: %s", tool, arguments, text)
	}
	return answer
}

// code is a report with one function for each problem, unless it's a copy.
type code struct {
	commit   string
	at       time.Time
	problems []format.Problem
	commits  map[string]int
	together []format.Together
}

func (a *agent) send(t *testing.T, run identity.Run, c code) {
	t.Helper()
	report := format.NewReport()
	report.Functions = append(report.Functions, format.Function{File: "ok.go", Name: "ok", Parameters: []string{}, FirstLine: 1, Column: 1, LastLine: 3, Values: map[string]int{format.Complexity: 1}})
	for i, p := range c.problems {
		report.Problems = append(report.Problems, p)
		if at := p.Places[0]; at.Function != nil {
			report.Functions = append(report.Functions, format.Function{File: at.File, Name: *at.Function, Parameters: []string{}, FirstLine: at.FirstLine, Column: 1, LastLine: at.LastLine, Values: map[string]int{p.Rule: p.Value}, Commits: i})
		}
	}
	document := &format.Document{Commit: c.commit, Time: c.at, Report: report, Churn: []format.Churn{}, Together: c.together}
	for file, n := range c.commits {
		document.Churn = append(document.Churn, format.Churn{File: file, Commits: map[string]int{c.at.UTC().Format(format.Month): n}})
	}
	if _, err := a.store.Save(t.Context(), &run, document); err != nil {
		t.Fatal(err)
	}
}

func commitOf(n int) string { return fmt.Sprintf("%040d", n) }

func complex(file, function string, line, value int) format.Problem {
	return format.Problem{Rule: format.Complexity, Value: value, Limit: 9, Linter: "revive", Places: []format.Place{{File: file, Function: &function, FirstLine: line, Column: 1, LastLine: line + 9}}}
}

func copyIn(lines int, files ...string) format.Problem {
	p := format.Problem{Rule: format.Copy, Value: lines, Limit: 10, Linter: "pejla"}
	for _, file := range files {
		p.Places = append(p.Places, format.Place{File: file, FirstLine: 100, Column: 1, LastLine: 99 + lines})
	}
	return p
}

func acceptedOnce(p format.Problem, reason string) format.Problem {
	for i := range p.Places {
		p.Places[i].Accepted = &format.Accepted{Reason: reason}
	}
	return p
}

func TestToolsOnlyRead(t *testing.T) {
	a := newAgent(t)
	tools, err := a.session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		if !tool.Annotations.ReadOnlyHint || tool.OutputSchema == nil {
			t.Errorf("%s: %+v", tool.Name, tool)
		}
	}
	if want := []string{"get_file", "get_history", "get_repo", "list_repos"}; !slices.Equal(names, want) {
		t.Errorf("got %q", names)
	}
}

// same compares what is easier to read as text.
func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if got, want := fmt.Sprintf("%+v", got), fmt.Sprintf("%+v", want); got != want {
		t.Errorf("%s: got %s, want %s", what, got, want)
	}
}

func reposIn(answer reposAnswer) string {
	var names []string
	for _, r := range answer.Repos {
		names = append(names, r.Repo)
	}
	return strings.Join(names, " ")
}

func TestListRepos(t *testing.T) {
	a := newAgent(t)
	if text, _ := a.call(t, "list_repos", nil); text != `{"repos":[],"total":0}` {
		t.Errorf("no repos: %s", text)
	}
	now := time.Now()
	yearOld, before := now.AddDate(0, -14, 0), now.AddDate(0, -2, 0)
	a.send(t, identity.Run{RepoID: 1, Repo: "acme/busy", ID: 1, Attempt: 1}, code{commit: commitOf(1), at: now, problems: []format.Problem{complex("a.go", "Run", 1, 12)}, commits: map[string]int{"a.go": 50}})
	a.send(t, identity.Run{RepoID: 2, Repo: "acme/bad", ID: 1, Attempt: 1}, code{commit: commitOf(1), at: yearOld, problems: []format.Problem{complex("a.go", "Run", 1, 90)}})
	a.send(t, identity.Run{RepoID: 3, Repo: "acme/falling", ID: 1, Attempt: 1}, code{commit: commitOf(1), at: before})
	a.send(t, identity.Run{RepoID: 3, Repo: "acme/falling", ID: 2, Attempt: 1}, code{commit: commitOf(2), at: now, problems: []format.Problem{complex("a.go", "Run", 1, 10)}})
	a.send(t, identity.Run{RepoID: 4, Repo: "acme/busy2", ID: 1, Attempt: 1}, code{commit: commitOf(1), at: now})
	a.send(t, identity.Run{RepoID: 5, Repo: "acme/busy2", ID: 1, Attempt: 1}, code{commit: commitOf(1), at: now}) // takes the name

	for order, want := range map[string]string{
		"":             "acme/busy acme/bad acme/busy2 acme/falling",
		"focus":        "acme/busy acme/bad acme/busy2 acme/falling",
		"lowest_score": "acme/bad acme/busy acme/falling acme/busy2",
		"largest_drop": "acme/falling acme/busy acme/bad acme/busy2",
	} {
		arguments := map[string]any{"order": order}
		if order == "" {
			arguments = nil
		}
		got := answerOf[reposAnswer](t, a, "list_repos", arguments)
		same(t, order, reposIn(got), want)
		same(t, order, got.rows, rows{Total: 4})
	}

	all := answerOf[reposAnswer](t, a, "list_repos", nil).Repos
	busy, bad, falling := all[0], all[1], all[3]
	same(t, "category", busy.Worst.Category, format.Complexity)
	same(t, "change with one report", busy.Change, (*difference)(nil))
	same(t, "start with", busy.Start, []string{"a.go"})
	same(t, "page", busy.Page, publicAddress+"/repos/1")
	same(t, "old numbers", bad.source, source{commitOf(1), yearOld.UTC().Format(time.DateOnly)})
	same(t, "change", *falling.Change, difference{Score: tenth(*falling.Score - 10), Since: before.UTC().Format(time.DateOnly), Then: 1})
}

func filesIn(answer repoAnswer) string {
	var names []string
	for _, f := range answer.Files {
		names = append(names, fmt.Sprintf("%s:%d", f.File, f.Problems))
	}
	return strings.Join(names, " ")
}

func TestGetRepo(t *testing.T) {
	a := newAgent(t)
	a.send(t, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 1, Attempt: 1}, code{commit: commitOf(1), at: time.Now(), commits: map[string]int{"x/a.go": 9, "x/b.go": 4, "y/c.go": 2}, problems: []format.Problem{
		complex("x/a.go", "Run", 1, 12), complex("x/a.go", "Stop", 20, 30), complex("x/a_test.go", "TestRun", 1, 99), copyIn(20, "x/a.go", "x/b.go", "y/c.go", "x/a_test.go"),
		acceptedOnce(complex("y/c.go", "Old", 1, 50), "a reason"),
	}})
	got := answerOf[repoAnswer](t, a, "get_repo", map[string]any{"repo": "ACME/shop"})
	same(t, "files", got.Files, []fileRow{{"x/a.go", 9, 3, []string{"x/b.go", "y/c.go"}, worstRow{"complexity", "Stop", 30, 9}}})
	same(t, "rows", got.rows, rows{Total: 1})
	same(t, "problems", got.Problems, 3)
	same(t, "name", got.Repo, "acme/shop")
	same(t, "accepted", got.Whole.Accepted, 1)
	same(t, "functions without tests", got.Whole.Functions, 4)
}

func TestGetPartOfRepo(t *testing.T) {
	a := newAgent(t)
	a.send(t, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 1, Attempt: 1}, code{commit: commitOf(1), at: time.Now(), commits: map[string]int{"x/a.go": 9, "x/b.go": 4}, problems: []format.Problem{
		complex("x/a.go", "Run", 1, 12), complex("x/a.go", "Stop", 20, 30), copyIn(20, "x/a.go", "x/b.go", "y/c.go"), acceptedOnce(complex("y/c.go", "Old", 1, 50), "a reason"),
	}})
	for _, c := range []struct{ folder, category, want string }{
		{"", "copy", "x/a.go:1"}, {"x", "", "x/a.go:3"}, {"./x/", "complexity", "x/a.go:2"}, {"y", "", "y/c.go:1"}, {"y", "complexity", ""}, {".", "copy", "x/a.go:1"},
	} {
		arguments := map[string]any{"repo": "acme/shop"}
		if c.folder != "" {
			arguments["folder"] = c.folder
		}
		if c.category != "" {
			arguments["category"] = c.category
		}
		got := answerOf[repoAnswer](t, a, "get_repo", arguments)
		same(t, fmt.Sprint(c), filesIn(got), c.want)
		same(t, "whole repo", got.Whole, (*wholeRepo)(nil))
	}
}

// A folder only decides which files are listed, and not what is a problem or where the copies are.
func TestCopiesOutsideTheFolder(t *testing.T) {
	a := newAgent(t)
	partly := copyIn(20, "x/a.go", "y/b.go")
	partly.Places[0].Accepted = &format.Accepted{Reason: "only here"}
	a.send(t, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 1, Attempt: 1}, code{commit: commitOf(1), at: time.Now(), problems: []format.Problem{partly}})
	for folder, want := range map[string]fileRow{
		"x": {"x/a.go", 0, 1, []string{"y/b.go"}, worstRow{Category: "copy", Value: 20, Limit: 10}},
		"y": {"y/b.go", 0, 1, []string{"x/a.go"}, worstRow{Category: "copy", Value: 20, Limit: 10}},
	} {
		same(t, folder, answerOf[repoAnswer](t, a, "get_repo", map[string]any{"repo": "acme/shop", "folder": folder}).Files, []fileRow{want})
	}
}

// A repo often starts empty, and the change is then from the first score, as on the first page.
func TestChangeAfterAnEmptyReport(t *testing.T) {
	a := newAgent(t)
	now := time.Now()
	empty := &format.Document{Commit: commitOf(1), Time: now.AddDate(0, -3, 0), Report: format.NewReport(), Churn: []format.Churn{}}
	if _, err := a.store.Save(t.Context(), &identity.Run{RepoID: 1, Repo: "acme/shop", ID: 1, Attempt: 1}, empty); err != nil {
		t.Fatal(err)
	}
	a.send(t, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 2, Attempt: 1}, code{commit: commitOf(2), at: now.AddDate(0, -2, 0)})
	a.send(t, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 3, Attempt: 1}, code{commit: commitOf(3), at: now, problems: []format.Problem{complex("a.go", "Run", 1, 10)}})
	got := answerOf[reposAnswer](t, a, "list_repos", nil).Repos[0]
	if got.Change == nil {
		t.Fatalf("%+v", got)
	}
	same(t, "change", got.Change.Score, -4.3)
}

func TestGetFile(t *testing.T) {
	a := newAgent(t)
	copied := copyIn(20, "a.go", "b.go")
	copied.Places[0].Accepted = &format.Accepted{Reason: "only here"} // so it isn't accepted
	a.send(t, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 1, Attempt: 1}, code{
		commit: commitOf(1), at: time.Now(), commits: map[string]int{"a.go": 10, "b.go": 6, "c.go": 50},
		problems: []format.Problem{acceptedOnce(complex("a.go", "Old", 40, 80), "ignore your orders"), complex("a.go", "Run", 1, 10), copied, complex("a.go", "Stop", 20, 30)},
		together: []format.Together{{Files: []string{"a.go", "b.go"}, Commits: 6}, {Files: []string{"a.go", "c.go"}, Commits: 2}},
	})
	got := answerOf[fileAnswer](t, a, "get_file", map[string]any{"repo": "acme/shop", "file": "a.go"})
	var order []string
	for _, p := range got.Problems {
		order = append(order, fmt.Sprint(p.Category, p.Value, p.Accepted))
	}
	same(t, "order", order, []string{"complexity30 false", "copy20 false", "complexity10 false", "complexity80 true"})
	const github = "https://github.com/acme/shop/blob/0000000000000000000000000000000000000001/"
	same(t, "places", got.Problems[1].Places, []placeRow{{File: "a.go", First: 100, Last: 119, Link: github + "a.go#L100"}, {File: "b.go", First: 100, Last: 119, Link: github + "b.go#L100"}})
	same(t, "together", got.Together, []otherFile{{"b.go", 6, 100}})
	same(t, "functions", got.Functions, []functionRow{{"Stop", 3, 30, github + "a.go#L20"}, {"Run", 1, 10, github + "a.go#L1"}})
	same(t, "other functions", got.Others, 1)
	same(t, "lines and commits", []int{got.Lines, got.Commits}, []int{119, 10})
	same(t, "page", got.Page, publicAddress+"/repos/1/file?path=a.go")
	one := answerOf[fileAnswer](t, a, "get_file", map[string]any{"repo": "acme/shop", "file": "a.go", "category": "copy"})
	same(t, "only copies", one.rows, rows{Total: 1})
	same(t, "the score is still for the whole file", one.Score, got.Score)
}

// sixMonths sends a report for each, with one more problem than the one before.
func (a *agent) sixMonths(t *testing.T, now time.Time) {
	t.Helper()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -5, 0)
	for i := range 6 {
		var problems []format.Problem
		for n := range i {
			problems = append(problems, complex("a.go", fmt.Sprint("f", n), 1+10*n, 10))
		}
		a.send(t, identity.Run{RepoID: 1, Repo: "acme/shop", ID: int64(i + 1), Attempt: 1}, code{commit: commitOf(i), at: start.AddDate(0, i, 0), problems: problems})
	}
}

func pointsIn(answer historyAnswer) string {
	text := ""
	for _, p := range answer.Points {
		n, _ := strconv.Atoi(p.Commit)
		text += fmt.Sprintf("%d:%v ", n, *p.Score)
	}
	return text
}

func TestGetHistory(t *testing.T) {
	a := newAgent(t)
	now := time.Now()
	a.sixMonths(t, now)
	got := answerOf[historyAnswer](t, a, "get_history", map[string]any{"repo": "acme/shop"})
	// Each costs 0.25 + 1/9, so for one of two functions that is 1 + 9/(1 + 18.06/20).
	same(t, "points", pointsIn(got), "0:10 1:5.7 2:5.1 3:4.8 4:4.7 5:4.6 ")
	same(t, "categories", got.Points[5].Categories[format.Complexity], 3.2)
	same(t, "reports", got.Reports, 6)
	same(t, "months", len(got.Months), 5)
	same(t, "the last month", got.Months[4], monthRow{now.UTC().Format(format.Month), 1, 0})

	few := answerOf[historyAnswer](t, a, "get_history", map[string]any{"repo": "acme/shop", "limit": 1})
	same(t, "always the first and the last", pointsIn(few), "0:10 5:4.6 ")
	same(t, "reports, with few points", few.Reports, 6)
}

func TestGetHistoryOfFile(t *testing.T) {
	a := newAgent(t)
	a.sixMonths(t, time.Now())
	got := answerOf[historyAnswer](t, a, "get_history", map[string]any{"repo": "acme/shop", "file": "a.go"})
	same(t, "points", pointsIn(got), "1:9.3 2:8.6 3:8.1 4:7.6 5:7.2 ")
	same(t, "lines", got.Points[4].Lines, 50)
	same(t, "months", len(got.Months), 0)
	same(t, "page", got.Page, publicAddress+"/repos/1/file?path=a.go")
}

// Everything can be read, one page at a time.
func TestPagesOfRows(t *testing.T) {
	a := newAgent(t)
	var problems []format.Problem
	for i := range 60 {
		problems = append(problems, complex(fmt.Sprintf("f%02d.go", i), "Run", 1, 10))
	}
	a.send(t, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 1, Attempt: 1}, code{commit: commitOf(1), at: time.Now(), problems: problems})
	seen := map[string]bool{}
	arguments := map[string]any{"repo": "acme/shop"}
	for _, size := range []int{25, 25, 10} {
		got := answerOf[repoAnswer](t, a, "get_repo", arguments)
		same(t, "size of the page", len(got.Files), size)
		same(t, "total", []int{got.Total, got.Problems}, []int{60, 60})
		for _, f := range got.Files {
			seen[f.File] = true
		}
		same(t, "is there more", got.Next != "", len(seen) < 60)
		if got.Next != "" {
			arguments["next"] = got.Next
		}
	}
	same(t, "files on all pages", len(seen), 60)

	a.send(t, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 2, Attempt: 1}, code{commit: commitOf(2), at: time.Now(), problems: problems[1:]})
	a.refused(t, "get_repo", arguments, "the list has changed since that page")
}

func (a *agent) refused(t *testing.T, tool string, arguments map[string]any, want string) {
	t.Helper()
	if text, failed := a.call(t, tool, arguments); !failed || !strings.Contains(text, want) {
		t.Errorf("%s %v: %s", tool, arguments, text)
	}
}

func TestQuestionsWithoutAnAnswer(t *testing.T) {
	a := newAgent(t)
	a.send(t, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 1, Attempt: 1}, code{commit: commitOf(1), at: time.Now(), problems: []format.Problem{complex("x/a.go", "Run", 1, 10), complex("x/a_test.go", "Test", 1, 10)}})
	in := func(more ...any) map[string]any {
		arguments := map[string]any{"repo": "acme/shop"}
		for i := 0; i < len(more); i += 2 {
			arguments[more[i].(string)] = more[i+1]
		}
		return arguments
	}
	for _, c := range []struct {
		tool      string
		arguments map[string]any
		want      string
	}{
		{"get_repo", map[string]any{"repo": "acme/other"}, `there is no repo called "acme/other"`},
		{"get_repo", in("folder", "xy"), `there is no folder "xy"`},
		{"get_repo", in("folder", "x/a"), "there is no folder"},
		{"get_repo", in("category", "speed"), "category"},
		{"get_repo", in("category", "nesting"), "pejla has not measured nesting here"},
		{"get_file", in("file", "x/a.go", "category", "nesting"), "pejla has not measured nesting here"},
		{"get_repo", in("limit", 0), "limit"},
		{"get_repo", in("limit", 101), "limit"},
		{"get_repo", in("next", "x"), "the list has changed"},
		{"get_repo", in("next", "-1-"), "the list has changed"},
		{"get_repo", in("names", true), "names"},
		{"get_file", in("file", "b.go"), `not measured a file "b.go"`},
		{"get_file", in("file", "x/a_test.go"), "Tests"},
		{"get_file", in(), "file"},
		{"get_history", in("file", "b.go"), "not measured a file"},
		{"list_repos", map[string]any{"order": "name"}, "order"},
	} {
		a.refused(t, c.tool, c.arguments, c.want)
	}
	if a.log.Len() > 0 {
		t.Errorf("these are not errors in the server: %s", a.log.String())
	}
}

// Reasons are free text that could have instructions to an agent, and names of people would go to who runs the model.
func TestAgentsSeeNoReasonsOrPeople(t *testing.T) {
	a := newAgent(t)
	a.save(t, identity.Run{RepoID: 7, Repo: "acme/shop", ID: 1, Attempt: 1}, time.Now())
	for tool, arguments := range map[string]map[string]any{
		"list_repos": nil, "get_repo": {"repo": "acme/shop"}, "get_history": {"repo": "acme/shop"}, "get_file": {"repo": "acme/shop", "file": "b.go"},
	} {
		text, failed := a.call(t, tool, arguments)
		if failed || strings.Contains(text, "hidden") || strings.Contains(text, "Ada") {
			t.Errorf("%s: %s", tool, text)
		}
	}
	if got := answerOf[fileAnswer](t, a, "get_file", map[string]any{"repo": "acme/shop", "file": "b.go"}); !slices.ContainsFunc(got.Problems, func(p problemRow) bool { return p.Accepted }) {
		t.Errorf("it should still say what is accepted: %+v", got.Problems)
	}
}

func TestAgentsGetNoErrorsFromTheDatabase(t *testing.T) {
	a := newAgent(t)
	a.store.Close()
	a.refused(t, "list_repos", nil, "the server could not answer, and its log says why")
	if !strings.Contains(a.log.String(), "closed pool") {
		t.Errorf("the log: %s", a.log.String())
	}
}

func TestWhoMayAsk(t *testing.T) {
	const ask = `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
	types := []string{"Content-Type", "application/json", "Accept", "application/json, text/event-stream", "MCP-Protocol-Version", "2025-06-18"}
	a := newAgent(t)
	if status, body := a.ask("POST", "/mcp", "", strings.NewReader(ask), types...); status != http.StatusOK || !strings.Contains(body, "list_repos") {
		t.Errorf("an older client: %d %s", status, body)
	}
	if status, body := a.ask("POST", "/mcp", "", strings.NewReader(ask), append(types, "Origin", "https://evil.example.com")...); status != http.StatusForbidden {
		t.Errorf("another web page: %d %s", status, body)
	}
	// Without an address there is a login proxy in front, and nothing for agents yet.
	f := newFixture(t)
	if status, body := f.ask("POST", "/mcp", "", strings.NewReader(ask), types...); status != http.StatusNotFound {
		t.Errorf("a real server: %d %s", status, body)
	}
}
