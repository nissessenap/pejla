package main

import (
	"compress/gzip"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/NissesSenap/pejla/internal/format"
)

func TestReportDryRun(t *testing.T) {
	inRepo(t)
	exit, stdout, stderr := execute(t, "report", "--dry-run")
	var document format.Document
	if err := json.Unmarshal([]byte(stdout), &document); err != nil || exit != exitOK {
		t.Fatalf("exit %d, %v\n%s", exit, err, stderr)
	}
	counts := []int{len(document.Commit), len(document.Report.Functions), len(document.Report.Problems), len(document.Churn)}
	if !slices.Equal(counts, []int{40, 3, 3, 1}) {
		t.Errorf("commit, functions, problems and churn: %v\n%s", counts, stdout)
	}
	if strings.Contains(stdout, "_ = 1") {
		t.Errorf("there is code in\n%s", stdout)
	}
}

func TestReportErrors(t *testing.T) {
	t.Setenv("PEJLA_SERVER", "")
	t.Setenv("GITHUB_ACTIONS", "")
	inRepo(t)
	write(t, "b.go", "package a\nfunc {\n")
	git(t, "add", ".")
	git(t, "commit", "-qm", "broken")
	for args, want := range map[string]string{
		"report":           "PEJLA_SERVER is not set",
		"report x":         "report takes no arguments",
		"report --what":    "not defined: -what",
		"report --dry-run": "b.go:2",
	} {
		exit, stdout, stderr := execute(t, strings.Fields(args)...)
		if exit != exitError || stdout != "" {
			t.Errorf("%s: exit %d\n%s", args, exit, stdout)
		}
		checkOutput(t, stderr, want)
	}
	t.Setenv("GITHUB_ACTIONS", "true") // where a file name could be a command
	if _, _, stderr := execute(t, "report", "--dry-run"); !strings.HasPrefix(stderr, "::error ") {
		t.Errorf("not an error that GitHub shows: %s", stderr)
	}
}

// The real binary sends to a stand-in for the server, with a token from a stand-in for GitHub.
func TestReportIsSent(t *testing.T) {
	inRepo(t)
	var got format.Document
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			fmt.Fprintf(w, `{"value": "for %s"}`, r.URL.Query().Get("audience"))
			return
		}
		if want := "Bearer for https://" + r.Host; r.Header.Get("Authorization") != want {
			t.Errorf("got %q, want %q", r.Header.Get("Authorization"), want)
		}
		body, err := gzip.NewReader(r.Body)
		if err == nil {
			err = json.NewDecoder(body).Decode(&got)
		}
		if err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	certificate := filepath.Join(t.TempDir(), "server.pem")
	if err := os.WriteFile(certificate, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", certificate)
	t.Setenv("PEJLA_SERVER", server.URL)
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", server.URL+"/token")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "x")

	exit, stdout, stderr := execute(t, "report")
	if exit != exitOK || !strings.HasPrefix(stdout, "Sent the numbers for 3 functions and 3 problems in ") {
		t.Fatalf("exit %d\n%s%s", exit, stdout, stderr)
	}
	if len(got.Report.Functions) != 3 || !strings.HasPrefix(got.Commit, strings.TrimSuffix(stdout[strings.LastIndex(stdout, " ")+1:], ".\n")) {
		t.Errorf("got %+v", got)
	}
}
