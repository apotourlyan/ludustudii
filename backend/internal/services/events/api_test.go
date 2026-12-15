//go:build integration

package events_test

import (
	"database/sql"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/app/router"
	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/internal/testkit/apitest"
)

const path = "/api/events"

// newServer serves the API surface alone on a new database, and returns it
// and the database.
func newServer(t *testing.T) (*httptest.Server, *sql.DB) {
	t.Helper()
	db := testkit.NewDB(t)
	log := slog.New(slog.DiscardHandler)
	onError := router.ErrorHandler(log)
	srv := httptest.NewServer(router.New(log, onError, apitest.New(t, db, onError)))
	t.Cleanup(srv.Close)
	return srv, db
}

// open opens u's event stream on srv.
func open(t *testing.T, srv *httptest.Server, u apitest.User) *testkit.Stream {
	t.Helper()
	return testkit.OpenStream(t, srv, testkit.DoOpts{
		Method: http.MethodGet, Path: path, Cookies: []*http.Cookie{u.Cookie},
	})
}

// The stream answers as the spec says, with headers that keep it open
// through proxies, and a HEAD answers as the stream does and ends.
func TestStream_Headers(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	u := apitest.NewUser(t, srv)

	s := open(t, srv, u)
	for name, want := range map[string]string{
		"Content-Type": "text/event-stream", "X-Accel-Buffering": "no", "Cache-Control": "no-store",
	} {
		if got := s.Header.Get(name); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}

	resp := testkit.Do(t, srv, testkit.DoOpts{Method: http.MethodHead, Path: path, Cookies: []*http.Cookie{u.Cookie}})
	testkit.AssertStatus(t, resp, http.StatusOK)
	if got := resp.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("HEAD Content-Type: got %q, want text/event-stream", got)
	}
}

func TestStream_Unauthenticated(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		resp := testkit.Do(t, srv, testkit.DoOpts{Method: method, Path: path})
		testkit.AssertStatus(t, resp, http.StatusUnauthorized)
		if method == http.MethodGet {
			testkit.AssertJSON(t, resp.Body, `{"code":"unauthenticated"}`)
		}
	}
}

// The stream requires a session but doesn't extend it: an open stream
// isn't use of the app (ADR 0065).
func TestStream_DoesNotExtendTheSession(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)
	u := apitest.NewUser(t, srv)

	// Last used two minutes ago, so a route that extends the session would
	// record this use.
	var lastSeenAt time.Time
	if err := db.QueryRowContext(t.Context(), `
		UPDATE sessions
		SET last_seen_at = last_seen_at - interval '2 minutes', created_at = created_at - interval '2 minutes'
		WHERE user_id = $1
		RETURNING last_seen_at`, u.ID,
	).Scan(&lastSeenAt); err != nil {
		t.Fatal(err)
	}

	open(t, srv, u).Close()

	var got time.Time
	if err := db.QueryRowContext(t.Context(),
		`SELECT last_seen_at FROM sessions WHERE user_id = $1`, u.ID,
	).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if !got.Equal(lastSeenAt) {
		t.Errorf("last_seen_at: got %v, want it unchanged at %v", got, lastSeenAt)
	}
}
