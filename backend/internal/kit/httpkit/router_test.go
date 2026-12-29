//go:build unit

package httpkit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// passThrough stands in for Protected and Active where a test doesn't care
// about them.
func passThrough(next HandlerFunc) HandlerFunc { return next }

func TestAPI(t *testing.T) {
	t.Parallel()
	ok := func(w http.ResponseWriter, _ *http.Request) error { return NoContent(w, http.StatusOK) }
	var gotErr error
	api := NewAPI(APIConfig{
		Timeout: time.Minute,
		OnError: func(w http.ResponseWriter, _ *http.Request, err error) {
			gotErr = err
			w.WriteHeader(StatusCode(err))
		},
		Protected: []RouteMiddleware{passThrough},
		Active:    []RouteMiddleware{passThrough},
	})
	api.HandleFunc("GET /items", ok)
	api.HandleFunc("POST /items", ok)
	api.HandleFunc("GET /items/due", ok)
	api.HandleFunc("GET /items/{id}", ok)
	api.HandleFunc("PUT /items/{id}", ok)
	api.HandleFunc("DELETE /items/{id}", ok)
	api.HandleFunc("POST /jobs", ok)
	api.HandleFunc("PATCH /jobs", ok)

	for _, tc := range []struct {
		method, path string
		status       int
		pattern      string
		allow        string
		err          error
	}{
		{http.MethodGet, "/items", 200, "GET /items", "", nil},
		{http.MethodHead, "/items", 200, "GET /items", "", nil},
		{http.MethodPost, "/items", 200, "POST /items", "", nil},
		{http.MethodGet, "/items/due", 200, "GET /items/due", "", nil},
		{http.MethodDelete, "/items/1", 200, "DELETE /items/{id}", "", nil},
		{http.MethodPut, "/items", 405, "", "GET, HEAD, POST", ErrMethodNotAllowed},
		// PUT and DELETE /items/due reach the {id} handlers, so Allow lists
		// them.
		{http.MethodPost, "/items/due", 405, "", "DELETE, GET, HEAD, PUT", ErrMethodNotAllowed},
		{http.MethodPatch, "/items/1", 405, "", "DELETE, GET, HEAD, PUT", ErrMethodNotAllowed},
		{http.MethodHead, "/jobs", 405, "", "PATCH, POST", ErrMethodNotAllowed},
		{http.MethodGet, "/items/1/x", 404, "", "", ErrNotFound},
		{http.MethodGet, "/nope", 404, "", "", ErrNotFound},
	} {
		gotErr = nil
		rec := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
		api.ServeHTTP(rec, r)
		if rec.Code != tc.status || r.Pattern != tc.pattern {
			t.Errorf("%s %s: %d %q, want %d %q", tc.method, tc.path, rec.Code, r.Pattern, tc.status, tc.pattern)
		}
		if got := rec.Header().Get("Allow"); got != tc.allow {
			t.Errorf("%s %s Allow: %q, want %q", tc.method, tc.path, got, tc.allow)
		}
		if !errors.Is(gotErr, tc.err) {
			t.Errorf("%s %s error: %v, want %v", tc.method, tc.path, gotErr, tc.err)
		}
	}
}

// ServeMux serves matched requests through the mux and reports its 404
// and 405. The mux's redirects to cleaned paths and its 400 for "*" pass
// through, even where the cleaned path matches no pattern for the method.
func TestServeMux(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("POST /items", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	var gotErr error
	handler := ServeMux(mux, func(w http.ResponseWriter, _ *http.Request, err error) {
		gotErr = err
		w.WriteHeader(StatusCode(err))
	})
	for _, tc := range []struct {
		method, path string
		status       int
		pattern      string
		allow        string
		err          error
	}{
		{http.MethodGet, "/items", 204, "GET /items", "", nil},
		{http.MethodGet, "/x/../items", 307, "GET /items", "", nil},
		{http.MethodPut, "/x/../items", 307, "", "", nil},
		{http.MethodGet, "/nope//", 307, "", "", nil},
		{http.MethodOptions, "*", 400, "", "", nil},
		{http.MethodPut, "/items", 405, "", "GET, HEAD, POST", ErrMethodNotAllowed},
		{http.MethodGet, "/nope", 404, "", "", ErrNotFound},
	} {
		gotErr = nil
		rec := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
		handler.ServeHTTP(rec, r)
		if rec.Code != tc.status || r.Pattern != tc.pattern {
			t.Errorf("%s %s: %d %q, want %d %q", tc.method, tc.path, rec.Code, r.Pattern, tc.status, tc.pattern)
		}
		if got := rec.Header().Get("Allow"); got != tc.allow {
			t.Errorf("%s %s Allow: %q, want %q", tc.method, tc.path, got, tc.allow)
		}
		if !errors.Is(gotErr, tc.err) {
			t.Errorf("%s %s error: %v, want %v", tc.method, tc.path, gotErr, tc.err)
		}
	}
}

func TestAPI_PathValues(t *testing.T) {
	t.Parallel()
	var deckID, cardID string
	api := NewAPI(APIConfig{
		Timeout:   time.Minute,
		OnError:   func(http.ResponseWriter, *http.Request, error) { t.Error("unexpected handler error") },
		Protected: []RouteMiddleware{passThrough},
		Active:    []RouteMiddleware{passThrough},
	})
	api.HandleFunc("GET /decks/{deckId}/cards/{cardId}", func(w http.ResponseWriter, r *http.Request) error {
		deckID, cardID = r.PathValue("deckId"), r.PathValue("cardId")
		return NoContent(w, http.StatusNoContent)
	})
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/decks/d%2F1/cards/c2", nil))
	if rec.Code != http.StatusNoContent || deckID != "d/1" || cardID != "c2" {
		t.Fatalf("got %d deckId=%q cardId=%q, want 204 deckId=%q cardId=%q", rec.Code, deckID, cardID, "d/1", "c2")
	}
}

// Route middleware runs in order after the mux has matched, so a middleware
// that passes on a new request leaves the pattern on the request the caller
// passed in, and unmatched requests skip it.
func TestAPI_RouteMiddleware(t *testing.T) {
	t.Parallel()

	type key struct{}
	var order []string
	mark := func(name string) RouteMiddleware {
		return func(next HandlerFunc) HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) error {
				order = append(order, name)
				return next(w, r.WithContext(context.WithValue(r.Context(), key{}, name)))
			}
		}
	}
	var seen any
	api := NewAPI(APIConfig{
		Timeout: time.Minute,
		OnError: func(w http.ResponseWriter, _ *http.Request, err error) {
			w.WriteHeader(StatusCode(err))
		},
		Route:     []RouteMiddleware{mark("outer"), mark("inner")},
		Protected: []RouteMiddleware{passThrough},
		Active:    []RouteMiddleware{passThrough},
	})
	api.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) error {
		seen = r.Context().Value(key{})
		return NoContent(w, http.StatusNoContent)
	})

	rec := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/items/1", nil)
	api.ServeHTTP(rec, r)
	if rec.Code != http.StatusNoContent {
		t.Errorf("status: got %d, want %d", rec.Code, http.StatusNoContent)
	}
	if r.Pattern != "GET /items/{id}" {
		t.Errorf("pattern on the caller's request: got %q", r.Pattern)
	}
	if len(order) != 2 || order[0] != "outer" || order[1] != "inner" {
		t.Errorf("middleware order: got %v, want [outer inner]", order)
	}
	if seen != "inner" {
		t.Errorf("handler context: got %v, want the innermost middleware's", seen)
	}

	order = nil
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/nope", nil))
	if rec.Code != http.StatusNotFound || len(order) != 0 {
		t.Errorf("unmatched request: status %d, middleware %v", rec.Code, order)
	}
}

// HandleFunc runs Route, then Protected, then Active, then the route's own
// middleware, in order, before the handler. HandleBackgroundFunc runs
// Route, Protected and the route's own, skipping Active, and
// HandlePublicFunc runs Route and the route's own. Protected sees the
// context Route set, and a step's error stops the steps after it
// ("handler" is missing from the order) and goes to OnError, which answers
// it.
func TestAPI_RegistrationMiddleware(t *testing.T) {
	t.Parallel()

	type key struct{}
	var order []string
	mark := func(name string) RouteMiddleware {
		return func(next HandlerFunc) HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) error {
				order = append(order, name)
				return next(w, r)
			}
		}
	}
	route := func(next HandlerFunc) HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) error {
			order = append(order, "route")
			return next(w, r.WithContext(context.WithValue(r.Context(), key{}, "route")))
		}
	}
	// reject fails with 401 unless the request asks to be let through, and
	// records the context it saw to show that Protected runs inside Route.
	errRejected := &StatusError{Code: http.StatusUnauthorized}
	var rejectSaw any
	reject := Before(func(r *http.Request) (*http.Request, error) {
		order = append(order, "reject")
		rejectSaw = r.Context().Value(key{})
		if r.Header.Get("X-Allow") != "" {
			return r, nil
		}
		return nil, errRejected
	})

	var gotErr error
	api := NewAPI(APIConfig{
		Timeout: time.Minute,
		OnError: func(w http.ResponseWriter, _ *http.Request, err error) {
			gotErr = err
			w.WriteHeader(StatusCode(err))
		},
		Route:     []RouteMiddleware{route},
		Protected: []RouteMiddleware{mark("first"), mark("second"), reject},
		Active:    []RouteMiddleware{mark("active"), mark("active 2")},
	})
	h := func(w http.ResponseWriter, _ *http.Request) error {
		order = append(order, "handler")
		return NoContent(w, http.StatusNoContent)
	}
	api.HandleFunc("GET /private", h, mark("own"), mark("own 2"))
	api.HandleBackgroundFunc("GET /background", h, mark("own"))
	api.HandleBackgroundFunc("GET /background-bare", h)
	api.HandlePublicFunc("GET /public", h, mark("own"))
	api.HandlePublicFunc("GET /bare", h)

	for _, tc := range []struct {
		name, path string
		allow      bool
		status     int
		err        error
		order      []string
		rejectSaw  any
	}{
		{"protected, rejected", "/private", false, http.StatusUnauthorized, errRejected, []string{"route", "first", "second", "reject"}, "route"},
		{"protected, allowed", "/private", true, http.StatusNoContent, nil, []string{"route", "first", "second", "reject", "active", "active 2", "own", "own 2", "handler"}, "route"},
		{"background, rejected", "/background", false, http.StatusUnauthorized, errRejected, []string{"route", "first", "second", "reject"}, "route"},
		{"background, allowed", "/background", true, http.StatusNoContent, nil, []string{"route", "first", "second", "reject", "own", "handler"}, "route"},
		{"background, none of its own", "/background-bare", true, http.StatusNoContent, nil, []string{"route", "first", "second", "reject", "handler"}, "route"},
		{"public", "/public", false, http.StatusNoContent, nil, []string{"route", "own", "handler"}, nil},
		{"public, none of its own", "/bare", false, http.StatusNoContent, nil, []string{"route", "handler"}, nil},
	} {
		order, rejectSaw, gotErr = nil, nil, nil
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil)
		if tc.allow {
			r.Header.Set("X-Allow", "1")
		}
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, r)
		if rec.Code != tc.status {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.status)
		}
		if gotErr != tc.err { //nolint:errorlint // OnError must get the step's error as is.
			t.Errorf("%s: OnError got %v, want %v", tc.name, gotErr, tc.err)
		}
		if !slices.Equal(order, tc.order) {
			t.Errorf("%s: order %v, want %v", tc.name, order, tc.order)
		}
		if rejectSaw != tc.rejectSaw {
			t.Errorf("%s: Protected saw context %v, want %v", tc.name, rejectSaw, tc.rejectSaw)
		}
	}
}

// A request's context ends after Timeout on every route but a background one,
// counted from before the first middleware: Route and the handler see the
// same deadline. A handler that waits past it fails with a deadline exceeded,
// which reaches OnError with the original request, whose context is still
// live.
func TestAPI_Timeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var deadlines []time.Duration
		record := func(r *http.Request) {
			if d, ok := r.Context().Deadline(); ok {
				deadlines = append(deadlines, d.Sub(start))
			}
		}
		var gotErr error
		api := NewAPI(APIConfig{
			OnError: func(w http.ResponseWriter, r *http.Request, err error) {
				gotErr = err
				if r.Context().Err() != nil {
					t.Error("OnError got a request whose context has ended")
				}
				w.WriteHeader(http.StatusInternalServerError)
			},
			Timeout: time.Minute,
			Route: []RouteMiddleware{Before(func(r *http.Request) (*http.Request, error) {
				record(r)
				return r, nil
			})},
			Protected: []RouteMiddleware{passThrough},
			Active:    []RouteMiddleware{passThrough},
		})
		h := func(w http.ResponseWriter, r *http.Request) error {
			record(r)
			return NoContent(w, http.StatusNoContent)
		}
		wait := func(_ http.ResponseWriter, r *http.Request) error {
			<-r.Context().Done()
			return r.Context().Err()
		}
		api.HandleFunc("GET /private", h)
		api.HandlePublicFunc("GET /public", h)
		api.HandleBackgroundFunc("GET /background", h)
		api.HandleFunc("GET /wait", wait)
		get := func(path string) {
			deadlines, gotErr = nil, nil
			api.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		}

		for _, path := range []string{"/private", "/public"} {
			get(path)
			if want := []time.Duration{time.Minute, time.Minute}; !slices.Equal(deadlines, want) {
				t.Errorf("%s: deadlines after %v, want %v", path, deadlines, want)
			}
		}
		get("/background")
		if len(deadlines) != 0 {
			t.Errorf("/background: deadlines after %v, want none", deadlines)
		}

		get("/wait")
		if !errors.Is(gotErr, context.DeadlineExceeded) {
			t.Errorf("/wait: OnError got %v, want %v", gotErr, context.DeadlineExceeded)
		}
		if elapsed := time.Since(start); elapsed != time.Minute {
			t.Errorf("/wait: took %v, want %v", elapsed, time.Minute)
		}
	})
}

func TestNewAPI_Panics(t *testing.T) {
	t.Parallel()
	onError := func(http.ResponseWriter, *http.Request, error) {}
	for _, tc := range []struct {
		name string
		cfg  APIConfig
	}{
		{"no OnError", APIConfig{Timeout: time.Minute, Protected: []RouteMiddleware{passThrough}, Active: []RouteMiddleware{passThrough}}},
		{"no Timeout", APIConfig{OnError: onError, Protected: []RouteMiddleware{passThrough}, Active: []RouteMiddleware{passThrough}}},
		{"negative Timeout", APIConfig{OnError: onError, Timeout: -1, Protected: []RouteMiddleware{passThrough}, Active: []RouteMiddleware{passThrough}}},
		{"nil Protected", APIConfig{OnError: onError, Timeout: time.Minute, Active: []RouteMiddleware{passThrough}}},
		{"empty Protected", APIConfig{OnError: onError, Timeout: time.Minute, Protected: []RouteMiddleware{}, Active: []RouteMiddleware{passThrough}}},
		{"nil Active", APIConfig{OnError: onError, Timeout: time.Minute, Protected: []RouteMiddleware{passThrough}}},
		{"empty Active", APIConfig{OnError: onError, Timeout: time.Minute, Protected: []RouteMiddleware{passThrough}, Active: []RouteMiddleware{}}},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: NewAPI didn't panic", tc.name)
				}
			}()
			NewAPI(tc.cfg)
		}()
	}
}
