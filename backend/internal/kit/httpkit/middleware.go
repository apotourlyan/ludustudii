package httpkit

import (
	"net/http"
	"slices"
)

// Middleware wraps a handler with request or response behavior.
type Middleware func(http.Handler) http.Handler

// Chain combines middleware in request order: the first runs outermost.
// With no middleware, the returned wrapper leaves the handler unchanged.
func Chain(middlewares ...Middleware) Middleware {
	return func(next http.Handler) http.Handler {
		for _, middleware := range slices.Backward(middlewares) {
			next = middleware(next)
		}
		return next
	}
}
