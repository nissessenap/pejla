package identity

import (
	"bytes"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	keyTimeout   = 10 * time.Second
	betweenKeys  = time.Minute
	afterFailure = 5 * time.Second
	maxKeys      = 1 << 20 // bytes
)

// seldom gets the public keys. go-oidc asks for them each time a token has a signature that it can't check, and anyone can send
// one of those. So the last answer is given again for a minute, and a failure for some seconds.
type seldom struct {
	next http.RoundTripper

	mu   sync.Mutex
	keys []byte // nil when the last try failed
	wait time.Time
}

func (s *seldom) RoundTrip(request *http.Request) (*http.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Now().After(s.wait) {
		s.keys = s.get(request)
		pause := betweenKeys
		if s.keys == nil {
			pause = afterFailure
		}
		s.wait = time.Now().Add(pause)
	}
	if s.keys == nil {
		return nil, ErrUnavailable
	}
	return &http.Response{
		StatusCode: http.StatusOK, Status: "200 OK", Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(bytes.NewReader(s.keys)), Request: request,
	}, nil
}

func (s *seldom) get(request *http.Request) []byte {
	response, err := s.next.RoundTrip(request)
	if err != nil {
		return nil
	}
	defer response.Body.Close() //nolint:errcheck // it has been read
	keys, err := io.ReadAll(io.LimitReader(response.Body, maxKeys))
	if err != nil || response.StatusCode != http.StatusOK {
		return nil
	}
	return keys
}
