// Package identity finds out which repo a report comes from, with the token that GitHub gives a job.
package identity

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/coreos/go-oidc/v3/oidc"
)

// GitHub is who signs the tokens.
const GitHub = "https://token.actions.githubusercontent.com"

var (
	ErrToken       = errors.New("the token is not valid")
	ErrNotAllowed  = errors.New("not allowed")
	ErrUnavailable = errors.New("could not get GitHub's public keys, try again")
)

// Rules say who may send.
type Rules struct {
	Address  string  // the server's own, which the token must be made for
	Owners   []int64 // GitHub's IDs of organisations or users
	Branch   string
	Branches map[int64]string // for repos, by ID, that use another branch
}

// Run is the job that sends.
type Run struct {
	RepoID  int64
	Repo    string // its name now, with the owner
	Commit  string
	ID      int64
	Attempt int64
}

type Checker struct {
	rules  Rules
	issuer string
	keys   *oidc.RemoteKeySet
}

// New doesn't call the issuer until there is a token to check.
func New(rules Rules, issuer string, transport http.RoundTripper) *Checker {
	ctx := oidc.ClientContext(context.Background(), &http.Client{Transport: &seldom{next: transport}, Timeout: keyTimeout})
	return &Checker{rules: rules, issuer: issuer, keys: oidc.NewRemoteKeySet(ctx, issuer+"/.well-known/jwks")}
}

// GitHub writes the numbers as text.
type claims struct {
	Repository   string `json:"repository"`
	RepositoryID int64  `json:"repository_id,string"`
	OwnerID      int64  `json:"repository_owner_id,string"`
	Ref          string `json:"ref"`
	Event        string `json:"event_name"`
	SHA          string `json:"sha"`
	RunID        int64  `json:"run_id,string"`
	RunAttempt   int64  `json:"run_attempt,string"`
}

// Check gives the job that the token was made for, if that may send.
func (c *Checker) Check(ctx context.Context, token string) (*Run, error) {
	keys := &watched{KeySet: c.keys}
	verified, err := oidc.NewVerifier(c.issuer, keys, &oidc.Config{ClientID: c.rules.Address}).Verify(ctx, token)
	if errors.Is(keys.err, ErrUnavailable) {
		return nil, ErrUnavailable
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrToken, err)
	}
	var job claims
	if err := verified.Claims(&job); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrToken, err)
	}
	// A 0 is one that is missing.
	if job.Repository == "" || min(job.RepositoryID, job.OwnerID, job.RunID, job.RunAttempt) < 1 {
		return nil, fmt.Errorf("%w: it doesn't say which repo or run it is for", ErrToken)
	}
	if err := c.rules.allow(job); err != nil {
		return nil, err
	}
	return &Run{RepoID: job.RepositoryID, Repo: job.Repository, Commit: job.SHA, ID: job.RunID, Attempt: job.RunAttempt}, nil
}

func (r Rules) allow(job claims) error {
	if !slices.Contains(r.Owners, job.OwnerID) {
		return fmt.Errorf("%w: the owner of %s, with ID %d, is not one that this server takes reports from", ErrNotAllowed, job.Repository, job.OwnerID)
	}
	branch, found := r.Branches[job.RepositoryID]
	if !found {
		branch = r.Branch
	}
	if job.Ref != "refs/heads/"+branch {
		return fmt.Errorf("%w: only the branch %s can send for repo %s, with ID %s, and this is %s",
			ErrNotAllowed, branch, job.Repository, strconv.FormatInt(job.RepositoryID, 10), job.Ref)
	}
	if !slices.Contains([]string{"push", "workflow_dispatch"}, job.Event) {
		return fmt.Errorf("%w: only push and workflow_dispatch can send, and this is %s", ErrNotAllowed, job.Event)
	}
	return nil
}

// watched remembers why a check failed, as go-oidc only gives the text of it.
type watched struct {
	oidc.KeySet
	err error
}

func (w *watched) VerifySignature(ctx context.Context, token string) ([]byte, error) {
	payload, err := w.KeySet.VerifySignature(ctx, token)
	w.err = err
	return payload, err
}
