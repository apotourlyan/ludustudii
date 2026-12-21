//go:build unit

package cleanup

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

var now = time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)

type mockStore struct {
	deleteFn func(ctx context.Context, now time.Time) ([]deleteExpiredSessionsResult, error)
}

func (m *mockStore) DeleteExpiredSessions(ctx context.Context, now time.Time) ([]deleteExpiredSessionsResult, error) {
	return m.deleteFn(ctx, now)
}

// recordingPublisher records the events published to it, and the contexts
// they were published with.
type recordingPublisher struct {
	events   []dispatch.Keyed
	contexts []context.Context
}

func (p *recordingPublisher) Publish(ctx context.Context, event dispatch.Keyed) {
	p.events = append(p.events, event)
	p.contexts = append(p.contexts, ctx)
}

// testHandler returns a Handler on a fixed clock whose store deletes with
// deleteFn, and the publisher it publishes to.
func testHandler(deleteFn func(context.Context, time.Time) ([]deleteExpiredSessionsResult, error)) (*Handler, *recordingPublisher) {
	p := &recordingPublisher{}
	h := NewHandler(&mockStore{deleteFn: deleteFn}, p)
	h.now = func() time.Time { return now }
	return h, p
}

// The store deletes the sessions that expired by the handler's clock, with
// the job's context, and each session it deleted is published once, as a
// SessionDeleted, with the job's context.
func TestHandler_Handle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	calls := 0
	h, p := testHandler(func(gotCtx context.Context, gotNow time.Time) ([]deleteExpiredSessionsResult, error) {
		calls++
		if gotCtx != ctx {
			t.Error("DeleteExpiredSessions: got another context than the job's")
		}
		if !gotNow.Equal(now) {
			t.Errorf("DeleteExpiredSessions: got now %v, want %v", gotNow, now)
		}
		return []deleteExpiredSessionsResult{{"user", "first"}, {"user", "second"}, {"other", "third"}}, nil
	})

	if err := h.Handle(ctx); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if calls != 1 {
		t.Errorf("DeleteExpiredSessions calls: got %d, want 1", calls)
	}
	want := []dispatch.Keyed{
		contract.SessionDeleted{UserID: "user", SessionID: "first"},
		contract.SessionDeleted{UserID: "user", SessionID: "second"},
		contract.SessionDeleted{UserID: "other", SessionID: "third"},
	}
	if !slices.Equal(p.events, want) {
		t.Errorf("published: got %v, want %v", p.events, want)
	}
	for _, got := range p.contexts {
		if got != ctx {
			t.Error("published with another context than the job's")
		}
	}
}

// A run that deletes nothing publishes nothing.
func TestHandler_Handle_NothingDeleted(t *testing.T) {
	t.Parallel()

	h, p := testHandler(func(context.Context, time.Time) ([]deleteExpiredSessionsResult, error) { return nil, nil })

	if err := h.Handle(t.Context()); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if len(p.events) != 0 {
		t.Errorf("published: got %v, want nothing", p.events)
	}
}

// A store error is returned as is, and publishes nothing.
func TestHandler_Handle_StoreError(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("connection refused")
	h, p := testHandler(func(context.Context, time.Time) ([]deleteExpiredSessionsResult, error) {
		return []deleteExpiredSessionsResult{{"user", "session"}}, storeErr
	})

	if err := h.Handle(t.Context()); !errors.Is(err, storeErr) {
		t.Errorf("handle: got %v, want %v", err, storeErr)
	}
	if len(p.events) != 0 {
		t.Errorf("published: got %v, want nothing", p.events)
	}
}

// NewHandler reads the system clock.
func TestNewHandler_SystemClock(t *testing.T) {
	t.Parallel()

	var got time.Time
	h := NewHandler(&mockStore{deleteFn: func(_ context.Context, now time.Time) ([]deleteExpiredSessionsResult, error) {
		got = now
		return nil, nil
	}}, &recordingPublisher{})
	before := time.Now()
	if err := h.Handle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got.Before(before) || got.After(time.Now()) {
		t.Errorf("now: got %v, want the system clock's", got)
	}
}
