package httpkit

import (
	"net/http"
)

// CrossOriginProtection returns route middleware that rejects unsafe
// requests (any method but GET, HEAD and OPTIONS) that a browser sent from
// another origin, as judged by http.CrossOriginProtection from
// Sec-Fetch-Site or Origin, with ErrCrossOriginRequest. Requests without
// either header, such as those of non-browser clients, pass. No origin is
// trusted.
func CrossOriginProtection() RouteMiddleware {
	protection := http.NewCrossOriginProtection()
	return func(next HandlerFunc) HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) error {
			if protection.Check(r) != nil {
				return ErrCrossOriginRequest
			}
			return next(w, r)
		}
	}
}
