//go:build integration

package pipeline

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/testkit"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func TestMiddleware_PanicResponse(t *testing.T) {
	t.Parallel()
	log := discardLogger()
	onError := ErrorHandler(log)
	router := httpkit.NewRouter(httpkit.RouterConfig{
		OnError:          onError,
		Routes:           []httpkit.RouteMiddleware{func(next httpkit.HandlerFunc) httpkit.HandlerFunc { return next }},
		BackgroundRoutes: []httpkit.RouteMiddleware{func(next httpkit.HandlerFunc) httpkit.HandlerFunc { return next }},
	})
	router.HandleFunc("GET /api/panic", func(http.ResponseWriter, *http.Request) error { panic("boom") })
	// Like the API surface, the stand-in sets Cache-Control before its
	// handlers run; the recovered 500 keeps it.
	srv := httptest.NewServer(withMiddleware(log, onError, nil, httpkit.NoStore()(router)))
	t.Cleanup(srv.Close)
	resp := testkit.Do(t, srv, testkit.DoOpts{Method: http.MethodGet, Path: "/api/panic"})
	testkit.AssertStatus(t, resp, http.StatusInternalServerError)
	testkit.AssertJSON(t, resp.Body, `{"code":"unexpected_error"}`)
}

func TestMiddleware_ClientAppPanicResponse(t *testing.T) {
	t.Parallel()
	log := discardLogger()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(http.ResponseWriter, *http.Request) { panic("boom") })
	srv := httptest.NewServer(withMiddleware(log, ErrorHandler(log), nil, mux))
	t.Cleanup(srv.Close)
	resp := testkit.Do(t, srv, testkit.DoOpts{Method: http.MethodGet, Path: "/client"})
	testkit.AssertStatus(t, resp, http.StatusInternalServerError)
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type: got %q, want application/json", ct)
	}
	testkit.AssertJSON(t, resp.Body, `{"code":"unexpected_error"}`)
}
