// Package pgtest gives tests a database of their own.
package pgtest

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Database gives the address of a new and empty database, in the Postgres that PEJLA_TEST_DATABASE_URL points at. Without
// that the test is skipped, but not in CI, where it would look like a pass.
func Database(t *testing.T) string {
	t.Helper()
	address := os.Getenv("PEJLA_TEST_DATABASE_URL")
	if address == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("PEJLA_TEST_DATABASE_URL is not set")
		}
		t.Skip("PEJLA_TEST_DATABASE_URL is not set")
	}
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal("PEJLA_TEST_DATABASE_URL is not an address")
	}
	name := "pejla_test_" + strings.ToLower(rand.Text())
	Exec(t, address, "CREATE DATABASE "+name)
	t.Cleanup(func() { Exec(t, address, "DROP DATABASE "+name+" WITH (FORCE)") })
	u.Path = "/" + name
	return u.String()
}

// Exec runs one statement.
func Exec(t *testing.T, address, sql string) {
	t.Helper()
	ctx := context.Background() // t.Context() is done before the clean-up
	db, err := pgx.Connect(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx) //nolint:errcheck // nothing useful to do
	if _, err := db.Exec(ctx, sql); err != nil {
		t.Fatal(err)
	}
}

// Rows gives the first column of what a query finds, as text.
func Rows(t *testing.T, address, sql string) []string {
	t.Helper()
	db, err := pgx.Connect(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(context.Background()) //nolint:errcheck // nothing useful to do
	rows, err := db.Query(t.Context(), sql)
	if err != nil {
		t.Fatal(err)
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return all
}
