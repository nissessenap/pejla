// Package githubtest is a stand-in for GitHub's token service.
package githubtest

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
)

// Address is the server that Claims are made for.
const Address = "https://pejla.example.com"

// Issuer signs tokens, and gives the public keys for them.
type Issuer struct {
	URL   string
	Asked atomic.Int32 // for the keys
	Down  atomic.Bool
	Says  atomic.Pointer[string] // instead of the keys, if it is set
	key   atomic.Pointer[jose.JSONWebKey]
}

func New(t *testing.T) *Issuer {
	t.Helper()
	issuer := &Issuer{}
	issuer.NewKey(t, "first")
	server := httptest.NewServer(issuer)
	t.Cleanup(server.Close)
	issuer.URL = server.URL
	return issuer
}

func (i *Issuer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	i.Asked.Add(1)
	if r.URL.Path != "/.well-known/jwks" || i.Down.Load() {
		http.Error(w, "down", http.StatusBadGateway)
		return
	}
	if says := i.Says.Load(); says != nil {
		w.Write([]byte(*says)) //nolint:errcheck // the test sees it
		return
	}
	json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{i.key.Load().Public()}}) //nolint:errcheck // the test sees it
}

// Answer is the same without a network.
func (i *Issuer) Answer(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	i.ServeHTTP(w, r)
	return w.Result(), nil
}

// NewKey replaces the key that it signs with.
func (i *Issuer) NewKey(t *testing.T, id string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	i.key.Store(&jose.JSONWebKey{Key: key, KeyID: id, Algorithm: string(jose.RS256), Use: "sig"})
}

// Claims are those of a push to main in a repo that may send. A test changes some of them.
func (i *Issuer) Claims(changes map[string]any) map[string]any {
	now := time.Now()
	claims := map[string]any{
		"iss": i.URL, "aud": Address, "sub": "repo:acme/shop:ref:refs/heads/main",
		"iat": now.Unix(), "nbf": now.Add(-time.Minute).Unix(), "exp": now.Add(5 * time.Minute).Unix(),
		"repository": "acme/shop", "repository_id": "7", "repository_owner": "acme", "repository_owner_id": "42",
		"ref": "refs/heads/main", "event_name": "push", "sha": "0123456789012345678901234567890123456789",
		"run_id": "1000", "run_attempt": "1", "actor": "someone",
	}
	maps.Copy(claims, changes)
	return claims
}

func (i *Issuer) Sign(t *testing.T, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: *i.key.Load()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := signer.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	token, err := signed.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return token
}
