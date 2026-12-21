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
	broker     groupCloser
	endSession func(userID, sessionID string)
}

// NewHandler returns a Handler that closes a replaced session's streams in
// b, whose subscriptions are keyed by user and grouped by session, and ends
// those of a session that ended with endSession, which sends each of them
// session.ended as its last event.
func NewHandler(b groupCloser, endSession func(userID, sessionID string)) *Handler {
	return &Handler{broker: b, endSession: endSession}
}

// Handle ends the streams of e's session, and no other session's: identity
// publishes e for every session it deletes (ADR 0065). A session that ended
// with nothing in its place, by a logout or by the cleanup job, sends
// session.ended as each stream's last event, so its client leaves the
// session rather than reconnect into a 401. A session that a login or a
// registration replaced sends nothing: the client that held it holds the
// new one, with which its EventSource reconnects. A session without streams
// has none to end.
//
// It never fails. It's idempotent: ending or closing a session's streams
// again finds none, since the first time removed them from the broker.
func (h *Handler) Handle(_ context.Context, e contract.SessionDeleted) error {
	if e.Replaced {
		h.broker.CloseGroup(e.UserID, e.SessionID)
		return nil
	}
	h.endSession(e.UserID, e.SessionID)
	return nil
}
