package server

import (
	"net/http"
	"strings"

	"github.com/NissesSenap/pejla/internal/send"
)

// Local is for a server that believes what is sent. It refuses what a web page sends to a name of its own that points here, and
// what comes through a proxy that says so. Other proxies and tunnels can't be told from the computer itself.
func Local(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forwarded := false
		for name := range r.Header {
			forwarded = forwarded || name == "Forwarded" || name == "Via" || name == "X-Real-Ip" || strings.HasPrefix(name, "X-Forwarded-")
		}
		if forwarded || !send.IsLocal(r.Host) {
			http.Error(w, "pejla serve --local only answers this computer, at localhost", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
