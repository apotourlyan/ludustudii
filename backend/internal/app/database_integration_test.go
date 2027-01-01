//go:build integration

package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/app/api"
	"github.com/apotourlyan/ludustudii/internal/app/pipeline"
	"github.com/apotourlyan/ludustudii/internal/jobs"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	identitycontract "github.com/apotourlyan/ludustudii/internal/services/identity/contract"
	"github.com/apotourlyan/ludustudii/internal/services/lcards"
	lcardscontract "github.com/apotourlyan/ludustudii/internal/services/lcards/contract"
	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/internal/testkit/apitest"
	"github.com/apotourlyan/ludustudii/internal/testkit/identitytest"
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
		onError := pipeline.ErrorHandler(log)
		srv := httptest.NewServer(pipeline.New(log, onError,
			api.New(s.Identity, s.Lcards, s.Telemetry, s.Events, timeout, onError)))
		t.Cleanup(srv.Close)
		return srv
	}
	return serve(apitest.RequestTimeout), serve(testLimit)
}

// assertTimesOut sends u's request to srv, and fails the test unless it gets
// a 500 within testPatience, and not before testLimit.
func assertTimesOut(t *testing.T, srv *httptest.Server, u apitest.User, method, path string) {
	t.Helper()
	start := time.Now()
	resp := testkit.Do(t, srv, testkit.DoOpts{
		Method: method, Path: path, Cookies: []*http.Cookie{u.Cookie},
	})
	elapsed := time.Since(start)
	testkit.AssertStatus(t, resp, http.StatusInternalServerError)
	testkit.AssertJSON(t, resp.Body, `{"code":"unexpected_error"}`)
	if elapsed < testLimit || elapsed > testPatience {
		t.Errorf("%s %s took %v, want about %v", method, path, elapsed, testLimit)
	}
}

// A request to a database that never answers gets a 500 once it runs out of
// time, and leaves no connection in use (ADR 0077): on a route that requires
// a session, and on a public one, such as logout.
func TestDatabaseSilent_Request(t *testing.T) {
	t.Parallel()
	db, proxy := testkit.NewProxiedDB(t)
	working, limited := newLimitedServers(t, apitest.Build(t, db, apitest.Services{}))
	u := apitest.NewUser(t, working)

	proxy.Silence()
	assertTimesOut(t, limited, u, http.MethodGet, "/api/library/cards")
	assertTimesOut(t, limited, u, http.MethodDelete, "/api/sessions/current")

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
	assertTimesOut(t, limited, u, http.MethodGet, "/api/library/cards")
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}

	resp := testkit.Do(t, working, testkit.DoOpts{
		Method: http.MethodGet, Path: "/api/library/cards", Cookies: []*http.Cookie{u.Cookie},
	})
	testkit.AssertStatus(t, resp, http.StatusOK)
}

// errorRecorder is a slog.Handler that sends the error of each record at
// ERROR.
type errorRecorder chan error

func (errorRecorder) Enabled(context.Context, slog.Level) bool { return true }
func (h errorRecorder) WithAttrs([]slog.Attr) slog.Handler     { return h }
func (h errorRecorder) WithGroup(string) slog.Handler          { return h }

func (h errorRecorder) Handle(_ context.Context, r slog.Record) error {
	if r.Level != slog.LevelError {
		return nil
	}
	r.Attrs(func(a slog.Attr) bool {
		err, ok := a.Value.Any().(error)
		if ok {
			h <- err
		}
		return !ok
	})
	return nil
}

// A run of each service's job, on a database that never answers, fails once
// it runs out of time, and leaves no connection in use (ADR 0077).
func TestDatabaseSilent_JobRun(t *testing.T) {
	t.Parallel()
	db, proxy := testkit.NewProxiedDB(t)
	s := apitest.Build(t, db, apitest.Services{})
	if err := db.PingContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	periodic := slices.Concat(s.Identity.PeriodicJobs(), s.Lcards.PeriodicJobs())
	failures := make(errorRecorder, len(periodic))
	runner, err := jobs.NewRunner(slog.New(failures), periodic, jobs.Config{RunTimeout: testLimit})
	if err != nil {
		t.Fatal(err)
	}

	proxy.Silence()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		runner.Run(ctx)
		close(done)
	}()
	defer func() {
		cancel()
		<-done
	}()

	timeout := time.After(testPatience)
	for range periodic {
		select {
		case err := <-failures:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("run failed with %v, want %v", err, context.DeadlineExceeded)
			}
		case <-timeout:
			t.Fatalf("a run didn't end within %v", testPatience)
		}
	}
	if n := db.Stats().InUse; n != 0 {
		t.Errorf("connections in use: %d, want 0", n)
	}
}

// On a database that never answers, opening the event stream gets a 500 once
// the request runs out of time, as on any other route (ADR 0079), and what it
// asks, identity whether a session is active, which an open stream asks again
// after its request's limit is cleared, and lcards for the latest change,
// fails at a limit of its own (ADR 0077). None leaves a connection in use.
func TestDatabaseSilent_EventStream(t *testing.T) {
	t.Parallel()
	db, proxy := testkit.NewProxiedDB(t)
	dispatcher := dispatch.New(discardLogger())
	cfg := identitytest.Config()
	cfg.OperationTimeout = testLimit
	s := apitest.Build(t, db, apitest.Services{
		Dispatcher: dispatcher, Identity: identitytest.NewWith(t, db, dispatcher, cfg),
		Lcards: apitest.Lcards(t, db, dispatcher, lcards.Config{OperationTimeout: testLimit}),
	})
	working, limited := newLimitedServers(t, s)
	u := apitest.NewUser(t, working)

	proxy.Silence()
	assertTimesOut(t, limited, u, http.MethodGet, "/api/events")
	if n := db.Stats().InUse; n != 0 {
		t.Errorf("connections in use after opening the stream: %d, want 0", n)
	}

	for name, ask := range map[string]func() error{
		"identity's question": func() error {
			_, err := dispatcher.Asker().Ask[identitycontract.IsSessionActive, identitycontract.IsSessionActiveAnswer](
				t.Context(), identitycontract.IsSessionActive{UserID: u.ID, SessionID: u.ID})
			return err
		},
		"lcards' question": func() error {
			_, err := dispatcher.Asker().Ask[lcardscontract.LatestChange, lcardscontract.LatestChangeAnswer](
				t.Context(), lcardscontract.LatestChange{OwnerID: u.ID})
			return err
		},
	} {
		start := time.Now()
		err := ask()
		if elapsed := time.Since(start); elapsed > testPatience {
			t.Errorf("%s took %v, want about %v", name, elapsed, testLimit)
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s: got error %v, want %v", name, err, context.DeadlineExceeded)
		}
		if n := db.Stats().InUse; n != 0 {
			t.Errorf("connections in use after %s: %d, want 0", name, n)
		}
	}
}

// An event stream stays open past the limit of its request: it still
// carries a change made after it.
func TestEventStream_OutlivesRequestLimit(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t)
	working, limited := newLimitedServers(t, apitest.Build(t, db, apitest.Services{}))
	u := apitest.NewUser(t, working)
	stream := testkit.OpenStream(t, limited, testkit.DoOpts{
		Method: http.MethodGet, Path: "/api/events", Cookies: []*http.Cookie{u.Cookie},
	})
	stream.Next(t) // The heartbeat it starts with.
	stream.Next(t) // The latest change's number.

	time.Sleep(2 * testLimit)
	resp := testkit.Do(t, working, testkit.DoOpts{
		Method: http.MethodPost, Path: "/api/library/cards", ContentType: "application/json",
		Body: `{"title":"Title","description":"Description"}`, Cookies: []*http.Cookie{u.Cookie},
	})
	testkit.AssertStatus(t, resp, http.StatusCreated)

	if e := stream.Next(t); e.Name != "card.created" {
		t.Errorf("event: got %s %s, want card.created", e.Name, e.Data)
	}
}
