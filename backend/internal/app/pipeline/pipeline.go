// Package pipeline is the request pipeline of a server binary: one root mux,
// the middleware chain every request passes through and the central error
// handler. It knows no surface. A composition root builds the surfaces it
// serves and mounts them with New, so the same pipeline works for any subset
// of them.
package pipeline

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/apotourlyan/ludustudii/internal/infra/logging"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
)

// MaxBodyBytes is the largest request body the pipeline accepts; larger bodies
// are rejected with 413 Payload Too Large on every surface.
const MaxBodyBytes = 1 << 20

// Surface is an independently built part of the HTTP server, such as the
// probes, the API or the client app. It owns a set of patterns on the root
// mux and registers them in Mount. Surfaces must not register conflicting
// patterns; http.ServeMux panics when they do.
type Surface interface {
	Mount(mux *http.ServeMux)
}

// QuietSurface is a Surface polled often enough, such as by a container
// platform, that its request summaries log at debug level at every status.
type QuietSurface interface {
	Surface
	// QuietPaths returns the exact URL paths whose summaries are quiet.
	QuietPaths() []string
}

// New mounts surfaces on one root mux and wraps it with the nosniff header,
// recovery, request IDs, request logging and the body limit, reporting errors
// to onError. Each request's context carries its log attribute set
// (logging.WithAttrSet), which starts with its request_id attribute. The root
// mux is served with httpkit.ServeMux, because http.ServeMux has no hook for
// its own 404 and 405: a request that matches no surface goes to onError as
// httpkit.ErrNotFound, or as httpkit.ErrMethodNotAllowed with the mux's Allow
// header, so every subset of surfaces answers it in the shared error shape.
func New(log *slog.Logger, onError httpkit.ErrorHandler, surfaces ...Surface) http.Handler {
	mux := http.NewServeMux()
	quiet := map[string]struct{}{}
	for _, s := range surfaces {
		s.Mount(mux)
		if q, ok := s.(QuietSurface); ok {
			for _, path := range q.QuietPaths() {
				quiet[path] = struct{}{}
			}
		}
	}
	return withMiddleware(log, onError, quiet, httpkit.ServeMux(mux, onError))
}

// ErrorHandler returns the central error handler, which writes the shared JSON
// error shape and logs with log. Surfaces report their errors to it.
func ErrorHandler(log *slog.Logger) httpkit.ErrorHandler {
	return func(w http.ResponseWriter, r *http.Request, err error) { httpErrorHandler(log, w, r, err) }
}

// withMiddleware wraps h with the production middleware chain, reporting
// errors to onError. Requests to quietPaths log their summaries at debug.
func withMiddleware(log *slog.Logger, onError httpkit.ErrorHandler, quietPaths map[string]struct{}, h http.Handler) http.Handler {
	handler := httpkit.Chain(
		// Outermost, so every response carries it, a recovered panic's and
		// the mux's 404 and 405 included.
		httpkit.NoSniff(),
		httpkit.Recover(onError),
		// The request's log attribute set starts with its ID. Steps inside
		// the request add to it, and the summary, written last, carries
		// what they added (ADR 0056).
		httpkit.RequestID(func(ctx context.Context, id string) context.Context {
			ctx = logging.WithAttrSet(ctx)
			logging.AddAttrs(ctx, slog.String("request_id", id))
			return ctx
		}),
		// RequestLogger reads the pattern the muxes set on the request, so no
		// middleware after it may replace the request.
		httpkit.RequestLogger(log, httpkit.RequestLoggerConfig{QuietPaths: quietPaths}),
		// Handle panics before the logger records the final response.
		httpkit.Recover(onError),
		httpkit.AsMiddleware(httpkit.BodyLimit(MaxBodyBytes), onError),
	)(h)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(httpkit.NewResponseWriter(w, r), r)
	})
}
