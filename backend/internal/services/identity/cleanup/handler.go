// Package cleanup implements deleting expired sessions, which identity runs
// as the periodic job identity.delete_expired_sessions (see
// Service.PeriodicJobs).
package cleanup

import (
	"context"
	"time"
)

type store interface {
	DeleteExpiredSessions(ctx context.Context, now time.Time) error
}

// Handler runs the identity.delete_expired_sessions job.
type Handler struct {
	store store
	now   func() time.Time
}

// NewHandler returns a Handler that deletes expired sessions from s, by the
// system clock.
func NewHandler(s store) *Handler {
	return &Handler{store: s, now: time.Now}
}

// Handle deletes the sessions that expired by now. It is idempotent by
// construction: a session that has expired stays expired, so another run,
// or two at once, deletes only what is still left. A store error is
// returned as is, for the job runner to report.
func (h *Handler) Handle(ctx context.Context) error {
	return h.store.DeleteExpiredSessions(ctx, h.now())
}
