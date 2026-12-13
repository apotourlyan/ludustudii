//go:build unit

package httpkit

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestChain(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		count int
		stop  bool
		want  []string
	}{
		{name: "empty", want: []string{"handler"}},
		{name: "request and response order", count: 2, want: []string{"outer before", "inner before", "handler", "inner after", "outer after"}},
		{name: "short circuit", count: 2, stop: true, want: []string{"outer before", "outer after"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var calls []string
			middleware := func(name string, stop bool) Middleware {
				return func(next http.Handler) http.Handler {
					return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						calls = append(calls, name+" before")
						if !stop {
							next.ServeHTTP(w, r)
						}
						calls = append(calls, name+" after")
					})
				}
			}
			var middlewares []Middleware
			if tc.count != 0 {
				middlewares = []Middleware{middleware("outer", tc.stop), middleware("inner", false)}
			}
			chain := Chain(middlewares...)
			for range 2 {
				calls = nil
				handler := chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls = append(calls, "handler") }))
				handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
				if !slices.Equal(calls, tc.want) {
					t.Fatalf("calls: %v, want %v", calls, tc.want)
				}
			}
		})
	}
}

// AsMiddleware runs route middleware before routing: next gets the request
// the middleware passes on, and the middleware's error goes to onError, with
// the request AsMiddleware's handler got, instead of next.
func TestAsMiddleware(t *testing.T) {
	t.Parallel()
	errStop := &StatusError{Code: http.StatusTeapot}
	for _, tc := range []struct {
		name   string
		stop   bool
		status int
		calls  []string
	}{
		{name: "passes", status: http.StatusNoContent, calls: []string{"middleware", "next"}},
		{name: "fails", stop: true, status: http.StatusTeapot, calls: []string{"middleware", "onError"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			var calls []string
			m := func(next HandlerFunc) HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) error {
					calls = append(calls, "middleware")
					if tc.stop {
						return errStop
					}
					return next(w, r)
				}
			}
			onError := func(w http.ResponseWriter, got *http.Request, err error) {
				calls = append(calls, "onError")
				if got != r || err != errStop { //nolint:errorlint // onError must get the middleware's error as is.
					t.Errorf("onError got %v and another request (%t); want %v and the original", err, got != r, errStop)
				}
				w.WriteHeader(StatusCode(err))
			}
			next := http.HandlerFunc(func(w http.ResponseWriter, got *http.Request) {
				calls = append(calls, "next")
				if got != r {
					t.Error("next got a request other than the original")
				}
				w.WriteHeader(http.StatusNoContent)
			})
			rec := httptest.NewRecorder()
			AsMiddleware(m, onError)(next).ServeHTTP(rec, r)
			if rec.Code != tc.status || !slices.Equal(calls, tc.calls) {
				t.Fatalf("status %d, calls %v; want %d, %v", rec.Code, calls, tc.status, tc.calls)
			}
		})
	}
}
