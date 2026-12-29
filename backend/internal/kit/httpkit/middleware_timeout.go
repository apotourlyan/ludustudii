package httpkit

import (
	"context"
	"net/http"
	"time"
)

// timeout returns route middleware that ends the next handler's context
// once limit has passed. A handler waiting on that context then fails with
// context.DeadlineExceeded, a server-side timeout: the ErrorHandler, which
// gets the original request, answers it like any unexpected error (ADR
// 0050). It never interrupts a handler that doesn't wait on its context.
func timeout(limit time.Duration) RouteMiddleware {
	return func(next HandlerFunc) HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) error {
			ctx, cancel := context.WithTimeout(r.Context(), limit)
			defer cancel()
			return next(w, r.WithContext(ctx))
		}
	}
}
