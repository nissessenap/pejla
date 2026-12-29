package store

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
	"github.com/NissesSenap/pejla/internal/pgtest"
)

func open(t *testing.T) (*Store, string) {
	t.Helper()
	address := pgtest.Database(t)
	s, err := Open(t.Context(), address, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s, address
}

// sent is a report where the linter's version says which one it is.
func sent(commit, version string) *format.Document {
	return &format.Document{
		Commit: commit, Time: time.Date(2026, 12, 27, 20, 43, 51, 0, time.UTC), Churn: []format.Churn{},
		Report: &format.Report{Format: format.Version, Linters: []format.Linter{{Name: "pejla", Version: version}}},
	}
}

func save(t *testing.T, s *Store, run identity.Run, document *format.Document) (stored bool) {
	t.Helper()
	stored, err := s.Save(t.Context(), &run, document)
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func check(t *testing.T, address, sql string, want ...string) {
	t.Helper()
	if got := pgtest.Rows(t, address, sql); !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

const (
	allReports = `SELECT concat_ws(' ', repo_id, commit, run_id, run_attempt, document->'report'->'linters'->0->>'version') FROM reports ORDER BY repo_id, commit`
	allRepos   = "SELECT concat_ws(' ', id, name) FROM repos ORDER BY id"
)

func TestSave(t *testing.T) {
	s, address := open(t)
	save(t, s, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 20, Attempt: 1}, sent("b", "first"))
	save(t, s, identity.Run{RepoID: 1, Repo: "acme/old-name", ID: 10, Attempt: 5}, sent("a", "late"))
	check(t, address, allReports, "1 a 10 5 late", "1 b 20 1 first")
	check(t, address, allRepos, "1 acme/shop") // the late one has the old name

	// The same commit again: only a run that isn't older replaces it.
	if !save(t, s, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 20, Attempt: 2}, sent("b", "second")) {
		t.Error("a later attempt is not stored")
	}
	if save(t, s, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 20, Attempt: 1}, sent("b", "first again")) {
		t.Error("says that it stored an older attempt")
	}
	if save(t, s, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 19, Attempt: 9}, sent("b", "older run")) {
		t.Error("says that it stored an older run")
	}
	check(t, address, allReports, "1 a 10 5 late", "1 b 20 2 second")
	save(t, s, identity.Run{RepoID: 1, Repo: "acme/shop", ID: 20, Attempt: 2}, sent("b", "sent twice"))
	check(t, address, allReports, "1 a 10 5 late", "1 b 20 2 sent twice")

	// Repos are known by ID, so a new one can take a name.
	save(t, s, identity.Run{RepoID: 1, Repo: "acme/store", ID: 30, Attempt: 1}, sent("c", "x"))
	save(t, s, identity.Run{RepoID: 2, Repo: "acme/shop", ID: 31, Attempt: 1}, sent("c", "x"))
	check(t, address, allRepos, "1 acme/store", "2 acme/shop")
	save(t, s, identity.Run{RepoID: 3, Repo: "acme/shop", ID: 32, Attempt: 1}, sent("c", "x"))
	check(t, address, allRepos, "1 acme/store", "2", "3 acme/shop")

	pgtest.Exec(t, address, "DELETE FROM repos WHERE id = 1") // how the docs say that a repo is removed
	check(t, address, "SELECT DISTINCT repo_id::text FROM reports ORDER BY 1", "2", "3")
}

func TestSaveAllOrNothing(t *testing.T) {
	s, address := open(t)
	bad := sent("a", "zero \x00 byte") // which the server refuses before this
	if _, err := s.Save(t.Context(), &identity.Run{RepoID: 1, Repo: "acme/shop", ID: 1, Attempt: 1}, bad); err == nil {
		t.Error("no error")
	}
	check(t, address, allRepos)
}

func TestSaveAtTheSameTime(t *testing.T) {
	s, address := open(t)
	var all sync.WaitGroup
	for i := range int64(20) {
		all.Go(func() {
			if _, err := s.Save(t.Context(), &identity.Run{RepoID: 1, Repo: "acme/shop", ID: i + 1, Attempt: 1}, sent("a", "x")); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	check(t, address, allReports, "1 a 20 1 x")
}

func TestOpen(t *testing.T) {
	address := pgtest.Database(t)
	var all sync.WaitGroup
	for range 5 { // servers that start at the same time
		all.Go(func() {
			s, err := Open(t.Context(), address, false)
			if err != nil {
				t.Error(err)
				return
			}
			s.Close()
		})
	}
	all.Wait()
	check(t, address, "SELECT number::text FROM migrations ORDER BY number", "1", "2", "3", "4", "5")

	pgtest.Exec(t, address, "INSERT INTO migrations VALUES (1000)")
	if _, err := Open(t.Context(), address, false); err == nil || !strings.Contains(err.Error(), "Update the server") {
		t.Errorf("a database from a newer version: %v", err)
	}
	for _, address := range []string{"what", "postgres://pejla:hidden@127.0.0.1:1/x"} {
		if _, err := Open(t.Context(), address, false); err == nil || strings.Contains(err.Error(), "hidden") {
			t.Errorf("%s: %v", address, err)
		}
	}
}

func TestOpenRefusesTheOtherKind(t *testing.T) {
	local, err := identity.Local{}.Check(t.Context(), identity.LocalToken("a", "acme/other"))
	if err != nil {
		t.Fatal(err)
	}
	for isLocal, run := range map[bool]identity.Run{false: {RepoID: 1, Repo: "acme/shop", ID: 1, Attempt: 1}, true: *local} {
		s, address := open(t) // it's empty, so both kinds can have it
		save(t, s, run, sent("a", "x"))
		// As from an older version, which must still start after the wrong kind was refused.
		pgtest.Exec(t, address, "DELETE FROM migrations WHERE number >= 3")
		pgtest.Exec(t, address, "DROP TABLE people; ALTER TABLE reports DROP computed, DROP functions, DROP costs, DROP linters, DROP limits; ALTER TABLE repos DROP limits")
		if _, err := Open(t.Context(), address, !isLocal); err == nil || !strings.Contains(err.Error(), "one of its own") {
			t.Errorf("local %v: %v", !isLocal, err)
		}
		check(t, address, "SELECT max(number)::text FROM migrations", "2")
		again, err := Open(t.Context(), address, isLocal)
		if err != nil {
			t.Fatal(err)
		}
		again.Close()
	}
}
