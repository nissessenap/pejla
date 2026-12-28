// Package send gives a report to the server that the user has set, from GitHub Actions.
package send

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/identity"
)

// ReportPath is where the server takes reports.
const ReportPath = "/api/v1/report"

// Sender knows the server, and where to ask GitHub for a token that says which repo this is.
type Sender struct {
	Repo string // the name for a server on this computer. Others get it from GitHub

	server       string
	local        bool
	tokenURL     *url.URL
	tokenRequest string // the secret that GitHub gives the job, to ask for a token with
	client       *http.Client
	waits        []time.Duration // between the tries
}

// FromEnv reads the settings, so that a missing one is known before the code is measured.
func FromEnv(getenv func(string) string) (*Sender, error) {
	server := getenv("PEJLA_SERVER")
	if server == "" {
		return nil, errors.New("PEJLA_SERVER is not set. It is the address of the server, such as https://pejla.example.com. --dry-run works without it")
	}
	client := &http.Client{
		Timeout: time.Minute,
		// The answer to a redirect could be a login page, which looks like all went well.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	if u, err := url.Parse(server); err == nil && u.Scheme == "http" && IsLocal(u.Host) {
		return &Sender{server: "http://" + u.Host, local: true, client: client}, nil
	}
	return fromActions(server, getenv, client)
}

// fromActions is for a real server.
func fromActions(server string, getenv func(string) string, client *http.Client) (*Sender, error) {
	server, err := Address("PEJLA_SERVER", server)
	if err != nil {
		return nil, err
	}
	tokenURL, tokenRequest := getenv("ACTIONS_ID_TOKEN_REQUEST_URL"), getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN")
	if tokenURL == "" || tokenRequest == "" {
		return nil, errors.New("GitHub gives no token here. pejla report only sends from GitHub Actions, in a job with the permission id-token: write, or to pejla serve --local on the same computer. --dry-run works everywhere")
	}
	github, err := https("ACTIONS_ID_TOKEN_REQUEST_URL", tokenURL)
	if err != nil {
		return nil, err
	}
	return &Sender{
		server: server, tokenURL: github, tokenRequest: tokenRequest,
		client: client,
		waits:  []time.Duration{2 * time.Second, 10 * time.Second, 30 * time.Second},
	}, nil
}

// IsLocal says if a host, with or without a port, is always this computer.
func IsLocal(host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// Address checks a setting with the address of the server. It must be written the same way by who sends and who receives, as the
// token is made for it.
func Address(name, address string) (string, error) {
	u, err := https(name, address)
	if err != nil {
		return "", err
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%s can't have a ? or a # in it", name)
	}
	return strings.TrimRight(address, "/"), nil
}

// https never puts the address in an error, as it could have a password in it.
func https(name, address string) (*url.URL, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, fmt.Errorf("%s is not an address", name)
	}
	if u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("%s must start with https://", name)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%s can't have a user name in it", name)
	}
	return u, nil
}

// errRetry is for what can work a little later.
var errRetry = errors.New("tried several times")

// Send tries a few times if the server or GitHub doesn't answer, and gives an error unless the server has stored the report.
func (s *Sender) Send(ctx context.Context, document *format.Document) error {
	ctx, stop := context.WithTimeout(ctx, 5*time.Minute)
	defer stop()
	body, err := compress(document)
	if err != nil {
		return err
	}
	for _, wait := range s.waits {
		err := s.try(ctx, document.Commit, body)
		if !errors.Is(err, errRetry) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	return s.try(ctx, document.Commit, body)
}

func compress(document *format.Document) ([]byte, error) {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if err := json.NewEncoder(w).Encode(document); err != nil {
		return nil, err
	}
	err := w.Close()
	return b.Bytes(), err
}

// try asks for a new token each time, as one is only valid for some minutes.
func (s *Sender) try(ctx context.Context, commit string, body []byte) error {
	token, err := s.token(ctx, commit)
	if err != nil {
		return fmt.Errorf("asking GitHub for a token: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, s.server+ReportPath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Content-Encoding", "gzip")
	status, answer, err := s.do(request)
	if err != nil {
		return fmt.Errorf("sending the report: %w", err)
	}
	if status == http.StatusNoContent {
		return nil
	}
	var refused struct{ Error string }
	if json.Unmarshal(answer, &refused) != nil || refused.Error == "" {
		return fmt.Errorf("the answer to the report was status %d, and not from pejla. Is PEJLA_SERVER right, and does the login proxy let %s through?", status, ReportPath)
	}
	return fmt.Errorf("the server refused the report: %s", refused.Error)
}

func (s *Sender) token(ctx context.Context, commit string) (string, error) {
	if s.local {
		return identity.LocalToken(commit, s.Repo), nil
	}
	address := *s.tokenURL
	query := address.Query()
	query.Set("audience", s.server) // so that the token works nowhere else
	address.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", "Bearer "+s.tokenRequest)
	status, answer, err := s.do(request)
	if err != nil {
		return "", err
	}
	var token struct{ Value string }
	if status != http.StatusOK {
		return "", fmt.Errorf("the answer had status %d", status)
	}
	if json.Unmarshal(answer, &token) != nil || token.Value == "" {
		return "", errors.New("the answer had no token")
	}
	return token.Value, nil
}

// do gives errRetry when there is no answer, or one that says to try later.
func (s *Sender) do(request *http.Request) (status int, answer []byte, err error) {
	response, err := s.client.Do(request)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %w", errRetry, withoutURL(err))
	}
	defer response.Body.Close() //nolint:errcheck // it has been read
	answer, err = io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %w", errRetry, err)
	}
	if response.StatusCode >= 500 || response.StatusCode == http.StatusTooManyRequests {
		return 0, nil, fmt.Errorf("%w: status %d", errRetry, response.StatusCode)
	}
	return response.StatusCode, answer, nil
}

func withoutURL(err error) error {
	var withURL *url.Error
	if errors.As(err, &withURL) {
		return withURL.Err
	}
	return err
}
