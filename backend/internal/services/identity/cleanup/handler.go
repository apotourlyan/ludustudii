// Package cleanup implements deleting expired sessions, which identity runs
// as the periodic job identity.delete_expired_sessions (see
// Service.PeriodicJobs).
package cleanup

import (
	"context"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

type store interface {
	DeleteExpiredSessions(ctx context.Context, now time.Time) ([]deleteExpiredSessionsResult, error)
}

type publisher interface {
	Publish(ctx context.Context, event dispatch.Keyed)
}

// Handler runs the identity.delete_expired_sessions job.
type Handler struct {
	store  store
	events publisher
	now    func() time.Time
}

// NewHandler returns a Handler that deletes expired sessions from s, by the
// system clock, and publishes each one it deletes to events.
func NewHandler(s store, events publisher) *Handler {
	return &Handler{store: s, events: events, now: time.Now}
}

// Handle deletes the sessions that expired by now, and then publishes each
// one it deleted as a contract.SessionDeleted, as logout does, which ends
// the session's event streams (ADR 0065); a subscriber can't fail the job
// (ADR 0066). A store error is returned as is, for the job runner to
// report, and publishes nothing.
//
// It is idempotent (ADR 0051): a session that has expired stays expired,
// so another run, or two at once, deletes only what is still left, and the
// store returns only the sessions its own deletion removed, so no session
// is published twice.
func (h *Handler) Handle(ctx context.Context) error {
	deleted, err := h.store.DeleteExpiredSessions(ctx, h.now())
	if err != nil {
		return err
	}
	for _, d := range deleted {
		h.events.Publish(ctx, toEvent(d))
	}
	return nil
}

func toEvent(data deleteExpiredSessionsResult) contract.SessionDeleted {
	return contract.SessionDeleted{UserID: data.UserID, SessionID: data.SessionID}
}
