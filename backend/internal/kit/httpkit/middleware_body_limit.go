package httpkit

import (
	"net/http"
)

// BodyLimit returns route middleware that rejects a body declared over
// limit with ErrPayloadTooLarge before the next handler runs, and limits
// the bytes read from any other with http.MaxBytesReader. It passes on the
// same request, so the request pipeline can run it before routing
// through AsMiddleware.
func BodyLimit(limit int64) RouteMiddleware {
	return func(next HandlerFunc) HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) error {
			if r.ContentLength > limit {
				return ErrPayloadTooLarge
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			return next(w, r)
		}
	}
}
