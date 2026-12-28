package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalAnswersOnlyThisComputer(t *testing.T) {
	handler := Local(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for _, c := range []struct {
		host, header string
		status       int
	}{
		{"localhost:8080", "", 200}, {"127.0.0.1:8080", "", 200}, {"[::1]:8080", "", 200},
		{"pejla.example.com", "", 403}, {"localhost.example.com:8080", "", 403}, {"10.0.0.1:8080", "", 403}, {"", "", 403},
		{"localhost:8080", "X-Forwarded-For", 403}, {"localhost:8080", "x-forwarded-host", 403}, {"localhost:8080", "Forwarded", 403},
		{"localhost:8080", "Via", 403}, {"localhost:8080", "X-Real-IP", 403},
	} {
		request := httptest.NewRequest("GET", "/", nil)
		request.Host = c.host
		if c.header != "" {
			request.Header.Set(c.header, "x")
		}
		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, request)
		if answer.Code != c.status {
			t.Errorf("%+v: got %d", c, answer.Code)
		}
	}
}
