package identity

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/NissesSenap/pejla/internal/githubtest"
)

func rules() Rules {
	return Rules{Address: githubtest.Address, Owners: []int64{41, 42}, Branch: "main", Branches: map[int64]string{8: "trunk"}}
}

func TestCheck(t *testing.T) {
	github, other := githubtest.New(t), githubtest.New(t)
	c := New(rules(), github.URL, http.DefaultTransport)
	past := time.Now().Add(-time.Hour).Unix()
	type changes = map[string]any
	for name, test := range map[string]struct {
		changes changes
		want    error
		text    string
	}{
		"push":                {nil, nil, ""},
		"started by hand":     {changes{"event_name": "workflow_dispatch"}, nil, ""},
		"other owner":         {changes{"repository_owner_id": "41"}, nil, ""},
		"other branch":        {changes{"repository_id": "8", "ref": "refs/heads/trunk"}, nil, ""},
		"unknown owner":       {changes{"repository_owner_id": "43"}, ErrNotAllowed, "with ID 43"},
		"name of an owner":    {changes{"repository_owner_id": "4", "repository_owner": "acme"}, ErrNotAllowed, "with ID 4"},
		"branch":              {changes{"ref": "refs/heads/work"}, ErrNotAllowed, "only the branch main can send for repo acme/shop, with ID 7"},
		"tag called main":     {changes{"ref": "refs/tags/main"}, ErrNotAllowed, "only the branch main"},
		"main in a trunk":     {changes{"repository_id": "8"}, ErrNotAllowed, "only the branch trunk"},
		"trunk in another":    {changes{"ref": "refs/heads/trunk"}, ErrNotAllowed, "only the branch main"},
		"pull request":        {changes{"event_name": "pull_request_target"}, ErrNotAllowed, "pull_request_target"},
		"for another server":  {changes{"aud": "https://other.example.com"}, ErrToken, "audience"},
		"too old":             {changes{"exp": past}, ErrToken, "expired"},
		"not valid yet":       {changes{"nbf": time.Now().Add(time.Hour).Unix()}, ErrToken, "nbf"},
		"from another issuer": {changes{"iss": other.URL}, ErrToken, "issue"},
		"no repo":             {changes{"repository_id": nil}, ErrToken, ""},
		"repo 0":              {changes{"repository_id": "0"}, ErrToken, "which repo"},
		"no run":              {changes{"run_id": ""}, ErrToken, ""},
		"no name":             {changes{"repository": ""}, ErrToken, "which repo"},
	} {
		t.Run(name, func(t *testing.T) {
			run, err := c.Check(t.Context(), github.Sign(t, github.Claims(test.changes)))
			if !errors.Is(err, test.want) || (run == nil) == (test.want == nil) {
				t.Fatalf("got %+v, %v, want %v", run, err, test.want)
			}
			if err != nil && !strings.Contains(err.Error(), test.text) {
				t.Errorf("no %q in: %v", test.text, err)
			}
		})
	}

	run, err := c.Check(t.Context(), github.Sign(t, github.Claims(nil)))
	if want := (Run{RepoID: 7, Repo: "acme/shop", Commit: "0123456789012345678901234567890123456789", ID: 1000, Attempt: 1}); err != nil || *run != want {
		t.Errorf("got %+v %v", run, err)
	}
	signed := github.Sign(t, github.Claims(nil))
	head, rest, _ := strings.Cut(signed, ".")
	payload, signature, _ := strings.Cut(rest, ".")
	for name, token := range map[string]string{
		"empty": "", "not a token": "a.b.c", "no signature": head + "." + payload + ".",
		"no algorithm":     "eyJhbGciOiJub25lIn0." + payload + ".",
		"signed by others": other.Sign(t, github.Claims(nil)),
		"other claims":     head + "." + strings.Split(github.Sign(t, github.Claims(changes{"repository_id": "9"})), ".")[1] + "." + signature,
	} {
		if run, err := c.Check(t.Context(), token); !errors.Is(err, ErrToken) {
			t.Errorf("%s: %+v %v", name, run, err)
		}
	}
	if asked := github.Asked.Load(); asked != 1 {
		t.Errorf("asked for the keys %d times, want 1", asked)
	}
}

// roundTrip answers without a network, as time stands still in synctest.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestKeysAreFetchedSeldom(t *testing.T) {
	github := githubtest.New(t)
	synctest.Test(t, func(t *testing.T) {
		c := New(rules(), github.URL, roundTrip(github.Answer))
		check := func(want error, asked int32) {
			t.Helper()
			if _, err := c.Check(t.Context(), github.Sign(t, github.Claims(nil))); !errors.Is(err, want) {
				t.Errorf("got %v, want %v", err, want)
			}
			if got := github.Asked.Load(); got != asked {
				t.Errorf("asked for the keys %d times, want %d", got, asked)
			}
			synctest.Wait()
		}
		github.Down.Store(true)
		check(ErrUnavailable, 1)
		check(ErrUnavailable, 1) // not again at once
		time.Sleep(afterFailure + time.Second)
		github.Down.Store(false)
		check(nil, 2)
		check(nil, 2)

		github.NewKey(t, "second")
		check(ErrToken, 2) // for at most a minute
		time.Sleep(betweenKeys + time.Second)
		check(nil, 3)

		github.Down.Store(true)
		time.Sleep(time.Hour)
		check(nil, 3) // it has the keys
	})
}

// An answer without keys is a failure, and doesn't replace the keys that work.
func TestAnswerWithoutKeys(t *testing.T) {
	for _, says := range []string{"<html>", "{}", `{"keys": []}`, "null", ""} {
		github, other := githubtest.New(t), githubtest.New(t)
		synctest.Test(t, func(t *testing.T) {
			c := New(rules(), github.URL, roundTrip(github.Answer))
			good := github.Sign(t, github.Claims(nil))
			github.Says.Store(&says)
			if _, err := c.Check(t.Context(), good); !errors.Is(err, ErrUnavailable) {
				t.Errorf("%q: %v", says, err)
			}
			synctest.Wait()
			time.Sleep(afterFailure + time.Second)
			github.Says.Store(nil)
			if _, err := c.Check(t.Context(), good); err != nil {
				t.Errorf("%q: %v", says, err)
			}
			synctest.Wait()
			time.Sleep(betweenKeys + time.Second)
			github.Says.Store(&says)
			if _, err := c.Check(t.Context(), other.Sign(t, github.Claims(nil))); err == nil { // makes it ask again
				t.Error("signed by others, but no error")
			}
			synctest.Wait()
			if _, err := c.Check(t.Context(), good); err != nil {
				t.Errorf("%q made it forget the keys: %v", says, err)
			}
		})
	}
}

func TestGitHubHangs(t *testing.T) {
	github := githubtest.New(t)
	hangs := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer hangs.Close()
	soon := roundTrip(func(r *http.Request) (*http.Response, error) {
		if _, limited := r.Context().Deadline(); !limited {
			t.Error("it would wait forever")
		}
		ctx, stop := context.WithTimeout(r.Context(), 50*time.Millisecond)
		defer stop()
		return http.DefaultTransport.RoundTrip(r.WithContext(ctx))
	})
	c := New(rules(), hangs.URL, soon)
	if _, err := c.Check(t.Context(), github.Sign(t, github.Claims(map[string]any{"iss": hangs.URL}))); !errors.Is(err, ErrUnavailable) {
		t.Error(err)
	}
}
