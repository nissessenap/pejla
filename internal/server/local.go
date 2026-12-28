package server

import (
	"net/http"
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/send"
)

// Local is for a server that believes what is sent. It refuses what a web page sends to a name of its own that points here, and
// what comes through a proxy that says so. Other proxies and tunnels can't be told from the computer itself.
func Local(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if proxied(r.Header) || !send.IsLocal(r.Host) {
			http.Error(w, "pejla serve --local only answers this computer, at localhost", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func proxied(header http.Header) bool {
	for name := range header {
		if strings.HasPrefix(name, "X-Forwarded-") || slices.Contains([]string{"Forwarded", "Via", "X-Real-Ip"}, name) {
			return true
		}
	}
	return false
}
