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
