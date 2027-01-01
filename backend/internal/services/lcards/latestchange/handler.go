// Package latestchange answers other services which change to a user's cards
// was the last (ADR 0066), as the event stream asks once it has subscribed, to
// tell its client whether it missed any (ADR 0080).
package latestchange

import (
	"context"

	"github.com/apotourlyan/ludustudii/internal/services/lcards/contract"
)

type store interface {
	LatestChange(ctx context.Context, ownerID string) (int64, error)
}

// Handler answers contract.LatestChange.
type Handler struct {
	store store
}

// NewHandler returns a Handler that finds the numbers in s.
func NewHandler(s store) *Handler {
	return &Handler{store: s}
}

// Handle answers the number of the latest change to q.OwnerID's cards, 0 when
// there was none. A store error is returned, for the asker to handle.
func (h *Handler) Handle(ctx context.Context, q contract.LatestChange) (contract.LatestChangeAnswer, error) {
	number, err := h.store.LatestChange(ctx, q.OwnerID)
	if err != nil {
		return contract.LatestChangeAnswer{}, err
	}
	return contract.LatestChangeAnswer{ChangeNumber: number}, nil
}
