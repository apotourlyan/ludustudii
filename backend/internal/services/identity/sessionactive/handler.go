// Package sessionactive answers other services whether a user's session is
// active (ADR 0066), as the event stream asks once it has subscribed (ADR
// 0065).
package sessionactive

import (
	"context"
	"time"

	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

type store interface {
	IsActive(ctx context.Context, p isActiveParams) (bool, error)
}

// Handler answers contract.IsSessionActive.
type Handler struct {
	store store
	now   func() time.Time
}

// NewHandler returns a Handler that finds sessions in s, on the system
// clock.
func NewHandler(s store) *Handler {
	return &Handler{store: s, now: time.Now}
}

// Handle answers whether q.UserID has a session q.SessionID that hasn't
// expired now, as authentication decides whether a session has expired. A
// store error is returned, for the asker to handle.
func (h *Handler) Handle(ctx context.Context, q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
	active, err := h.store.IsActive(ctx, isActiveParams{UserID: q.UserID, ID: q.SessionID, Now: h.now()})
	if err != nil {
		return contract.IsSessionActiveAnswer{}, err
	}
	return contract.IsSessionActiveAnswer{IsActive: active}, nil
}
