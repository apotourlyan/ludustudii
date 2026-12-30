package httpkit

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// clearTimeoutKey is the context key of the function that stops a Timeout.
type clearTimeoutKey struct{}

// Timeout returns route middleware that ends the next handler's context
// once limit has passed, unless the handler clears the limit first, with
// ClearTimeout. It never interrupts a handler that doesn't wait on its
// context.
//
// A timer cancels the context, which has no deadline: a deadline can't be
// taken back, and an event stream has to outlive the limit (ADR 0079). So a
// handler stopped by the limit fails with context.Canceled, as when its
// client leaves. Timeout tells the two apart, by which ended the context
// first: when it was the limit, the error it returns wraps
// context.DeadlineExceeded, a server-side timeout, and not
// context.Canceled, which would pass for a client that left (ADR 0050). Any
// other error of the handler is returned as is.
//
// Timeout panics when limit isn't positive, which is a wiring error: every
// request would fail at once.
func Timeout(limit time.Duration) RouteMiddleware {
	if limit <= 0 {
		panic("httpkit.Timeout: limit isn't positive")
	}
	errTimeout := fmt.Errorf("%w after %s", context.DeadlineExceeded, limit)
	return func(next HandlerFunc) HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) error {
			ctx, cancel := context.WithCancelCause(r.Context())
			defer cancel(nil)
			timer := time.AfterFunc(limit, func() { cancel(errTimeout) })
			defer timer.Stop()
			clearTimeout := sync.OnceValue(func() error {
				if timer.Stop() {
					return nil
				}
				// The timer has fired, but may not have canceled yet. A
				// context that ended before keeps its own cause.
				cancel(errTimeout)
				return context.Cause(ctx)
			})

			err := next(w, r.WithContext(context.WithValue(ctx, clearTimeoutKey{}, clearTimeout)))
			if errors.Is(err, context.Canceled) && errors.Is(context.Cause(ctx), errTimeout) {
				//nolint:errorlint // Wrapping err's context.Canceled would pass for a client that left.
				return fmt.Errorf("%w: %v", errTimeout, err)
			}
			return err
		}
	}
}

// ClearTimeout stops the limit Timeout set on a request, where ctx is the
// request's context or one made from it. The request's context then ends
// only with the request. It's for a handler that has to outlive the limit,
// such as an event stream's, once the work the limit is for is done (ADR
// 0079). Whatever the handler waits on afterwards needs a limit of its own.
//
// It returns an error when the limit has already passed, for the handler to
// return instead of going on: what ended the context, the timeout, which
// wraps context.DeadlineExceeded, or the client that left before it.
// Clearing again returns the same. Without a limit, there is nothing to
// clear, and it returns nil.
func ClearTimeout(ctx context.Context) error {
	clearTimeout, ok := ctx.Value(clearTimeoutKey{}).(func() error)
	if !ok {
		return nil
	}
	return clearTimeout()
}
