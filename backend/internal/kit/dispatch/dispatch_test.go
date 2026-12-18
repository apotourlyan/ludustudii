//go:build unit

package dispatch

import (
	"bytes"
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// logBuffer is a log of JSON records that is safe for concurrent use.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// records returns every record logged so far, decoded.
func (b *logBuffer) records(t *testing.T) []map[string]any {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []map[string]any
	for line := range strings.Lines(b.buf.String()) {
		var r map[string]any
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		out = append(out, r)
	}
	return out
}

// newDispatcher returns a dispatcher logging JSON to the returned buffer.
func newDispatcher() (*Dispatcher, *logBuffer) {
	logs := &logBuffer{}
	return New(slog.New(slog.NewJSONHandler(logs, nil))), logs
}

// assertPanics fails the test unless f panics with want.
func assertPanics(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		t.Helper()
		if got := recover(); got != want {
			t.Errorf("panic: got %v, want %q", got, want)
		}
	}()
	f()
}

type ctxKey struct{}

// A service is named by the last element of its type's package path,
// through pointers.
func TestServiceName(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		v    any
		want string
	}{
		{&http.Server{}, "http"},
		{http.Server{}, "http"},
		{publishes{}, "dispatch"},
		{struct{}{}, "struct {}"},
	} {
		if got := serviceName(tt.v); got != tt.want {
			t.Errorf("%T: got %q, want %q", tt.v, got, tt.want)
		}
	}
}

// An event prints as its key, and a question as its key and its answer's
// type.
func TestString(t *testing.T) {
	t.Parallel()
	if got, want := EventOf[created]().String(), "test.created"; got != want {
		t.Errorf("event: got %q, want %q", got, want)
	}
	if got, want := QuestionOf[find, findAnswer]().String(), "test.find, answered with dispatch.findAnswer"; got != want {
		t.Errorf("question: got %q, want %q", got, want)
	}
}
