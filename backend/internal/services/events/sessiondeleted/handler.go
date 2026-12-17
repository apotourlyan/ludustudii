// Package sessiondeleted ends the event streams of a session that identity
// deleted.
package sessiondeleted

import (
	"context"

	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

type groupCloser interface {
	CloseGroup(key, group string)
}

// Handler handles identity's contract.SessionDeleted.
type Handler struct {
	broker groupCloser
}

// NewHandler returns a Handler that closes the streams of b, whose
// subscriptions are keyed by user and grouped by session.
func NewHandler(b groupCloser) *Handler {
	return &Handler{broker: b}
}

// Handle ends the streams of e's session, and no other session's: identity
// publishes e once it has deleted the session, for a logout or a login or
// registration that replaced it (ADR 0065). A session without streams has
// none to end. It never fails. It's idempotent: closing a session's
// streams again closes nothing, since the first time removed them from the
// broker.
func (h *Handler) Handle(_ context.Context, e contract.SessionDeleted) error {
	h.broker.CloseGroup(e.UserID, e.SessionID)
	return nil
}
