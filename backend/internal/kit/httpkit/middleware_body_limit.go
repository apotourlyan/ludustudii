package httpkit

import (
	"net/http"
)

// BodyLimit rejects known oversized bodies before dispatch and limits bytes
// read with http.MaxBytesReader.
func BodyLimit(limit int64, onError ErrorHandler) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > limit {
				onError(w, r, ErrPayloadTooLarge)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			next.ServeHTTP(w, r)
		})
	}
}
