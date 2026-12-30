package httpkit

import (
	"context"
	"net/http"
	"time"
)

// Timeout returns route middleware that ends the next handler's context
// once limit has passed. A handler waiting on that context then fails with
// context.DeadlineExceeded, a server-side timeout: the ErrorHandler, which
// gets the original request, answers it like any unexpected error (ADR
// 0050). It never interrupts a handler that doesn't wait on its context.
//
// Timeout panics when limit isn't positive, which is a wiring error: every
// request would fail at once.
func Timeout(limit time.Duration) RouteMiddleware {
	if limit <= 0 {
		panic("httpkit.Timeout: limit isn't positive")
	}
	return func(next HandlerFunc) HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) error {
			ctx, cancel := context.WithTimeout(r.Context(), limit)
			defer cancel()
			return next(w, r.WithContext(ctx))
		}
	}
}
