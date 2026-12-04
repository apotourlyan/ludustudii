//go:build unit

package cleanup

import (
	"context"
	"errors"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)

type mockStore struct {
	deleteFn func(ctx context.Context, now time.Time) error
}

func (m *mockStore) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	return m.deleteFn(ctx, now)
}

// testHandler returns a Handler on a fixed clock whose store deletes with
// deleteFn.
func testHandler(deleteFn func(context.Context, time.Time) error) *Handler {
	h := NewHandler(&mockStore{deleteFn: deleteFn})
	h.now = func() time.Time { return now }
	return h
}

// The store deletes the sessions that expired by the handler's clock, with
// the job's context.
func TestHandler_Handle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	calls := 0
	h := testHandler(func(gotCtx context.Context, gotNow time.Time) error {
		calls++
		if gotCtx != ctx {
			t.Error("DeleteExpiredSessions: got another context than the job's")
		}
		if !gotNow.Equal(now) {
			t.Errorf("DeleteExpiredSessions: got now %v, want %v", gotNow, now)
		}
		return nil
	})

	if err := h.Handle(ctx); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if calls != 1 {
		t.Errorf("DeleteExpiredSessions calls: got %d, want 1", calls)
	}
}

// A store error is returned as is.
func TestHandler_Handle_StoreError(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("connection refused")
	h := testHandler(func(context.Context, time.Time) error { return storeErr })

	if err := h.Handle(t.Context()); !errors.Is(err, storeErr) {
		t.Errorf("handle: got %v, want %v", err, storeErr)
	}
}

// NewHandler reads the system clock.
func TestNewHandler_SystemClock(t *testing.T) {
	t.Parallel()

	var got time.Time
	h := NewHandler(&mockStore{deleteFn: func(_ context.Context, now time.Time) error {
		got = now
		return nil
	}})
	before := time.Now()
	if err := h.Handle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got.Before(before) || got.After(time.Now()) {
		t.Errorf("now: got %v, want the system clock's", got)
	}
}
