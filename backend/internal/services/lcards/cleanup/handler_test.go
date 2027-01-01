//go:build unit

package cleanup

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
)

type storeFunc func(ctx context.Context, p removeDeletedParams) error

func (f storeFunc) RemoveDeleted(ctx context.Context, p removeDeletedParams) error { return f(ctx, p) }

// The store removes a batch of the cards deleted more than 30 days ago by the
// handler's clock, once, with the job's context.
func TestHandler_Handle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	var calls []removeDeletedParams
	h := NewHandler(storeFunc(func(gotCtx context.Context, p removeDeletedParams) error {
		if gotCtx != ctx {
			t.Error("RemoveDeleted: got another context than the job's")
		}
		calls = append(calls, p)
		return nil
	}))
	h.now = func() time.Time { return time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC) }

	if err := h.Handle(ctx); err != nil {
		t.Fatalf("handle: %v", err)
	}
	want := removeDeletedParams{
		Before: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
		Limit:  domain.DeletedCardCleanupBatch,
	}
	if len(calls) != 1 || calls[0] != want {
		t.Errorf("RemoveDeleted calls: got %+v, want one with %+v", calls, want)
	}
}

// A store error is returned as is, for the runner to report.
func TestHandler_Handle_StoreError(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("connection refused")
	h := NewHandler(storeFunc(func(context.Context, removeDeletedParams) error { return storeErr }))
	if err := h.Handle(t.Context()); !errors.Is(err, storeErr) {
		t.Errorf("handle: got %v, want %v", err, storeErr)
	}
}

// NewHandler reads the system clock.
func TestNewHandler_SystemClock(t *testing.T) {
	t.Parallel()

	var got time.Time
	h := NewHandler(storeFunc(func(_ context.Context, p removeDeletedParams) error {
		got = p.Before.Add(domain.DeletedCardRetention)
		return nil
	}))
	before := time.Now()
	if err := h.Handle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got.Before(before) || got.After(time.Now()) {
		t.Errorf("now: got %v, want the system clock's", got)
	}
}
