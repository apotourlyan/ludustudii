//go:build unit

package sessionactive

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

const (
	userID    = "019a0000-0000-7000-8000-000000000001"
	sessionID = "019a0000-0000-7000-8000-000000000002"
)

type storeFunc func(ctx context.Context, p isActiveParams) (bool, error)

func (f storeFunc) IsActive(ctx context.Context, p isActiveParams) (bool, error) {
	return f(ctx, p)
}

// The handler asks the store for the question's session of its user,
// unexpired now, with the asker's context, and answers what the store
// finds.
func TestHandler_Handle(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 17, 9, 30, 0, 0, time.UTC)
	for _, active := range []bool{true, false} {
		var got isActiveParams
		h := &Handler{
			store: storeFunc(func(ctx context.Context, p isActiveParams) (bool, error) {
				if ctx != t.Context() {
					t.Error("store: got another context than the asker's")
				}
				got = p
				return active, nil
			}),
			now: func() time.Time { return now },
		}

		answer, err := h.Handle(t.Context(), contract.IsSessionActive{UserID: userID, SessionID: sessionID})
		if err != nil {
			t.Fatal(err)
		}
		if want := (contract.IsSessionActiveAnswer{IsActive: active}); answer != want {
			t.Errorf("answer: got %+v, want %+v", answer, want)
		}
		if want := (isActiveParams{UserID: userID, ID: sessionID, Now: now}); got != want {
			t.Errorf("store params: got %+v, want %+v", got, want)
		}
	}
}

// A store error is returned as is, for the asker to handle.
func TestHandler_Handle_StoreError(t *testing.T) {
	t.Parallel()
	storeErr := errors.New("connection refused")
	h := NewHandler(storeFunc(func(context.Context, isActiveParams) (bool, error) { return true, storeErr }))

	answer, err := h.Handle(t.Context(), contract.IsSessionActive{UserID: userID, SessionID: sessionID})
	if !errors.Is(err, storeErr) {
		t.Errorf("error: got %v, want %v", err, storeErr)
	}
	if answer.IsActive {
		t.Error("a failed answer said active")
	}
}
