//go:build unit

package server

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type shutdownFunc func(context.Context) error

func (f shutdownFunc) Shutdown(ctx context.Context) error { return f(ctx) }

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
	err := stopServing(server, serveErr, Options{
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
	err := stopServing(stopped(serveErr, shutdownErr), serveErr, Options{ShutdownTimeout: time.Second})
	if !errors.Is(err, listenErr) || !errors.Is(err, shutdownErr) {
		t.Fatalf("stopServing error: %v, want both %v and %v", err, listenErr, shutdownErr)
	}
}

func TestStopServing_CleanStop(t *testing.T) {
	t.Parallel()
	serveErr := make(chan error, 1)
	err := stopServing(stopped(serveErr, nil), serveErr, Options{ShutdownTimeout: time.Second})
	if err != nil {
		t.Fatalf("stopServing error: %v, want nil", err)
	}
}
