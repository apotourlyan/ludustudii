//go:build unit

package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type shutdownFunc func(context.Context) error

func (f shutdownFunc) Shutdown(ctx context.Context) error { return f(ctx) }

func TestNewHTTPServer_Settings(t *testing.T) {
	t.Parallel()
	srv := newHTTPServer(http.NotFoundHandler(), Config{
		Address:      "127.0.0.1:8080",
		ReadTimeout:  time.Second,
		WriteTimeout: 2 * time.Second,
		IdleTimeout:  3 * time.Second,
	})
	if want := "127.0.0.1:8080"; srv.Addr != want {
		t.Errorf("address: %q, want %q", srv.Addr, want)
	}
	if want := time.Second; srv.ReadTimeout != want {
		t.Errorf("read timeout: %v, want %v", srv.ReadTimeout, want)
	}
	if want := 2 * time.Second; srv.WriteTimeout != want {
		t.Errorf("write timeout: %v, want %v", srv.WriteTimeout, want)
	}
	if want := 3 * time.Second; srv.IdleTimeout != want {
		t.Errorf("idle timeout: %v, want %v", srv.IdleTimeout, want)
	}
}

// A request that ends only once every OnShutdown function has run doesn't
// hold Shutdown up.
func TestNewHTTPServer_ShutdownCallsOnShutdown(t *testing.T) {
	t.Parallel()
	const timeout = 10 * time.Second
	first, second := make(chan struct{}), make(chan struct{})
	serving := make(chan struct{})
	handler := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(serving)
		for _, called := range []chan struct{}{first, second} {
			select {
			case <-called:
			case <-r.Context().Done():
				return
			}
		}
	})
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = newHTTPServer(handler, Config{
		OnShutdown: []func(){func() { close(first) }, func() { close(second) }},
	})
	srv.Start()
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	responded := make(chan error, 1)
	go func() {
		resp, err := srv.Client().Do(req)
		if err == nil {
			err = resp.Body.Close()
		}
		responded <- err
	}()
	select {
	case <-serving:
	case err := <-responded:
		t.Fatalf("request ended before shutdown: %v", err)
	}

	start := time.Now()
	if err := srv.Config.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v, after %v", err, time.Since(start))
	}
	if elapsed := time.Since(start); elapsed > timeout/2 {
		t.Errorf("Shutdown took %v, want it prompt", elapsed)
	}
	if err := <-responded; err != nil {
		t.Errorf("request: %v", err)
	}
}

func TestDrain_CallsOnDrainBeforeDelay(t *testing.T) {
	t.Parallel()
	for _, delay := range []time.Duration{0, 40 * time.Millisecond} {
		t.Run(delay.String(), func(t *testing.T) {
			t.Parallel()
			calls := 0
			var calledAt time.Time
			drain(func(context.Context) {
				calls++
				calledAt = time.Now()
			}, delay)
			returnedAt := time.Now()
			if calls != 1 {
				t.Fatalf("OnDrain calls: %d, want 1", calls)
			}
			if waited := returnedAt.Sub(calledAt); waited < delay {
				t.Errorf("drain returned %v after OnDrain, want at least %v", waited, delay)
			}
		})
	}
}

func TestDrain_NilOnDrainWaitsForDelay(t *testing.T) {
	t.Parallel()
	const delay = 40 * time.Millisecond
	start := time.Now()
	drain(nil, delay)
	if elapsed := time.Since(start); elapsed < delay {
		t.Errorf("drain returned after %v, want at least %v", elapsed, delay)
	}
}

func TestShutdown_GracePeriod(t *testing.T) {
	t.Parallel()
	const timeout = time.Second
	err := shutdown(t.Context(), shutdownFunc(func(ctx context.Context) error {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Error("shutdown context has no deadline")
		} else if remaining := time.Until(deadline); remaining < timeout/2 || remaining > timeout {
			t.Errorf("shutdown grace period: %v, want approximately %v", remaining, timeout)
		}
		return nil
	}), timeout)
	if err != nil {
		t.Fatal(err)
	}
}

func TestShutdown_ServerError(t *testing.T) {
	t.Parallel()
	want := errors.New("shutdown failed")
	err := shutdown(t.Context(), shutdownFunc(func(context.Context) error { return want }), time.Second)
	if !errors.Is(err, want) {
		t.Fatalf("shutdown error: %v, want %v", err, want)
	}
}

func TestStartTasks(t *testing.T) {
	t.Parallel()

	started := make(chan struct{}, 2)
	var stopped atomic.Int32
	task := func(ctx context.Context) {
		started <- struct{}{}
		<-ctx.Done()
		time.Sleep(10 * time.Millisecond) // a task finishing its work
		stopped.Add(1)
	}
	stop := startTasks([]func(context.Context){task, task})
	for range 2 {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("task didn't start")
		}
	}
	if n := stopped.Load(); n != 0 {
		t.Fatalf("tasks stopped before stop: %d", n)
	}
	stop()
	if n := stopped.Load(); n != 2 {
		t.Errorf("stop returned with %d of 2 tasks stopped", n)
	}
}

func TestStartTasks_None(t *testing.T) {
	t.Parallel()
	startTasks(nil)()
}

// stopped returns a shutter that closes serveErr, as a server stops serving
// when shut down, then returns err.
func stopped(serveErr chan error, err error) shutter {
	return shutdownFunc(func(context.Context) error {
		close(serveErr)
		return err
	})
}

func TestStopServing_ListenerErrorDuringDrain(t *testing.T) {
	t.Parallel()
	want := errors.New("accept failed")
	serveErr := make(chan error, 1)
	shutdowns := 0
	server := shutdownFunc(func(context.Context) error {
		shutdowns++
		return nil
	})
	err := stopServing(server, serveErr, Config{
		OnDrain: func(context.Context) {
			// The listener fails and the server stops serving.
			serveErr <- want
			close(serveErr)
		},
		DrainDelay:      10 * time.Millisecond,
		ShutdownTimeout: time.Second,
	})
	if !errors.Is(err, want) {
		t.Fatalf("stopServing error: %v, want %v", err, want)
	}
	if shutdowns != 1 {
		t.Errorf("Shutdown calls: %d, want 1", shutdowns)
	}
}

func TestStopServing_JoinsListenerAndShutdownErrors(t *testing.T) {
	t.Parallel()
	listenErr := errors.New("accept failed")
	shutdownErr := errors.New("shutdown failed")
	serveErr := make(chan error, 1)
	serveErr <- listenErr
	err := stopServing(stopped(serveErr, shutdownErr), serveErr, Config{ShutdownTimeout: time.Second})
	if !errors.Is(err, listenErr) || !errors.Is(err, shutdownErr) {
		t.Fatalf("stopServing error: %v, want both %v and %v", err, listenErr, shutdownErr)
	}
}

func TestStopServing_CleanStop(t *testing.T) {
	t.Parallel()
	serveErr := make(chan error, 1)
	err := stopServing(stopped(serveErr, nil), serveErr, Config{ShutdownTimeout: time.Second})
	if err != nil {
		t.Fatalf("stopServing error: %v, want nil", err)
	}
}

// receive returns the next value from ch and whether ch was still open,
// failing the test if neither arrives in time.
func receive(t *testing.T, ch <-chan error) (error, bool) {
	t.Helper()
	select {
	case err, ok := <-ch:
		return err, ok
	case <-time.After(5 * time.Second):
		t.Fatal("serve channel neither sent nor closed")
		return nil, false
	}
}

func TestServe_ClosesAfterShutdown(t *testing.T) {
	t.Parallel()
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	srv := newHTTPServer(http.NotFoundHandler(), Config{Address: addr})
	serveErr := serve(srv)

	// Shut down only once the server is serving.
	for deadline := time.Now().Add(5 * time.Second); ; {
		conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", addr)
		if err == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server didn't start listening: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := srv.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err, ok := receive(t, serveErr); ok {
		t.Fatalf("serve sent %v after Shutdown, want the channel closed", err)
	}
}

func TestServe_ListenError(t *testing.T) {
	t.Parallel()
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	serveErr := serve(newHTTPServer(http.NotFoundHandler(), Config{Address: ln.Addr().String()}))

	if err, ok := receive(t, serveErr); !ok || err == nil {
		t.Fatalf("serve sent %v (open: %v), want the listen error", err, ok)
	}
	if err, ok := receive(t, serveErr); ok {
		t.Fatalf("serve sent %v after its error, want the channel closed", err)
	}
}
