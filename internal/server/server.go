// Package server is what pejla serve answers with.
package server

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/store"
)

// maxReport is for a report as it is sent, and also after gzip is undone.
const maxReport = 64 << 20

type Server struct {
	Identity *identity.Checker
	Store    *store.Store
	Log      *slog.Logger
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /api/v1/report", s.report)
	mux.HandleFunc("GET /healthz", s.healthz)
	return mux
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, stop := context.WithTimeout(r.Context(), 5*time.Second)
	defer stop()
	if err := s.Store.Ping(ctx); err != nil {
		s.Log.Error("the database doesn't answer", "error", err)
		http.Error(w, "the database doesn't answer", http.StatusServiceUnavailable)
		return
	}
	fmt.Fprintln(w, "ok")
}

// errInvalid is for a report that can't be used.
var errInvalid = errors.New("invalid report")

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	// The token first, so that nobody else can make the server read a lot.
	run, err := s.Identity.Check(r.Context(), strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if err != nil {
		refuse(s.Log, w, err)
		return
	}
	log := s.Log.With("repo", run.Repo, "repo_id", run.RepoID, "commit", run.Commit, "run", run.ID)
	size, err := s.save(w, r, run)
	if err != nil {
		refuse(log, w, err)
		return
	}
	log.Info("report stored", "bytes", size)
	w.WriteHeader(http.StatusNoContent)
}

// save gives the size of the report as it was sent.
func (s *Server) save(w http.ResponseWriter, r *http.Request, run *identity.Run) (int64, error) {
	if r.Header.Get("Content-Encoding") != "gzip" {
		return 0, fmt.Errorf("%w: it must be compressed with gzip", errInvalid)
	}
	body := &counted{ReadCloser: http.MaxBytesReader(w, r.Body, maxReport)}
	text, err := gzip.NewReader(body)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", errInvalid, err)
	}
	document, err := format.Read(http.MaxBytesReader(nil, text, maxReport))
	if err != nil {
		return 0, fmt.Errorf("%w: %w", errInvalid, err)
	}
	if document.Commit != run.Commit {
		return 0, fmt.Errorf("%w: it is for the commit %s, and the token for %s", errInvalid, document.Commit, run.Commit)
	}
	return body.n, s.Store.Save(r.Context(), run, document)
}

// refuse answers with the error. In the log there is only what kind it was, as the text can have names or reasons from the report.
func refuse(log *slog.Logger, w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	status, text := http.StatusInternalServerError, err.Error()
	switch {
	case errors.As(err, &tooLarge):
		status, text = http.StatusRequestEntityTooLarge, fmt.Sprintf("the report is over %d MB", maxReport>>20)
	case errors.Is(err, errInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, identity.ErrToken):
		status = http.StatusUnauthorized
	case errors.Is(err, identity.ErrNotAllowed):
		status = http.StatusForbidden
	case errors.Is(err, identity.ErrUnavailable):
		status = http.StatusServiceUnavailable
	}
	if status == http.StatusInternalServerError {
		log.Error("could not store a report", "error", err)
		text = "the server could not store the report"
	} else {
		log.Warn("report refused", "status", status)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": text}) //nolint:errcheck // the one who asked has gone
}
