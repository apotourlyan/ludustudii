//go:build unit

package router

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/apotourlyan/ludustudii/internal/infra/logging"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
)

// testSurface serves GET on each of its paths with 200.
type testSurface struct {
	paths []string
}

func (s testSurface) Mount(mux *http.ServeMux) {
	for _, path := range s.paths {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	}
}

// funcSurface mounts what its function registers.
type funcSurface func(mux *http.ServeMux)

func (s funcSurface) Mount(mux *http.ServeMux) { s(mux) }

// quietSurface is a testSurface whose paths are quiet.
type quietSurface struct {
	testSurface
}

func (s quietSurface) QuietPaths() []string { return s.paths }

func requestRecords(t *testing.T, logs string) []map[string]any {
	t.Helper()
	var records []map[string]any
	for line := range strings.Lines(logs) {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatal(err)
		}
		if record["msg"] == "request" {
			records = append(records, record)
		}
	}
	return records
}

func TestNew_MountsSurfaces(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		path, level, route string
		status             int
	}{
		{"/a", "INFO", "GET /a", http.StatusOK},
		{"/b", "INFO", "GET /b", http.StatusOK},
		{"/quiet", "DEBUG", "GET /quiet", http.StatusOK},
		// No surface claims the path, so the router reports not_found.
		{"/none", "WARN", "", http.StatusNotFound},
	} {
		t.Run(tc.path, func(t *testing.T) {
			t.Parallel()
			var logs bytes.Buffer
			level := new(slog.LevelVar)
			level.Set(slog.LevelDebug)
			log, err := logging.New(logging.Config{Level: level, Format: logging.FormatJSON, Output: &logs})
			if err != nil {
				t.Fatal(err)
			}
			handler := New(log, ErrorHandler(log),
				testSurface{paths: []string{"/a"}},
				testSurface{paths: []string{"/b"}},
				quietSurface{testSurface{paths: []string{"/quiet"}}},
			)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil))
			if rec.Code != tc.status {
				t.Fatalf("status: %d, want %d", rec.Code, tc.status)
			}
			if rec.Header().Get("X-Request-Id") == "" {
				t.Fatal("middleware did not run")
			}
			records := requestRecords(t, logs.String())
			if len(records) != 1 || records[0]["level"] != tc.level || records[0]["route"] != tc.route {
				t.Fatalf("request records: %v, want one at %s for route %q", records, tc.level, tc.route)
			}
		})
	}
}

// A request no surface claims gets the shared error shape, with the mux's
// Allow header when patterns on its path take other methods.
func TestNew_UnmatchedRequests(t *testing.T) {
	t.Parallel()
	log := slog.New(slog.DiscardHandler)
	handler := New(log, ErrorHandler(log), testSurface{paths: []string{"/a"}})
	for _, tc := range []struct {
		method, path string
		status       int
		body, allow  string
	}{
		{http.MethodGet, "/none", http.StatusNotFound, "{\"code\":\"not_found\"}\n", ""},
		{http.MethodHead, "/none", http.StatusNotFound, "", ""},
		{http.MethodPost, "/a", http.StatusMethodNotAllowed, "{\"code\":\"method_not_allowed\"}\n", "GET, HEAD"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil))
			if rec.Code != tc.status || rec.Body.String() != tc.body {
				t.Fatalf("response: %d %q, want %d %q", rec.Code, rec.Body.String(), tc.status, tc.body)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type: %q, want application/json", got)
			}
			if got := rec.Header().Get("Allow"); got != tc.allow {
				t.Errorf("Allow: %q, want %q", got, tc.allow)
			}
		})
	}
}

// Every response carries X-Content-Type-Options: nosniff, whether a handler
// writes it, returns an error or panics, no surface claims the path, or a
// file server sends it.
func TestNew_NoSniff(t *testing.T) {
	t.Parallel()
	log := slog.New(slog.DiscardHandler)
	onError := ErrorHandler(log)
	handler := New(log, onError, funcSurface(func(mux *http.ServeMux) {
		mux.HandleFunc("GET /ok", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
		mux.Handle("GET /error", httpkit.AsHandler(func(http.ResponseWriter, *http.Request) error {
			return errors.New("boom")
		}, onError))
		mux.HandleFunc("GET /panic", func(http.ResponseWriter, *http.Request) { panic("boom") })
		mux.Handle("GET /static/", http.StripPrefix("/static", http.FileServerFS(fstest.MapFS{
			"app.js": {Data: []byte("console.log(1)")},
		})))
	}))
	for _, tc := range []struct {
		name, path string
		status     int
	}{
		{"success", "/ok", http.StatusOK},
		{"handler error", "/error", http.StatusInternalServerError},
		{"panic", "/panic", http.StatusInternalServerError},
		{"unknown path", "/none", http.StatusNotFound},
		{"static file", "/static/app.js", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil))
			if rec.Code != tc.status {
				t.Fatalf("status: %d, want %d", rec.Code, tc.status)
			}
			if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options: %q, want nosniff", got)
			}
		})
	}
}

func TestNew_ConflictingSurfacesPanic(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("conflicting surfaces mounted without a panic")
		}
	}()
	log := slog.New(slog.DiscardHandler)
	New(log, ErrorHandler(log), testSurface{paths: []string{"/a"}}, testSurface{paths: []string{"/a"}})
}

func TestMiddleware_FinalResponseLogging(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, path   string
		status       int
		level, route string
	}{
		{"panic", "/api/panic", 500, "ERROR", "GET /api/panic"},
		// BodyLimit rejects a known oversized body before the mux matches a
		// route.
		{"body limit", "/api/committed", 413, "WARN", ""},
		{"committed error", "/api/committed", 202, "INFO", "GET /api/committed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var logs bytes.Buffer
			log, err := logging.New(logging.Config{Format: logging.FormatJSON, Output: &logs})
			if err != nil {
				t.Fatal(err)
			}
			onError := ErrorHandler(log)
			api := httpkit.NewAPI(httpkit.APIConfig{
				Timeout:   time.Minute,
				OnError:   onError,
				Protected: []httpkit.RouteMiddleware{func(next httpkit.HandlerFunc) httpkit.HandlerFunc { return next }},
				Active:    []httpkit.RouteMiddleware{func(next httpkit.HandlerFunc) httpkit.HandlerFunc { return next }},
			})
			api.HandleFunc("GET /api/panic", func(http.ResponseWriter, *http.Request) error { panic("boom") })
			api.HandleFunc("GET /api/committed", func(w http.ResponseWriter, _ *http.Request) error {
				w.WriteHeader(http.StatusAccepted)
				return errors.New("after commit")
			})
			handler := withMiddleware(log, onError, nil, api)
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil)
			if tc.name == "body limit" {
				r.Method = http.MethodPost
				r.ContentLength = MaxBodyBytes + 1
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, r)
			if rec.Code != tc.status {
				t.Fatalf("status: %d, want %d", rec.Code, tc.status)
			}
			records := requestRecords(t, logs.String())
			if len(records) != 1 {
				t.Fatalf("request records: %d, want 1", len(records))
			}
			record := records[0]
			if record["status"] != float64(tc.status) || record["level"] != tc.level || record["route"] != tc.route {
				t.Fatalf("record: %+v", record)
			}
			if record["request_id"] != rec.Header().Get("X-Request-Id") {
				t.Fatal("request ID missing from context")
			}
			if tc.name == "committed error" && strings.Contains(logs.String(), "Unhandled error") {
				t.Fatal("committed error was logged")
			}
			if rec.Body.Len() != 0 && tc.name == "committed error" {
				t.Fatal("committed error changed body")
			}
		})
	}
}

// What a route's middleware adds to the request's log attribute set, as the
// API does with the session, reaches every record of the request: the
// handler error's and the recovered panic's, which the error handler logs
// outside the route, and the summary, which the request logger writes
// after them all (ADR 0056).
func TestMiddleware_RouteAttrsOnEveryRecord(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, path string
		status     int
		records    []string
	}{
		{"success", "/api/ok", http.StatusOK, []string{"request"}},
		{"handler error", "/api/error", http.StatusInternalServerError, []string{"Unhandled error", "request"}},
		{"panic", "/api/panic", http.StatusInternalServerError, []string{"Unhandled error", "request"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var logs bytes.Buffer
			log, err := logging.New(logging.Config{Format: logging.FormatJSON, Output: &logs})
			if err != nil {
				t.Fatal(err)
			}
			onError := ErrorHandler(log)
			api := httpkit.NewAPI(httpkit.APIConfig{
				Timeout: time.Minute,
				OnError: onError,
				Route: []httpkit.RouteMiddleware{func(next httpkit.HandlerFunc) httpkit.HandlerFunc {
					return func(w http.ResponseWriter, r *http.Request) error {
						logging.AddAttrs(r.Context(), slog.String("user_id", "u"), slog.String("session_id", "s"))
						// Pass on a new request, as authentication does.
						return next(w, r.WithContext(context.WithoutCancel(r.Context())))
					}
				}},
				Protected: []httpkit.RouteMiddleware{func(next httpkit.HandlerFunc) httpkit.HandlerFunc { return next }},
				Active:    []httpkit.RouteMiddleware{func(next httpkit.HandlerFunc) httpkit.HandlerFunc { return next }},
			})
			api.HandleFunc("GET /api/ok", func(w http.ResponseWriter, _ *http.Request) error {
				w.WriteHeader(http.StatusOK)
				return nil
			})
			api.HandleFunc("GET /api/error", func(http.ResponseWriter, *http.Request) error { return errors.New("boom") })
			api.HandleFunc("GET /api/panic", func(http.ResponseWriter, *http.Request) error { panic("boom") })
			rec := httptest.NewRecorder()
			withMiddleware(log, onError, nil, api).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil))
			if rec.Code != tc.status {
				t.Fatalf("status: %d, want %d", rec.Code, tc.status)
			}

			var msgs []string
			for line := range strings.Lines(logs.String()) {
				var record map[string]any
				if err := json.Unmarshal([]byte(line), &record); err != nil {
					t.Fatal(err)
				}
				msgs = append(msgs, fmt.Sprint(record["msg"]))
				if record["user_id"] != "u" || record["session_id"] != "s" || record["request_id"] != rec.Header().Get("X-Request-Id") {
					t.Errorf("record %q: got user_id %v, session_id %v, request_id %v; want u, s and the response's",
						record["msg"], record["user_id"], record["session_id"], record["request_id"])
				}
			}
			if !slices.Equal(msgs, tc.records) {
				t.Errorf("records: got %q, want %q", msgs, tc.records)
			}
		})
	}
}

// Before routing, the chain runs recovery, request IDs, the request logger
// and the server-wide body limit; after the API's mux, a route runs the
// API's Route and Protected middleware, then its own, then the handler. A
// route's steps see the request ID, and the logger records the response
// that any of them ends the request with, a panic's too. A body declared
// over the server-wide limit stops before routing.
func TestMiddleware_Order(t *testing.T) {
	t.Parallel()
	errOwn := &httpkit.StatusError{Code: http.StatusTeapot}
	for _, tc := range []struct {
		name, fail string
		length     int64
		status     int
		level      string
		route      string
		steps      []string
	}{
		{"passes", "", 0, http.StatusNoContent, "INFO", "GET /api/x", []string{"route", "protected", "own", "handler"}},
		{"own middleware fails", "error", 0, http.StatusTeapot, "WARN", "GET /api/x", []string{"route", "protected", "own"}},
		{"own middleware panics", "panic", 0, http.StatusInternalServerError, "ERROR", "GET /api/x", []string{"route", "protected", "own"}},
		{"body over the server-wide limit", "", MaxBodyBytes + 1, http.StatusRequestEntityTooLarge, "WARN", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var logs bytes.Buffer
			log, err := logging.New(logging.Config{Format: logging.FormatJSON, Output: &logs})
			if err != nil {
				t.Fatal(err)
			}
			var steps []string
			step := func(name string) httpkit.RouteMiddleware {
				return func(next httpkit.HandlerFunc) httpkit.HandlerFunc {
					return func(w http.ResponseWriter, r *http.Request) error {
						steps = append(steps, name)
						if w.Header().Get("X-Request-Id") == "" {
							t.Errorf("%s ran without a request ID", name)
						}
						if name == "own" {
							switch tc.fail {
							case "error":
								return errOwn
							case "panic":
								panic("boom")
							}
						}
						return next(w, r)
					}
				}
			}
			onError := ErrorHandler(log)
			api := httpkit.NewAPI(httpkit.APIConfig{
				Timeout:   time.Minute,
				OnError:   onError,
				Route:     []httpkit.RouteMiddleware{step("route")},
				Protected: []httpkit.RouteMiddleware{step("protected")},
				Active:    []httpkit.RouteMiddleware{func(next httpkit.HandlerFunc) httpkit.HandlerFunc { return next }},
			})
			api.HandleFunc("GET /api/x", func(w http.ResponseWriter, _ *http.Request) error {
				steps = append(steps, "handler")
				return httpkit.NoContent(w, http.StatusNoContent)
			}, step("own"))

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/x", nil)
			r.ContentLength = tc.length
			rec := httptest.NewRecorder()
			withMiddleware(log, onError, nil, api).ServeHTTP(rec, r)

			if rec.Code != tc.status {
				t.Errorf("status: got %d, want %d", rec.Code, tc.status)
			}
			if !slices.Equal(steps, tc.steps) {
				t.Errorf("steps: got %v, want %v", steps, tc.steps)
			}
			records := requestRecords(t, logs.String())
			if len(records) != 1 {
				t.Fatalf("request records: got %d, want 1", len(records))
			}
			record := records[0]
			if record["status"] != float64(tc.status) || record["level"] != tc.level || record["route"] != tc.route ||
				record["request_id"] != rec.Header().Get("X-Request-Id") {
				t.Errorf("record: %+v; want status %d at %s, route %q and the response's request ID", record, tc.status, tc.level, tc.route)
			}
		})
	}
}
