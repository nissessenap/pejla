package send

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
)

// world has a stand-in for GitHub and one for the server.
type world struct {
	github, server *httptest.Server
	tokens, sent   int // how many times each was called
}

const refusal = `{"error": "only main can send"}`

func newWorld(t *testing.T, githubStatus int, githubBody string, answers ...http.HandlerFunc) (*world, *Sender) {
	t.Helper()
	w := &world{}
	w.github = httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.tokens++
		if r.Header.Get("Authorization") != "Bearer job-secret" || r.URL.Query().Get("api-version") != "2" || r.URL.Query().Get("audience") != w.server.URL {
			t.Errorf("wrong question to GitHub: %s", r.URL)
		}
		rw.WriteHeader(githubStatus)
		io.WriteString(rw, githubBody) //nolint:errcheck // the test sees it
	}))
	w.server = httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.sent++
		answers[min(w.sent, len(answers))-1](rw, r)
	}))
	t.Cleanup(w.github.Close)
	t.Cleanup(w.server.Close)
	s, err := FromEnv(func(name string) string {
		return map[string]string{
			"PEJLA_SERVER":                   w.server.URL + "/",
			"ACTIONS_ID_TOKEN_REQUEST_URL":   w.github.URL + "/token?api-version=2",
			"ACTIONS_ID_TOKEN_REQUEST_TOKEN": "job-secret",
		}[name]
	})
	if err != nil {
		t.Fatal(err)
	}
	s.client.Transport = w.server.Client().Transport // all of these servers have the same certificate
	s.waits = []time.Duration{0, 0}
	return w, s
}

func answer(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, body) //nolint:errcheck // the test sees it
	}
}

var document = &format.Document{Commit: "abc", Report: &format.Report{Format: format.Version}}

func TestSend(t *testing.T) {
	var got format.Document
	_, s := newWorld(t, http.StatusOK, `{"value": "signed"}`, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/api/v1/report" || r.Header.Get("Authorization") != "Bearer signed" || r.Header.Get("Content-Encoding") != "gzip" {
			t.Errorf("%s %s %v", r.Method, r.URL, r.Header)
		}
		body, err := gzip.NewReader(r.Body)
		if err == nil {
			err = json.NewDecoder(body).Decode(&got)
		}
		if err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := s.Send(t.Context(), document); err != nil {
		t.Fatal(err)
	}
	if got.Commit != "abc" {
		t.Errorf("got %+v", got)
	}
}

func TestSendErrors(t *testing.T) {
	ok, down := answer(http.StatusNoContent, ""), answer(http.StatusBadGateway, "")
	login := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != ReportPath {
			t.Error("followed the redirect")
		}
		http.Redirect(w, r, "/login", http.StatusFound)
	}
	hangUp := func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }
	const token = `{"value": "signed"}`
	for name, c := range map[string]struct {
		githubStatus int
		githubBody   string
		answers      []http.HandlerFunc
		tokens, sent int
		want         string // in the error, or empty for none
	}{
		"works the second time":   {200, token, []http.HandlerFunc{down, ok}, 2, 2, ""},
		"asked to wait":           {200, token, []http.HandlerFunc{answer(429, ""), ok}, 2, 2, ""},
		"no answer at first":      {200, token, []http.HandlerFunc{hangUp, hangUp, ok}, 3, 3, ""},
		"the server is down":      {200, token, []http.HandlerFunc{down}, 3, 3, "sending the report: tried several times: status 502"},
		"refused":                 {200, token, []http.HandlerFunc{answer(403, refusal)}, 1, 1, "the server refused the report: only main can send"},
		"a login page":            {200, token, []http.HandlerFunc{login}, 1, 1, "status 302, and not from pejla"},
		"another site":            {200, token, []http.HandlerFunc{answer(200, "<html>")}, 1, 1, "status 200, and not from pejla"},
		"GitHub is down":          {503, "", nil, 3, 0, "asking GitHub for a token: tried several times: status 503"},
		"GitHub says no":          {403, token, nil, 1, 0, "the answer had status 403"},
		"GitHub gives no token":   {200, `{}`, nil, 1, 0, "the answer had no token"},
		"GitHub gives a web page": {200, "<html>", nil, 1, 0, "the answer had no token"},
	} {
		t.Run(name, func(t *testing.T) {
			w, s := newWorld(t, c.githubStatus, c.githubBody, c.answers...)
			err := s.Send(t.Context(), document)
			if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %v, want %q", err, c.want)
			}
			if err != nil && (strings.Contains(err.Error(), "signed") || strings.Contains(err.Error(), "secret")) {
				t.Errorf("a token in the error: %v", err)
			}
			if w.tokens != c.tokens || w.sent != c.sent {
				t.Errorf("asked GitHub %d times and the server %d times, want %d and %d", w.tokens, w.sent, c.tokens, c.sent)
			}
		})
	}
}

func TestFromEnv(t *testing.T) {
	good := map[string]string{
		"PEJLA_SERVER": "https://pejla.example.com", "ACTIONS_ID_TOKEN_REQUEST_URL": "https://github.example.com/x", "ACTIONS_ID_TOKEN_REQUEST_TOKEN": "x",
	}
	for _, c := range []struct{ name, value, want string }{
		{"PEJLA_SERVER", "", "PEJLA_SERVER is not set"},
		{"PEJLA_SERVER", "http://pejla.example.com", "https://"},
		{"PEJLA_SERVER", "http://localhost.example.com", "https://"},
		{"PEJLA_SERVER", "http://localhost:80@pejla.example.com", "https://"},
		{"PEJLA_SERVER", "http://10.0.0.1:8080", "https://"},
		{"PEJLA_SERVER", "http://0.0.0.0:8080", "https://"},
		{"PEJLA_SERVER", "pejla.example.com", "https://"},
		{"PEJLA_SERVER", "https://", "https://"},
		{"PEJLA_SERVER", "https://hidden:x", "is not an address"},
		{"PEJLA_SERVER", "https://me:hidden@pejla.example.com", "can't have a user name"},
		{"PEJLA_SERVER", "https://pejla.example.com/?a", "can't have a ?"},
		{"ACTIONS_ID_TOKEN_REQUEST_URL", "", "id-token: write"},
		{"ACTIONS_ID_TOKEN_REQUEST_URL", "http://github.example.com", "https://"},
		{"ACTIONS_ID_TOKEN_REQUEST_TOKEN", "", "id-token: write"},
	} {
		_, err := FromEnv(func(name string) string {
			if name == c.name {
				return c.value
			}
			return good[name]
		})
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "hidden") {
			t.Errorf("%s=%s: %v", c.name, c.value, err)
		}
	}
}

func TestIsLocal(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost": true, "localhost:8080": true, "127.0.0.1:80": true, "127.1.2.3": true, "[::1]:80": true, "[::1]": true,
		"": false, ":80": false, "0.0.0.0:80": false, "10.0.0.1": false, "localhost.example.com:80": false, "example.com": false, "[::]:80": false,
	} {
		if got := IsLocal(host); got != want {
			t.Errorf("%q: %v", host, got)
		}
	}
}

// A server on this computer gets no token from GitHub, also when there is one.
func TestSendLocally(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.Path + " " + r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	s, err := FromEnv(func(name string) string {
		return map[string]string{"PEJLA_SERVER": server.URL + "/", "ACTIONS_ID_TOKEN_REQUEST_URL": "https://127.0.0.1:1", "ACTIONS_ID_TOKEN_REQUEST_TOKEN": "x"}[name]
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Repo = "acme/shop"
	if err := s.Send(t.Context(), document); err != nil {
		t.Fatal(err)
	}
	if want := "PUT /api/v1/report Bearer local:abc:acme%2Fshop"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	server.Close()
	if err := s.Send(t.Context(), document); err == nil {
		t.Error("no server, but no error")
	}
}
