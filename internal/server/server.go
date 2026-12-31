// Package server is what pejla serve answers with.
package server

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/store"
)

// maxReport is for a report as it is sent, and also after gzip is undone.
const maxReport = 64 << 20

type Server struct {
	Identity interface {
		// Check gives the job that a token is for, if that may send.
		Check(ctx context.Context, token string) (*identity.Run, error)
	}
	Store *store.Store
	Log   *slog.Logger
	// Address is where people find the pages. With it, the server also answers coding agents. There is no login for them yet, so
	// it's only for a server that nobody else can reach.
	Address string

	parsing sync.Mutex // one at a time, as it takes a lot of memory
}

// Handler also makes traces and metrics of all but healthz, which would drown the others. Without telemetry.Start they go nowhere.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /api/v1/report", s.report)
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /{$}", guarded(s.repos))
	mux.HandleFunc("GET /repos/{id}", guarded(s.repo))
	mux.HandleFunc("GET /repos/{id}/file", guarded(s.file))
	mux.HandleFunc("GET /style.css", guarded(style))
	mux.HandleFunc("GET /sora.woff2", guarded(font))
	if s.Address != "" {
		mux.Handle("/mcp", s.agents())
	}
	return otelhttp.NewHandler(otelhttp.RouteMiddleware(mux), "pejla serve", otelhttp.WithRouteTracking(),
		otelhttp.WithFilter(func(r *http.Request) bool { return r.URL.Path != "/healthz" }))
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
	trace.SpanFromContext(r.Context()).SetAttributes(attribute.String("pejla.repo", run.Repo), attribute.String("pejla.commit", run.Commit))
	log := s.Log.With("repo", run.Repo, "repo_id", run.RepoID, "commit", run.Commit, "run", run.ID)
	document, err := s.read(r.Context(), http.MaxBytesReader(w, r.Body, maxReport), r.Header.Get("Content-Encoding"), run)
	if err != nil {
		refuse(log, w, fmt.Errorf("%w: %w", errInvalid, err))
		return
	}
	stored, err := s.Store.Save(r.Context(), run, document)
	if err != nil {
		refuse(log, w, err)
		return
	}
	log.Info("report received", "bytes", r.ContentLength, "stored", stored) // not if a later run has sent the same commit
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) read(ctx context.Context, sent io.ReadCloser, encoding string, run *identity.Run) (*format.Document, error) {
	_, span := otel.Tracer("github.com/NissesSenap/pejla").Start(ctx, "read report") // also the wait for others
	defer span.End()
	if encoding != "gzip" {
		return nil, errors.New("it must be compressed with gzip")
	}
	unzipped, err := gzip.NewReader(sent)
	if err != nil {
		return nil, err
	}
	text, err := io.ReadAll(http.MaxBytesReader(nil, unzipped, maxReport))
	if err != nil {
		return nil, err
	}
	s.parsing.Lock()
	defer s.parsing.Unlock()
	document, err := format.Parse(text)
	if err != nil {
		return nil, err
	}
	if document.Commit != run.Commit {
		return nil, fmt.Errorf("it is for the commit %s, and the token for %s", document.Commit, run.Commit)
	}
	return document, nil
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
