//go:build unit

package latestchange

import (
	"context"
	"errors"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/services/lcards/contract"
)

const ownerID = "019a0000-0000-7000-8000-000000000001"

type storeFunc func(ctx context.Context, ownerID string) (int64, error)

func (f storeFunc) LatestChange(ctx context.Context, ownerID string) (int64, error) {
	return f(ctx, ownerID)
}

// The handler answers the number the store has for the question's owner,
// asked with Handle's context, so the lookup ends with it.
func TestHandler_Handle(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	h := NewHandler(storeFunc(func(gotCtx context.Context, gotOwner string) (int64, error) {
		if gotCtx != ctx {
			t.Error("the lookup got another context than Handle's")
		}
		if gotOwner != ownerID {
			t.Errorf("owner: got %q, want %q", gotOwner, ownerID)
		}
		return 7, nil
	}))

	answer, err := h.Handle(ctx, contract.LatestChange{OwnerID: ownerID})
	if err != nil {
		t.Fatal(err)
	}
	if want := (contract.LatestChangeAnswer{ChangeNumber: 7}); answer != want {
		t.Errorf("answer: got %+v, want %+v", answer, want)
	}
}

// A store error is returned as is, for the asker to handle, without an
// answer.
func TestHandler_Handle_StoreError(t *testing.T) {
	t.Parallel()
	storeErr := errors.New("connection refused")
	h := NewHandler(storeFunc(func(context.Context, string) (int64, error) { return 7, storeErr }))

	answer, err := h.Handle(t.Context(), contract.LatestChange{OwnerID: ownerID})
	if !errors.Is(err, storeErr) {
		t.Errorf("error: got %v, want %v", err, storeErr)
	}
	if answer != (contract.LatestChangeAnswer{}) {
		t.Errorf("a failed answer: got %+v, want none", answer)
	}
}
