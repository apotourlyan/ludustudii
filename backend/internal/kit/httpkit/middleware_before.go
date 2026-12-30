package httpkit

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// RequestFunc returns the request to serve in place of r, or an error to
// answer instead. On success, the request it returns is never nil.
type RequestFunc func(r *http.Request) (*http.Request, error)

// Before returns route middleware that runs f before the next handler and
// serves the request f returns. An error from f is returned as is, and the
// next handler doesn't run.
func Before(f RequestFunc) RouteMiddleware {
	return func(next HandlerFunc) HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) error {
			served, err := f(r)
			if err != nil {
				return err
			}
			return next(w, served)
		}
	}
}

// BeforeWithin is Before with a limit on f alone: f gets a request whose
// context ends after limit. The request f returns doesn't carry the limit, so
// the next handler can run on, as an event stream does (ADR 0077). That's
// why the context has no deadline, which the returned request would inherit:
// a timer cancels it, and is stopped once f returns.
//
// When f runs out of time, the error wraps context.DeadlineExceeded, whatever
// f returned, and the next handler doesn't run. It doesn't wrap f's
// context.Canceled, which would pass for a client that left (ADR 0050).
//
// BeforeWithin panics when limit isn't positive, which is a wiring error:
// every request would fail at once.
func BeforeWithin(limit time.Duration, f RequestFunc) RouteMiddleware {
	if limit <= 0 {
		panic("httpkit.BeforeWithin: limit isn't positive")
	}
	return func(next HandlerFunc) HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) error {
			// Canceled once the route is done: the request f returns has it.
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			timer := time.AfterFunc(limit, cancel)
			served, err := f(r.WithContext(ctx))
			if inTime := timer.Stop(); !inTime {
				//nolint:errorlint // Wrapping err's context.Canceled would pass for a client that left.
				return fmt.Errorf("%w after %s: %v", context.DeadlineExceeded, limit, err)
			}
			if err != nil {
				return err
			}
			return next(w, served)
		}
	}
}
