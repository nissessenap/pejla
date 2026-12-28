package identity

import (
	"context"
	"fmt"
	"hash/fnv"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Local is for trying pejla on one computer, without GitHub. It believes what is sent, so only that computer may reach it.
type Local struct{}

const localPrefix = "local:"

// LocalToken is what Local takes. A Checker never does, as it isn't signed.
func LocalToken(commit, repo string) string {
	return localPrefix + commit + ":" + url.QueryEscape(repo)
}

// Check makes an ID from the name of the repo, and one from the time so that the last report is the latest. The IDs of repos are
// below zero, and GitHub's never are.
func (Local) Check(_ context.Context, token string) (*Run, error) {
	sent, found := strings.CutPrefix(token, localPrefix)
	commit, name, _ := strings.Cut(sent, ":")
	repo, err := url.QueryUnescape(name)
	if !found || err != nil || repo == "" || !utf8.ValidString(repo) {
		return nil, fmt.Errorf("%w: this server is only for trying pejla on one computer, and takes no tokens from GitHub", ErrToken)
	}
	hash := fnv.New64a()
	hash.Write([]byte(repo)) //nolint:errcheck // it never fails
	return &Run{RepoID: -int64(hash.Sum64()>>1) - 1, Repo: repo, Commit: commit, ID: time.Now().UnixMicro(), Attempt: 1}, nil
}
