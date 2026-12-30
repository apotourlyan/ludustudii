//go:build unit

package httpkit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// passThrough stands in for a router's middleware where a test doesn't care
// about it.
func passThrough(next HandlerFunc) HandlerFunc { return next }

func TestRouter(t *testing.T) {
	t.Parallel()
	ok := func(w http.ResponseWriter, _ *http.Request) error { return NoContent(w, http.StatusOK) }
	var gotErr error
	router := NewRouter(RouterConfig{
		OnError: func(w http.ResponseWriter, _ *http.Request, err error) {
			gotErr = err
			w.WriteHeader(StatusCode(err))
		},
		Routes:           []RouteMiddleware{passThrough},
		BackgroundRoutes: []RouteMiddleware{passThrough},
	})
	router.HandleFunc("GET /items", ok)
	router.HandleFunc("POST /items", ok)
	router.HandleFunc("GET /items/due", ok)
	router.HandleFunc("GET /items/{id}", ok)
	router.HandleFunc("PUT /items/{id}", ok)
	router.HandleFunc("DELETE /items/{id}", ok)
	router.HandleFunc("POST /jobs", ok)
	router.HandleFunc("PATCH /jobs", ok)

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
		router.ServeHTTP(rec, r)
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

func TestRouter_PathValues(t *testing.T) {
	t.Parallel()
	var deckID, cardID string
	router := NewRouter(RouterConfig{
		OnError:          func(http.ResponseWriter, *http.Request, error) { t.Error("unexpected handler error") },
		Routes:           []RouteMiddleware{passThrough},
		BackgroundRoutes: []RouteMiddleware{passThrough},
	})
	router.HandleFunc("GET /decks/{deckId}/cards/{cardId}", func(w http.ResponseWriter, r *http.Request) error {
		deckID, cardID = r.PathValue("deckId"), r.PathValue("cardId")
		return NoContent(w, http.StatusNoContent)
	})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/decks/d%2F1/cards/c2", nil))
	if rec.Code != http.StatusNoContent || deckID != "d/1" || cardID != "c2" {
		t.Fatalf("got %d deckId=%q cardId=%q, want 204 deckId=%q cardId=%q", rec.Code, deckID, cardID, "d/1", "c2")
	}
}

// Route middleware runs in order after the mux has matched, so a middleware
// that passes on a new request leaves the pattern on the request the caller
// passed in, and unmatched requests skip it.
func TestRouter_RouteMiddleware(t *testing.T) {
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
	router := NewRouter(RouterConfig{
		OnError: func(w http.ResponseWriter, _ *http.Request, err error) {
			w.WriteHeader(StatusCode(err))
		},
		Routes:           []RouteMiddleware{mark("outer"), mark("inner")},
		BackgroundRoutes: []RouteMiddleware{passThrough},
	})
	router.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) error {
		seen = r.Context().Value(key{})
		return NoContent(w, http.StatusNoContent)
	})

	rec := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/items/1", nil)
	router.ServeHTTP(rec, r)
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
	router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/nope", nil))
	if rec.Code != http.StatusNotFound || len(order) != 0 {
		t.Errorf("unmatched request: status %d, middleware %v", rec.Code, order)
	}
}

// Each registration runs its own list of the router's middleware, and nothing
// of the others', then the route's own, in order, before the handler. A step
// sees the context the step before it set, and its error stops the steps after
// it ("handler" is missing from the order) and goes to OnError, which answers
// it.
func TestRouter_RegistrationMiddleware(t *testing.T) {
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
	// reject fails with 401 unless the request asks to be let through, and
	// records the context it saw.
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
	router := NewRouter(RouterConfig{
		OnError: func(w http.ResponseWriter, _ *http.Request, err error) {
			gotErr = err
			w.WriteHeader(StatusCode(err))
		},
		Routes:           []RouteMiddleware{mark("routes"), reject, mark("routes 2")},
		BackgroundRoutes: []RouteMiddleware{mark("background"), reject, mark("background 2")},
		PublicRoutes:     []RouteMiddleware{mark("public"), mark("public 2")},
	})
	h := func(w http.ResponseWriter, _ *http.Request) error {
		order = append(order, "handler")
		return NoContent(w, http.StatusNoContent)
	}
	router.HandleFunc("GET /private", h, mark("own"), mark("own 2"))
	router.HandleFunc("GET /private-bare", h)
	router.HandleBackgroundFunc("GET /background", h, mark("own"))
	router.HandleBackgroundFunc("GET /background-bare", h)
	router.HandlePublicFunc("GET /public", h, mark("own"))
	router.HandlePublicFunc("GET /public-bare", h)

	for _, tc := range []struct {
		name, path string
		allow      bool
		status     int
		err        error
		order      []string
		rejectSaw  any
	}{
		{"private, rejected", "/private", false, http.StatusUnauthorized, errRejected, []string{"routes", "reject"}, "routes"},
		{"private, allowed", "/private", true, http.StatusNoContent, nil, []string{"routes", "reject", "routes 2", "own", "own 2", "handler"}, "routes"},
		{"private, none of its own", "/private-bare", true, http.StatusNoContent, nil, []string{"routes", "reject", "routes 2", "handler"}, "routes"},
		{"background, rejected", "/background", false, http.StatusUnauthorized, errRejected, []string{"background", "reject"}, "background"},
		{"background, allowed", "/background", true, http.StatusNoContent, nil, []string{"background", "reject", "background 2", "own", "handler"}, "background"},
		{"background, none of its own", "/background-bare", true, http.StatusNoContent, nil, []string{"background", "reject", "background 2", "handler"}, "background"},
		{"public", "/public", false, http.StatusNoContent, nil, []string{"public", "public 2", "own", "handler"}, nil},
		{"public, none of its own", "/public-bare", false, http.StatusNoContent, nil, []string{"public", "public 2", "handler"}, nil},
	} {
		order, rejectSaw, gotErr = nil, nil, nil
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil)
		if tc.allow {
			r.Header.Set("X-Allow", "1")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, r)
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
			t.Errorf("%s: reject saw context %v, want %v", tc.name, rejectSaw, tc.rejectSaw)
		}
	}
}

func TestNewRouter_Panics(t *testing.T) {
	t.Parallel()
	onError := func(http.ResponseWriter, *http.Request, error) {}
	some, empty := []RouteMiddleware{passThrough}, []RouteMiddleware{}
	for _, tc := range []struct {
		name string
		cfg  RouterConfig
	}{
		{"no OnError", RouterConfig{Routes: some, BackgroundRoutes: some}},
		{"nil Routes", RouterConfig{OnError: onError, BackgroundRoutes: some}},
		{"empty Routes", RouterConfig{OnError: onError, Routes: empty, BackgroundRoutes: some}},
		{"nil BackgroundRoutes", RouterConfig{OnError: onError, Routes: some}},
		{"empty BackgroundRoutes", RouterConfig{OnError: onError, Routes: some, BackgroundRoutes: empty}},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: NewRouter didn't panic", tc.name)
				}
			}()
			NewRouter(tc.cfg)
		}()
	}
}
