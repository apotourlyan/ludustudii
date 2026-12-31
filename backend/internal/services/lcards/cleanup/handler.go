// Package cleanup implements removing the cards deleted long ago, which lcards
// runs as the periodic job lcards.remove_deleted_cards (see
// Service.PeriodicJobs).
package cleanup

import (
	"context"
	"time"

	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
)

type store interface {
	RemoveDeleted(ctx context.Context, p removeDeletedParams) error
}

// Handler runs the lcards.remove_deleted_cards job.
type Handler struct {
	store store
	now   func() time.Time
}

// NewHandler returns a Handler that removes deleted cards from s, by the
// system clock.
func NewHandler(s store) *Handler {
	return &Handler{store: s, now: time.Now}
}

// Handle removes the cards deleted more than domain.DeletedCardRetention ago,
// at most domain.DeletedCardCleanupBatch of them (ADR 0080). A store error is
// returned as is, for the job runner to report.
//
// It is idempotent (ADR 0051): a card deleted that long ago stays deleted, so
// another run, or two at once, removes only what is still left. Nothing is
// published, since the cards' owners heard of their deletion when it was made.
func (h *Handler) Handle(ctx context.Context) error {
	return h.store.RemoveDeleted(ctx, removeDeletedParams{
		Before: h.now().Add(-domain.DeletedCardRetention),
		Limit:  domain.DeletedCardCleanupBatch,
	})
}
