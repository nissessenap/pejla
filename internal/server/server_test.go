package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/githubtest"
	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/pgtest"
	"github.com/NissesSenap/pejla/internal/store"
)

// valid is for the commit in githubtest's claims.
const valid = `{"commit": "0123456789012345678901234567890123456789", "time": "2026-12-27T20:43:51Z", "report": {"format": 7, "linters": [], "limits": [],
"functions": [{"file": "a.go", "name": "secretName", "parameters": [], "first_line": 1, "column": 1, "last_line": 2, "values": {}}],
"problems": [], "skipped": []}, "churn": []}`

type fixture struct {
	github   *githubtest.Issuer
	store    *store.Store
	handler  http.Handler
	database string
	log      bytes.Buffer
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{github: githubtest.New(t), database: pgtest.Database(t)}
	var err error
	if f.store, err = store.Open(t.Context(), f.database, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.store.Close)
	rules := identity.Rules{Address: githubtest.Address, Owners: []int64{42}, Branch: "main"}
	f.handler = (&Server{
		Identity: identity.New(rules, f.github.URL, http.DefaultTransport), Store: f.store, Log: slog.New(slog.NewTextHandler(&f.log, nil)),
	}).Handler()
	return f
}

func (f *fixture) ask(method, path, token string, body io.Reader, headers ...string) (int, string) {
	request := httptest.NewRequest(method, path, body)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	answer := httptest.NewRecorder()
	f.handler.ServeHTTP(answer, request)
	return answer.Code, answer.Body.String()
}

func zipped(t *testing.T, text io.Reader) *bytes.Buffer {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := io.Copy(w, text); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &b
}

func TestReport(t *testing.T) {
	f := newFixture(t)
	token := f.github.Sign(t, f.github.Claims(nil))
	status, body := f.ask("PUT", "/api/v1/report", token, zipped(t, strings.NewReader(valid)), "Content-Encoding", "gzip")
	if status != http.StatusNoContent || body != "" {
		t.Fatalf("%d %s", status, body)
	}
	if got := pgtest.Rows(t, f.database, "SELECT name || (document->'report'->'functions'->0->>'name') FROM repos JOIN reports ON id = repo_id"); len(got) != 1 || got[0] != "acme/shopsecretName" {
		t.Errorf("stored %q", got)
	}
	log := f.log.String()
	if !strings.Contains(log, "repo=acme/shop") || strings.Count(log, "\n") != 1 {
		t.Errorf("want one line about the report: %s", log)
	}
	if strings.Contains(log, "secretName") || strings.Contains(log, token) {
		t.Errorf("the log has more than it should: %s", log)
	}
}

func TestReportErrors(t *testing.T) {
	f := newFixture(t)
	good := f.github.Sign(t, f.github.Claims(nil))
	branch := f.github.Sign(t, f.github.Claims(map[string]any{"ref": "refs/heads/work"}))
	otherCommit := f.github.Sign(t, f.github.Claims(map[string]any{"sha": strings.Repeat("a", 40)}))
	text := func(s string) io.Reader { return zipped(t, strings.NewReader(s)) }
	large := func() io.Reader { return io.LimitReader(spaces{}, maxReport+1) }
	unread := io.NopCloser(untouched{t}) // the token comes first
	for name, c := range map[string]struct {
		token  string
		body   io.Reader
		status int
		want   string
	}{
		"no token":          {"", unread, 401, "the token is not valid"},
		"bad token":         {"x", unread, 401, "the token is not valid"},
		"branch":            {branch, unread, 403, "only the branch main"},
		"other commit":      {otherCommit, text(valid), 400, "and the token for aaaa"},
		"not gzip":          {good, strings.NewReader(valid), 400, "invalid report: gzip"},
		"cut off":           {good, io.LimitReader(text(valid), 100), 400, "unexpected EOF"},
		"code":              {good, text(strings.Replace(valid, `"commit"`, `"secretName": 1, "commit"`, 1)), 400, `unknown field \"secretName\"`},
		"zero byte":         {good, text(strings.Replace(valid, "secretName", `\u0000`, 1)), 400, "zero byte"},
		"large and empty":   {good, &emptyZips{one: zipped(t, strings.NewReader("")).Bytes()}, 413, "the report is over 64 MB"},
		"large when undone": {good, zipped(t, large()), 413, "the report is over 64 MB"},
	} {
		t.Run(name, func(t *testing.T) {
			f.log.Reset()
			status, body := f.ask("PUT", "/api/v1/report", c.token, c.body, "Content-Encoding", "gzip")
			if status != c.status || !strings.HasPrefix(body, `{"error":"`) || !strings.Contains(body, c.want) {
				t.Errorf("got %d %s, want %d and %q", status, body, c.status, c.want)
			}
			if log := f.log.String(); strings.Count(log, "\n") != 1 || strings.Contains(log, "secretName") {
				t.Errorf("log: %s", log)
			}
		})
	}
	if status, body := f.ask("PUT", "/api/v1/report", good, strings.NewReader(valid)); status != 400 || !strings.Contains(body, "gzip") {
		t.Errorf("not compressed: %d %s", status, body)
	}
	if got := pgtest.Rows(t, f.database, "SELECT id::text FROM repos"); len(got) > 0 {
		t.Errorf("stored %q", got)
	}

	f.store.Close()
	status, body := f.ask("PUT", "/api/v1/report", good, text(valid), "Content-Encoding", "gzip")
	if status != 500 || body != "{\"error\":\"the server could not store the report\"}\n" {
		t.Errorf("no database: %d %s", status, body)
	}
}

// spaces is text without end.
type spaces struct{}

func (spaces) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}
	return len(p), nil
}

// emptyZips never ends, and there is nothing in it when gzip is undone.
type emptyZips struct{ one, left []byte }

func (e *emptyZips) Read(p []byte) (int, error) {
	if len(e.left) == 0 {
		e.left = bytes.Repeat(e.one, 1000)
	}
	n := copy(p, e.left)
	e.left = e.left[n:]
	return n, nil
}

type untouched struct{ t *testing.T }

func (r untouched) Read([]byte) (int, error) {
	r.t.Error("read the report before the token was checked")
	return 0, io.EOF
}

func TestGitHubIsDown(t *testing.T) {
	f := newFixture(t)
	f.github.Down.Store(true)
	status, body := f.ask("PUT", "/api/v1/report", f.github.Sign(t, f.github.Claims(nil)), strings.NewReader(""))
	if status != http.StatusServiceUnavailable || !strings.Contains(body, "try again") {
		t.Errorf("%d %s", status, body)
	}
}

func TestOtherAddresses(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/healthz", 200}, {"POST", "/api/v1/report", 405}, {"GET", "/api/v1/report", 405}, {"GET", "/what", 404},
	} {
		if status, body := f.ask(c.method, c.path, "", nil); status != c.status {
			t.Errorf("%s %s: %d %s", c.method, c.path, status, body)
		}
	}
	f.store.Close()
	if status, _ := f.ask("GET", "/healthz", "", nil); status != http.StatusServiceUnavailable {
		t.Errorf("healthz without a database: %d", status)
	}
}
