package identity

import (
	"errors"
	"net/http"
	"testing"

	"github.com/NissesSenap/pejla/internal/githubtest"
)

func TestLocal(t *testing.T) {
	check := func(token string) *Run {
		t.Helper()
		run, err := Local{}.Check(t.Context(), token)
		if err != nil {
			t.Fatal(err)
		}
		return run
	}
	first, again, other := check(LocalToken("a", "acme/ett åäö:%")), check(LocalToken("b", "acme/ett åäö:%")), check(LocalToken("a", "acme/other"))
	if first.Repo != "acme/ett åäö:%" || first.Commit != "a" || first.RepoID >= 0 {
		t.Errorf("got %+v", first)
	}
	if again.RepoID != first.RepoID || again.ID < first.ID {
		t.Errorf("the same repo should have the same ID, and a later run: %+v %+v", first, again)
	}
	if other.RepoID == first.RepoID {
		t.Errorf("two repos have the ID %d", other.RepoID)
	}
	github := githubtest.New(t)
	for _, token := range []string{"", "local:", "local:a:", "local:a:%zz", "local:a:%ff", "a:b", github.Sign(t, github.Claims(nil))} {
		if run, err := (Local{}).Check(t.Context(), token); !errors.Is(err, ErrToken) {
			t.Errorf("%q: %+v %v", token, run, err)
		}
	}
}

func TestCheckerRefusesLocalToken(t *testing.T) {
	github := githubtest.New(t)
	run, err := New(rules(), github.URL, http.DefaultTransport).Check(t.Context(), LocalToken("a", "acme/shop"))
	if !errors.Is(err, ErrToken) {
		t.Errorf("%+v %v", run, err)
	}
}
