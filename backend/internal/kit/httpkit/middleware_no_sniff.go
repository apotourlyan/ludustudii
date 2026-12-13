package httpkit

import (
	"net/http"
)

// NoSniff sets X-Content-Type-Options: nosniff on every response, before
// next runs, so browsers use the declared Content-Type rather than guess one.
func NoSniff() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			next.ServeHTTP(w, r)
		})
	}
}
