package httpkit

import (
	"context"
	"crypto/rand"
	"net/http"
)

// RequestID reuses the first incoming X-Request-Id when it contains 1–128
// ASCII letters, digits, dots, underscores or hyphens. Otherwise it generates a
// random base32 string. It sets the response header and passes next a
// request whose context is enriched. Because next receives a new request,
// RequestID must run outside RequestLogger, which reads the routed request.
func RequestID(withID func(context.Context, string) context.Context) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := r.Header.Get("X-Request-Id")
			if !ValidRequestID(id) {
				id = rand.Text()
			}
			w.Header().Set("X-Request-Id", id)
			next.ServeHTTP(w, r.WithContext(withID(r.Context(), id)))
		})
	}
}

const requestIDMaxLength = 128

// ValidRequestID reports whether id is a request ID RequestID reuses: 1–128
// ASCII letters, digits, dots, underscores or hyphens.
func ValidRequestID(id string) bool {
	if len(id) == 0 || len(id) > requestIDMaxLength {
		return false
	}
	for i := range len(id) {
		ch := id[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || ch == '.' || ch == '_' || ch == '-' {
			continue
		}
		return false
	}
	return true
}
