// Package sessionactive answers other services whether a user's session is
// active, and when it expires (ADR 0066), as the event stream asks once it
// has subscribed, and again at that expiry (ADR 0065).
package sessionactive

import (
	"context"
	"time"

	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

type store interface {
	ExpiresAt(ctx context.Context, p expiresAtParams) (time.Time, error)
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

// Handle answers when q.UserID's session q.SessionID expires, and whether
// it's active: whether that expiry is after now, as authentication decides
// whether a session has expired. A session the user doesn't have is not
// active, and expires at the zero time. A store error is returned, for the
// asker to handle.
func (h *Handler) Handle(ctx context.Context, q contract.IsSessionActive) (contract.IsSessionActiveAnswer, error) {
	expiresAt, err := h.store.ExpiresAt(ctx, expiresAtParams{UserID: q.UserID, ID: q.SessionID})
	if err != nil {
		return contract.IsSessionActiveAnswer{}, err
	}
	return contract.IsSessionActiveAnswer{IsActive: expiresAt.After(h.now()), ExpiresAt: expiresAt}, nil
}
