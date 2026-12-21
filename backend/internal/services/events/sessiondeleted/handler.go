// Package sessiondeleted ends the event streams of a session that identity
// deleted.
package sessiondeleted

import (
	"context"
	"fmt"

	"github.com/apotourlyan/ludustudii/internal/kit/sse"
	"github.com/apotourlyan/ludustudii/internal/services/events/domain"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

type groupCloser interface {
	CloseGroup(key, group string)
	EndGroup(key, group string, final []byte)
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
// publishes e for every session it deletes (ADR 0065). A session that ended
// with nothing in its place, by a logout or by the cleanup job, sends
// session.ended as each stream's last event, so its client leaves the
// session rather than reconnect into a 401. A session that a login or a
// registration replaced sends nothing: the client that held it holds the
// new one, with which its EventSource reconnects. A session without streams
// has none to end.
//
// It returns an error only when it can't encode session.ended, having
// closed the streams without it; the dispatcher logs it. It's idempotent:
// closing a session's streams again closes nothing, since the first time
// removed them from the broker.
func (h *Handler) Handle(_ context.Context, e contract.SessionDeleted) error {
	if e.Replaced {
		h.broker.CloseGroup(e.UserID, e.SessionID)
		return nil
	}
	ended, err := sse.EncodeJSON(domain.SessionEndedEventName, domain.SessionEndedEvent{})
	if err != nil {
		h.broker.CloseGroup(e.UserID, e.SessionID)
		return fmt.Errorf("end session's streams: %w", err)
	}
	h.broker.EndGroup(e.UserID, e.SessionID, ended)
	return nil
}
