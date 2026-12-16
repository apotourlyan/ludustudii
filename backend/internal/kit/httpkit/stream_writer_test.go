//go:build unit

package httpkit

import (
	"bufio"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// A write reaches the client at once, while the handler still runs.
func TestStreamWriter_Flushes(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sw, err := NewStreamWriter(w, time.Minute)
		if err != nil {
			t.Error(err)
			return
		}
		if _, err := sw.Write([]byte("first\n")); err != nil {
			t.Error(err)
		}
		<-release
	}))
	defer srv.Close()
	defer close(release) // Before the server's Close, which waits for it.
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	line, err := bufio.NewReader(res.Body).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if line != "first\n" {
		t.Errorf("got %q, want the first write", line)
	}
}

// A write that can't finish within its timeout fails.
func TestStreamWriter_WritePastDeadline(t *testing.T) {
	t.Parallel()
	errs := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sw, err := NewStreamWriter(w, -time.Second)
		if err != nil {
			errs <- err
			return
		}
		_, err = sw.Write([]byte("late\n"))
		errs <- err
	}))
	defer srv.Close()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The write never reaches the client, which may get no response.
	if res, err := srv.Client().Do(req); err == nil {
		_ = res.Body.Close()
	}
	if err := <-errs; !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("got %v, want ErrDeadlineExceeded", err)
	}
}

// deadlineWriter is a ResponseWriter that records the write deadlines set
// on it.
type deadlineWriter struct {
	*httptest.ResponseRecorder
	deadlines []time.Time
}

func (w *deadlineWriter) SetWriteDeadline(t time.Time) error {
	w.deadlines = append(w.deadlines, t)
	return nil
}

// The server's deadline is cleared once, and each write then gets the
// timeout from when it starts.
func TestStreamWriter_DeadlinePerWrite(t *testing.T) {
	t.Parallel()
	const timeout = time.Minute
	w := &deadlineWriter{ResponseRecorder: httptest.NewRecorder()}
	sw, err := NewStreamWriter(w, timeout)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.deadlines) != 1 || !w.deadlines[0].IsZero() {
		t.Fatalf("deadlines: got %v, want a cleared one", w.deadlines)
	}
	for i := range 2 {
		before := time.Now()
		if _, err := sw.Write([]byte("message\n")); err != nil {
			t.Fatal(err)
		}
		after := time.Now()
		got := w.deadlines[len(w.deadlines)-1]
		if len(w.deadlines) != i+2 || got.Before(before.Add(timeout)) || got.After(after.Add(timeout)) {
			t.Errorf("write %d: deadlines %v, want a new one the timeout from %v", i, w.deadlines, before)
		}
	}
	if !w.Flushed || w.Body.String() != "message\nmessage\n" {
		t.Errorf("got %q, flushed %t; want both writes, flushed", w.Body, w.Flushed)
	}
}

// A writer whose deadline can't be cleared can't stream, and isn't made.
func TestNewStreamWriter_DeadlineNotSupported(t *testing.T) {
	t.Parallel()
	if _, err := NewStreamWriter(httptest.NewRecorder(), time.Minute); !errors.Is(err, http.ErrNotSupported) {
		t.Errorf("got %v, want ErrNotSupported", err)
	}
}
