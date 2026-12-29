// Package server runs an HTTP server process: it builds the server, serves
// until the server fails or the process receives SIGINT or SIGTERM, then
// drains and shuts down gracefully. It knows nothing about what the server's
// handler serves.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

// Config configures how Run serves and how it stops.
type Config struct {
	// Address is the TCP address the server listens on, as "host:port". An
	// empty host listens on every interface.
	Address string
	// ReadTimeout is how long reading a whole request may take, its body
	// included.
	ReadTimeout time.Duration
	// WriteTimeout is how long a response may take, from the end of the
	// request's headers to the last write.
	WriteTimeout time.Duration
	// IdleTimeout is how long a kept-alive connection may wait for its next
	// request.
	IdleTimeout time.Duration
	// OnDrain is called when the first SIGINT or SIGTERM arrives, while the
	// server is still serving. Use it to start failing readiness so load
	// balancers stop sending new traffic here before shutdown begins. It runs
	// before the drain delay with a context that is never cancelled, so it
	// must return promptly. It may be nil.
	OnDrain func(context.Context)
	// DrainDelay is how long the server keeps serving after OnDrain, so load
	// balancers can notice the failed readiness and route traffic elsewhere.
	DrainDelay time.Duration
	// OnShutdown functions are called as shutdown begins, after the drain
	// delay. Use them to end what keeps connections open, such as event
	// streams, which shutdown would otherwise wait for until its timeout.
	// Each runs in its own goroutine, which nothing waits for, so each must
	// return promptly. They aren't called when the server fails on its own
	// before a signal.
	OnShutdown []func()
	// ShutdownTimeout is the grace period for in-flight requests after the
	// drain delay.
	ShutdownTimeout time.Duration
	// Tasks run in the background for the server's lifetime, such as
	// periodic jobs, each in its own goroutine. They start before the
	// server listens, and their context is cancelled once the server has
	// shut down or failed; Run returns only after every task has returned.
	Tasks []func(context.Context)
}

// Run serves handler, as cfg configures, until the server fails or the
// process receives SIGINT or SIGTERM. On a signal it calls OnDrain, keeps
// serving for the drain delay, then calls the OnShutdown functions and shuts
// the server down within the shutdown timeout. A second signal during
// draining or shutdown terminates the process immediately. The background
// tasks run until the server has stopped. Run returns the error the server
// failed with, even during draining, joined with any shutdown error.
func Run(handler http.Handler, cfg Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	stopTasks := startTasks(cfg.Tasks)
	defer stopTasks()

	srv := newHTTPServer(handler, cfg)
	serveErr := serve(srv)
	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		// Restore default signal handling, so a second signal terminates.
		stop()
		slog.Info("Shutting down HTTP server...")
	}

	return stopServing(srv, serveErr, cfg)
}

// newHTTPServer returns the HTTP server that serves handler as cfg
// configures, and calls cfg's OnShutdown functions as its Shutdown begins.
func newHTTPServer(handler http.Handler, cfg Config) *http.Server {
	srv := &http.Server{
		Addr:         cfg.Address,
		Handler:      handler,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}
	for _, f := range cfg.OnShutdown {
		srv.RegisterOnShutdown(f)
	}
	return srv
}

// serve starts srv in its own goroutine. The returned channel receives the
// error the server fails with, if any, and closes once the server has
// stopped serving, including after Shutdown.
func serve(srv *http.Server) <-chan error {
	serveErr := make(chan error, 1)
	go func() {
		defer close(serveErr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- fmt.Errorf("http server error: %w", err)
		}
	}()
	return serveErr
}

// stopServing drains and shuts the server down, then waits for serveErr to
// close. Shutdown makes the server stop serving, so the wait ends. It returns
// the server's failure, such as one during the drain delay, joined with the
// shutdown error.
func stopServing(server shutter, serveErr <-chan error, cfg Config) error {
	drain(cfg.OnDrain, cfg.DrainDelay)
	err := shutdown(context.Background(), server, cfg.ShutdownTimeout)
	return errors.Join(<-serveErr, err)
}

// drain lets load balancers move traffic away before shutdown: onDrain makes
// readiness fail, and the server keeps serving for the delay.
func drain(onDrain func(context.Context), delay time.Duration) {
	if onDrain != nil {
		onDrain(context.Background())
	}
	time.Sleep(delay)
}

// startTasks runs each task in its own goroutine and returns a function that
// cancels their context and waits for all of them to return.
func startTasks(tasks []func(context.Context)) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for _, task := range tasks {
		wg.Go(func() { task(ctx) })
	}
	return func() {
		cancel()
		wg.Wait()
	}
}

type shutter interface {
	Shutdown(context.Context) error
}

// shutdown gives in-flight requests their configured grace period.
func shutdown(ctx context.Context, server shutter, timeout time.Duration) error {
	shutdownCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("http server shutdown: %w", err)
	}
	return nil
}
