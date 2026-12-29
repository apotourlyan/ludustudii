//go:build integration

package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/app/api"
	"github.com/apotourlyan/ludustudii/internal/app/router"
	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/internal/testkit/apitest"
)

const (
	// testLimit is the limit on work that uses the database in the tests
	// below.
	testLimit = 200 * time.Millisecond
	// testPatience is how long the tests allow work with testLimit to take,
	// with slack for a slow run.
	testPatience = 5 * time.Second
)

// newLimitedServers serves the API of s twice: working gives a request no
// limit a test reaches, for what a test sets up, and limited gives it
// testLimit.
func newLimitedServers(t *testing.T, s apitest.Services) (working, limited *httptest.Server) {
	t.Helper()
	serve := func(timeout time.Duration) *httptest.Server {
		log := discardLogger()
		onError := router.ErrorHandler(log)
		srv := httptest.NewServer(router.New(log, onError,
			api.New(s.Identity, s.Lcards, s.Telemetry, s.Events, timeout, onError)))
		t.Cleanup(srv.Close)
		return srv
	}
	return serve(apitest.RequestTimeout), serve(testLimit)
}

// assertTimesOut sends u's request for path to srv, and fails the test
// unless it gets a 500 within testPatience, and not before testLimit.
func assertTimesOut(t *testing.T, srv *httptest.Server, u apitest.User, path string) {
	t.Helper()
	start := time.Now()
	resp := testkit.Do(t, srv, testkit.DoOpts{
		Method: http.MethodGet, Path: path, Cookies: []*http.Cookie{u.Cookie},
	})
	elapsed := time.Since(start)
	testkit.AssertStatus(t, resp, http.StatusInternalServerError)
	testkit.AssertJSON(t, resp.Body, `{"code":"unexpected_error"}`)
	if elapsed < testLimit || elapsed > testPatience {
		t.Errorf("GET %s took %v, want about %v", path, elapsed, testLimit)
	}
}

// A request to a database that never answers gets a 500 once it runs out of
// time, and leaves no connection in use (ADR 0076).
func TestDatabaseSilent_Request(t *testing.T) {
	t.Parallel()
	db, proxy := testkit.NewProxiedDB(t)
	working, limited := newLimitedServers(t, apitest.Build(t, db, apitest.Services{}))
	u := apitest.NewUser(t, working)

	proxy.Silence()
	assertTimesOut(t, limited, u, "/api/library/cards")

	if n := db.Stats().InUse; n != 0 {
		t.Errorf("connections in use: %d, want 0", n)
	}
}

// The wait for a free connection counts too: a request that never gets one
// has a 500 once it runs out of time, though the database answers.
func TestDatabaseBusy_Request(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t)
	working, limited := newLimitedServers(t, apitest.Build(t, db, apitest.Services{}))
	u := apitest.NewUser(t, working)

	db.SetMaxOpenConns(1)
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	assertTimesOut(t, limited, u, "/api/library/cards")
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}

	resp := testkit.Do(t, working, testkit.DoOpts{
		Method: http.MethodGet, Path: "/api/library/cards", Cookies: []*http.Cookie{u.Cookie},
	})
	testkit.AssertStatus(t, resp, http.StatusOK)
}
