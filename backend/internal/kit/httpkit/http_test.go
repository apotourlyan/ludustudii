//go:build unit

package httpkit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type controllerWriter struct {
	*httptest.ResponseRecorder
	deadline time.Time
}

func (w *controllerWriter) SetWriteDeadline(deadline time.Time) error {
	w.deadline = deadline
	return nil
}

func TestResponseWriter_ControllerAndCommit(t *testing.T) {
	t.Parallel()
	base := &controllerWriter{ResponseRecorder: httptest.NewRecorder()}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	w := NewResponseWriter(base, r)
	controller := http.NewResponseController(w)
	deadline := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	if err := controller.SetWriteDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	if base.deadline != deadline || w.Unwrap() != base {
		t.Fatal("controller did not unwrap writer")
	}
	if err := controller.Flush(); err != nil {
		t.Fatal(err)
	}
	if !w.Committed || !base.Flushed || w.Status != http.StatusOK {
		t.Fatal("flush did not commit response")
	}
	w.WriteHeader(http.StatusInternalServerError)
	if w.Status != http.StatusOK || base.Code != http.StatusOK {
		t.Fatal("second header changed status")
	}
}

func TestJSON(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		value any
		want  string
	}{
		{"object with a trailing newline", struct {
			Title string `json:"title"`
		}{"Hello"}, "{\"title\":\"Hello\"}\n"},
		{"invalid UTF-8 as replacement character", "a\xffb", "\"a�b\"\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			if err := JSON(rec, http.StatusCreated, tt.value); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusCreated {
				t.Errorf("status: got %d, want %d", rec.Code, http.StatusCreated)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type: got %q, want application/json", got)
			}
			if got := rec.Body.String(); got != tt.want {
				t.Errorf("body: got %q, want %q", got, tt.want)
			}
		})
	}
}
