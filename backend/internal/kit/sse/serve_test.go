//go:build unit

package sse

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// wait bounds every wait for Serve or the client, so a test that would hang
// fails instead.
const wait = 5 * time.Second

var testConfig = Config{Retry: 3 * time.Second, Heartbeat: time.Hour, WriteTimeout: time.Minute}

// stream is a Serve running on a real connection, and its client's reader
// of the response's body.
type stream struct {
	body   *bufio.Reader
	done   <-chan error
	cancel context.CancelFunc
}

// open starts Serve, with cfg, on events, and returns the response once
// the client has its headers, and the stream. The caller closes the
// response's body.
func open(t *testing.T, method string, events <-chan []byte, cfg Config) (*http.Response, *stream) {
	t.Helper()
	done := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		done <- Serve(w, r, nil, events, cfg)
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(t.Context(), wait)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, method, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res, &stream{body: bufio.NewReader(res.Body), done: done, cancel: cancel}
}

// next returns the next message the client reads: lines up to a blank one.
func (s *stream) next(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for {
		line, err := s.body.ReadString('\n')
		if err != nil {
			t.Fatalf("read after %q: %v", b.String(), err)
		}
		b.WriteString(line)
		if line == "\n" {
			return b.String()
		}
	}
}

// heartbeat is the heartbeat of testConfig.
const heartbeat = "event: heartbeat\ndata: {\"interval_ms\":3600000}\n\n"

// started reads what every stream starts with: the retry field, then the
// heartbeat.
func (s *stream) started(t *testing.T) {
	t.Helper()
	for _, want := range []string{"retry: 3000\n\n", heartbeat} {
		if got := s.next(t); got != want {
			t.Fatalf("start: got %q, want %q", got, want)
		}
	}
}

// returned waits for Serve to return, and returns its error.
func (s *stream) returned(t *testing.T) error {
	t.Helper()
	select {
	case err := <-s.done:
		return err
	case <-time.After(wait):
		t.Fatal("Serve didn't return")
		return nil
	}
}

// A stream answers 200 as text/event-stream, unbuffered by proxies, and
// starts with the reconnection delay, then the heartbeat, which carries
// its interval.
func TestServe_Start(t *testing.T) {
	t.Parallel()
	res, s := open(t, http.MethodGet, make(chan []byte), testConfig)
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Errorf("status: got %d, want 200", res.StatusCode)
	}
	for name, want := range map[string]string{"Content-Type": "text/event-stream", "X-Accel-Buffering": "no"} {
		if got := res.Header.Get(name); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	s.started(t)
}

// A HEAD gets the stream's headers, and ends after the retry field, which
// net/http doesn't send for it.
func TestServe_Head(t *testing.T) {
	t.Parallel()
	res, s := open(t, http.MethodHead, make(chan []byte), testConfig)
	defer func() { _ = res.Body.Close() }()
	if err := s.returned(t); err != nil {
		t.Fatal(err)
	}
	if got := res.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type: got %q, want text/event-stream", got)
	}
}

// Each event is written as it arrives, as it is, in order.
func TestServe_Events(t *testing.T) {
	t.Parallel()
	events := make(chan []byte)
	res, s := open(t, http.MethodGet, events, testConfig)
	defer func() { _ = res.Body.Close() }()
	s.started(t)
	for _, event := range []string{"id: 1\nevent: card.created\ndata: {}\n\n", "id: 2\nevent: card.deleted\ndata: {}\n\n"} {
		events <- []byte(event)
		if got := s.next(t); got != event {
			t.Errorf("got %q, want %q", got, event)
		}
	}
}

// What a stream opens with comes after the first heartbeat, and before any
// event, one that's already waiting included.
func TestServe_Opening(t *testing.T) {
	t.Parallel()
	const opening, event = "id: 1\nevent: opening\ndata: {}\n\n", "id: 2\nevent: card.created\ndata: {}\n\n"
	events := make(chan []byte, 1)
	events <- []byte(event)
	close(events)
	done := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		done <- Serve(w, r, []byte(opening), events, testConfig)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), wait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read the body to its end: %v", err)
	}
	if got, want := string(body), "retry: 3000\n\n"+heartbeat+opening+event; got != want {
		t.Errorf("body: got %q, want %q", got, want)
	}
	if err := <-done; err != nil {
		t.Errorf("got %v, want nil", err)
	}
}

// A stream writes the heartbeat once it opens, right after the retry
// field, then again whenever it has been silent for the heartbeat
// interval.
func TestServe_Heartbeat(t *testing.T) {
	t.Parallel()
	cfg := testConfig
	cfg.Heartbeat = 10 * time.Millisecond
	res, s := open(t, http.MethodGet, make(chan []byte), cfg)
	defer func() { _ = res.Body.Close() }()
	const want = "event: heartbeat\ndata: {\"interval_ms\":10}\n\n"
	if got := s.next(t); got != "retry: 3000\n\n" {
		t.Fatalf("got %q, want the retry field", got)
	}
	if got := s.next(t); got != want {
		t.Fatalf("after the retry field: got %q, want %q", got, want)
	}
	for range 2 {
		if got := s.next(t); got != want {
			t.Fatalf("after a silence: got %q, want %q", got, want)
		}
	}
}

// A committed stream returns nil when its client leaves, and when its
// events close, which also ends the response.
func TestServe_Endings(t *testing.T) {
	t.Parallel()

	t.Run("the client left", func(t *testing.T) {
		t.Parallel()
		res, s := open(t, http.MethodGet, make(chan []byte), testConfig)
		defer func() { _ = res.Body.Close() }()
		s.started(t)
		s.cancel()
		if err := s.returned(t); err != nil {
			t.Fatalf("got %v, want nil", err)
		}
	})

	t.Run("the events closed", func(t *testing.T) {
		t.Parallel()
		events := make(chan []byte)
		res, s := open(t, http.MethodGet, events, testConfig)
		defer func() { _ = res.Body.Close() }()
		s.started(t)
		close(events)
		if err := s.returned(t); err != nil {
			t.Fatalf("got %v, want nil", err)
		}
		if rest, err := s.body.ReadString('\n'); rest != "" || err == nil {
			t.Errorf("after the end: got %q, %v; want the body's end", rest, err)
		}
	})
}

// A writer whose deadline can't be cleared can't stream: the error is
// returned, and nothing is written.
func TestServe_ClearFails(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	if err := Serve(rec, r, nil, make(chan []byte), testConfig); !errors.Is(err, http.ErrNotSupported) {
		t.Fatalf("got %v, want ErrNotSupported", err)
	}
	if rec.Flushed || rec.Body.Len() != 0 || len(rec.Header()) != 0 {
		t.Errorf("wrote headers %v and %q", rec.Header(), rec.Body)
	}
}

// A write that can't finish within its timeout ends the stream, with nil:
// the response is committed.
func TestServe_WritePastDeadline(t *testing.T) {
	t.Parallel()
	cfg := testConfig
	cfg.WriteTimeout = -time.Second
	done := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		done <- Serve(w, r, nil, make(chan []byte), cfg)
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The client stays until the test ends, apart, so only the failed write
	// can end the stream. The write never reaches the client, which may get
	// no response.
	left := make(chan struct{})
	go func() {
		defer close(left)
		if res, err := srv.Client().Do(req); err == nil {
			<-ctx.Done()
			_ = res.Body.Close()
		}
	}()
	defer func() { cancel(); <-left }() // Before the server's Close.
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("got %v, want nil", err)
		}
	case <-time.After(wait):
		t.Fatal("the stream outlived its failed write")
	}
}

// Reconnect answers 200 as text/event-stream with the reconnection delay
// and the heartbeat, then ends the body, and returns nil.
func TestReconnect(t *testing.T) {
	t.Parallel()
	done := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		done <- Reconnect(w, r, testConfig)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), wait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Errorf("got %d %s, want 200 text/event-stream", res.StatusCode, res.Header.Get("Content-Type"))
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read the body to its end: %v", err)
	}
	if got, want := string(body), "retry: 3000\n\n"+heartbeat; got != want {
		t.Errorf("body: got %q, want %q", got, want)
	}
	if err := (&stream{done: done}).returned(t); err != nil {
		t.Fatalf("got %v, want nil", err)
	}
}
