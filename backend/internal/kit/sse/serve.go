package sse

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// Config is how Serve paces a stream.
type Config struct {
	// Retry is the reconnection delay the stream starts with.
	Retry time.Duration
	// Heartbeat is the interval of the stream's heartbeat
	// (WriteHeartbeat): how long it stays silent before it writes one.
	Heartbeat time.Duration
	// WriteTimeout is how long each write may take.
	WriteTimeout time.Duration
}

// Serve streams opening, unless it's empty, and then events to w, each as it
// arrives, all already encoded (as EncodeJSON encodes one), until r's context
// ends (the client left), events closes or a write fails.
//
// It first clears the server's write deadline, which counts from the start of
// the request and would end the stream, and returns the error if it can't,
// having written nothing. It then answers 200 as text/event-stream, with
// X-Accel-Buffering: no so that proxies pass each event on at once, and writes
// the reconnection delay, so the headers go out at once. A HEAD ends there.
// After that, it writes the heartbeat (WriteHeartbeat), carrying
// cfg.Heartbeat, so the client knows the interval from the start, then
// opening, then each event, and the heartbeat again when the stream has been
// silent for cfg.Heartbeat. Every write gets cfg.WriteTimeout from when it
// starts, and is flushed.
//
// Once the response is committed, Serve returns nil however the stream
// ends: there's no response left to change, and a client that leaves isn't
// an error. A write that fails ends the stream, and is logged at debug, with
// the reason.
func Serve(w http.ResponseWriter, r *http.Request, opening []byte, events <-chan []byte, cfg Config) error {
	ctx := r.Context()

	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil {
		return fmt.Errorf("clear write deadline: %w", err)
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	sw := &writer{w: w, rc: rc, timeout: cfg.WriteTimeout}
	err := WriteRetry(sw, cfg.Retry)
	if err == nil && r.Method != http.MethodHead {
		err = WriteHeartbeat(sw, cfg.Heartbeat)
		if err == nil && len(opening) > 0 {
			_, err = sw.Write(opening)
		}
		if err == nil {
			err = relay(ctx, sw, events, cfg.Heartbeat)
		}
	}
	if err != nil {
		slog.DebugContext(ctx, "Event stream write failed", "error", err)
	}
	return nil
}

// ended is the events of a stream that ends at once: closed from the start.
var ended = func() chan []byte {
	c := make(chan []byte)
	close(c)
	return c
}()

// Reconnect answers a stream that ends at once, as Serve writes one whose
// events are already closed: 200, the reconnection delay (cfg.Retry), the
// heartbeat, then the end. EventSource gives up for good on any status but
// 200, while it reconnects after the delay from a stream that ends.
// Reconnect is for a refusal the next attempt won't meet, such as a stream
// opened while the server shuts down. A lasting refusal, such as a limit,
// answers an error status instead, or every refused client would ask again
// after each delay. It returns what Serve returns.
func Reconnect(w http.ResponseWriter, r *http.Request, cfg Config) error {
	return Serve(w, r, nil, ended, cfg)
}

// relay writes each of events to w as it arrives, or the heartbeat when the
// stream has been silent for heartbeat. It returns nil when ctx ends or
// events closes, and a write's error when one fails.
func relay(ctx context.Context, w *writer, events <-chan []byte, heartbeat time.Duration) error {
	idle := time.NewTimer(heartbeat)
	defer idle.Stop()
	for {
		var err error
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-events:
			if !ok {
				return nil
			}
			_, err = w.Write(event)
		case <-idle.C:
			err = WriteHeartbeat(w, heartbeat)
		}
		if err != nil {
			return err
		}
		idle.Reset(heartbeat)
	}
}

// writer gives each Write a deadline of its own, timeout from when it
// starts, and flushes it, so it's meant for one Write per message, as this
// package's functions write them.
type writer struct {
	w       http.ResponseWriter
	rc      *http.ResponseController
	timeout time.Duration
}

// Write sets the write deadline to the timeout from now, writes p and
// flushes it.
func (s *writer) Write(p []byte) (int, error) {
	if err := s.rc.SetWriteDeadline(time.Now().Add(s.timeout)); err != nil {
		return 0, fmt.Errorf("set write deadline: %w", err)
	}
	n, err := s.w.Write(p)
	if err != nil {
		return n, err
	}
	if err := s.rc.Flush(); err != nil {
		return n, fmt.Errorf("flush: %w", err)
	}
	return n, nil
}
