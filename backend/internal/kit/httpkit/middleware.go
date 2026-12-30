package httpkit

import (
	"net/http"
	"slices"
)

// Middleware wraps a handler with request or response behavior. It runs
// before routing, around a mux, so it reaches every request, matched or
// not, and has no error to return: one that can fail is a RouteMiddleware
// run through AsMiddleware (ADR 0060).
type Middleware func(http.Handler) http.Handler

// Chain combines middleware in request order: the first runs outermost.
// With no middleware, the returned wrapper leaves the handler unchanged.
func Chain(middlewares ...Middleware) Middleware {
	return func(next http.Handler) http.Handler {
		return wrap(next, middlewares...)
	}
}

// RouteMiddleware wraps a route's handler after the Router's mux has matched
// the route, and returns its errors as the handler does, for the Router's
// ErrorHandler (ADR 0060).
type RouteMiddleware func(HandlerFunc) HandlerFunc

// AsMiddleware returns m as Middleware, to run before routing: next runs
// as m's next step, and an error from m goes to onError.
func AsMiddleware(m RouteMiddleware, onError ErrorHandler) Middleware {
	return func(next http.Handler) http.Handler {
		return AsHandler(m(func(w http.ResponseWriter, r *http.Request) error {
			next.ServeHTTP(w, r)
			return nil
		}), onError)
	}
}

// wrap returns h behind middlewares in request order: the first runs
// outermost. It serves both kinds of middleware: Middleware around an
// http.Handler, and RouteMiddleware around a HandlerFunc.
func wrap[H any, M ~func(H) H](h H, middlewares ...M) H {
	for _, middleware := range slices.Backward(middlewares) {
		h = middleware(h)
	}
	return h
}
