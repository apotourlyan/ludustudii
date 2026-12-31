//go:build integration

package app

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/app/api"
	"github.com/apotourlyan/ludustudii/internal/app/pipeline"
	"github.com/apotourlyan/ludustudii/internal/app/server"
	"github.com/apotourlyan/ludustudii/internal/infra/env"
	"github.com/apotourlyan/ludustudii/internal/infra/health"
	"github.com/apotourlyan/ludustudii/internal/jobs"
	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/internal/testkit/apitest"
)

// An open event stream never goes idle, so the server ends the streams as
// it shuts down: server.Run returns once they've ended, rather than waiting
// for its shutdown timeout (ADR 0065).
//
// server.Run stops on a signal, so the test sends its own process one. No
// other test in this package may call server.Run: the signal would stop it
// too.
func TestServerConfig_ShutdownEndsEventStreams(t *testing.T) {
	t.Parallel()
	const timeout = 10 * time.Second
	log := discardLogger()
	onError := pipeline.ErrorHandler(log)
	db := testkit.NewDB(t)
	s := apitest.Build(t, db, apitest.Services{})
	surface := api.New(s.Identity, s.Lcards, s.Telemetry, s.Events, env.DefaultAppOperationTimeout, onError)
	runner, err := jobs.NewRunner(log, nil, jobs.Config{RunTimeout: env.DefaultAppOperationTimeout})
	if err != nil {
		t.Fatal(err)
	}
	port := freePort(t)
	cfg := serverConfig(&env.AppVars{
		AppPort:            port,
		AppReadTimeout:     env.DefaultAppReadTimeout,
		AppWriteTimeout:    env.DefaultAppWriteTimeout,
		AppIdleTimeout:     env.DefaultAppIdleTimeout,
		AppShutdownTimeout: timeout,
	}, health.NewState(log, db), s.Events, runner)

	addr := net.JoinHostPort("127.0.0.1", port)
	stop := runServer(t, pipeline.New(log, onError, surface), cfg, addr)

	// The test helpers send requests to an httptest.Server's URL, through its
	// client: this one stands for the server that server.Run built.
	srv := httptest.NewServer(nil)
	t.Cleanup(srv.Close)
	srv.URL = "http://" + addr

	u := apitest.NewUser(t, srv)
	stream := testkit.OpenStream(t, srv, testkit.DoOpts{
		Method: http.MethodGet, Path: "/api/events", Cookies: []*http.Cookie{u.Cookie},
	})
	stream.Next(t) // The heartbeat it starts with.
	stream.Next(t) // The latest change's number.

	start := time.Now()
	if err := stop(); err != nil {
		t.Fatalf("server.Run: %v, after %v", err, time.Since(start))
	}
	if elapsed := time.Since(start); elapsed > timeout/2 {
		t.Errorf("server.Run returned after %v, want it prompt", elapsed)
	}
	stream.AssertEnds(t)
}

// runServer runs handler through server.Run and returns once it accepts
// connections on addr. The returned function stops it with a SIGTERM and
// returns server.Run's error; it also runs when the test ends, and calling
// it again only returns the error.
func runServer(t *testing.T, handler http.Handler, cfg server.Config, addr string) (stop func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- server.Run(handler, cfg) }()

	for deadline := time.Now().Add(5 * time.Second); ; {
		conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", addr)
		if err == nil {
			_ = conn.Close()
			break
		}
		select {
		case err := <-done:
			t.Fatalf("server.Run returned before serving: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatalf("server didn't start listening: %v", err)
		}
	}

	stop = sync.OnceValue(func() error {
		// Once server.Run has returned, nothing catches the signal, and it
		// would end the test process.
		select {
		case err := <-done:
			return err
		default:
		}
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			return err
		}
		return <-done
	})
	t.Cleanup(func() { _ = stop() })
	return stop
}

// freePort returns a local TCP port that nothing listens on.
func freePort(t *testing.T) string {
	t.Helper()
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}
