package server

import (
	"net/http"
	"strings"

	"github.com/NissesSenap/pejla/internal/send"
)

// Local is for a server that believes what is sent. It refuses all that wasn't sent straight to this computer: what comes through
// a proxy, and what a web page sends to a name of its own that points here.
func Local(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forwarded := r.Header.Get("Forwarded") != ""
		for name := range r.Header {
			forwarded = forwarded || strings.HasPrefix(name, "X-Forwarded-")
		}
		if forwarded || !send.IsLocal(r.Host) {
			http.Error(w, "pejla serve --local only answers this computer, at localhost", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
