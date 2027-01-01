// Package cardchanges carries the changes lcards publishes to the event
// streams of each card's owner, in the stream's own format (ADR 0065).
package cardchanges

import (
	"context"

	"github.com/apotourlyan/ludustudii/internal/kit/sse"
	"github.com/apotourlyan/ludustudii/internal/services/events/domain"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/contract"
)

type publisher interface {
	Publish(key string, event []byte)
}

// Handler handles lcards' contract.CardCreated, CardUpdated and
// CardDeleted.
type Handler struct {
	broker publisher
}

// NewHandler returns a Handler that publishes to b, whose subscriptions are
// keyed by user.
func NewHandler(b publisher) *Handler {
	return &Handler{broker: b}
}

// HandleCreated publishes e to its owner's streams as a card.created event,
// carrying the card as its GET returns it, its timestamps in UTC. An
// encoding failure is returned, for the dispatcher to log: the streams miss
// the event, and recover when they reconnect.
func (h *Handler) HandleCreated(_ context.Context, e contract.CardCreated) error {
	return sse.PublishJSON(h.broker, e.OwnerID, domain.CardCreatedEventName, domain.CardCreatedEvent{
		ID:           e.ID,
		Title:        e.Title,
		Description:  e.Description,
		CreatedAt:    e.CreatedAt.UTC(),
		UpdatedAt:    e.UpdatedAt.UTC(),
		ChangeNumber: e.ChangeNumber,
	})
}

// HandleUpdated publishes e to its owner's streams as a card.updated event,
// carrying the card as the update left it, as its GET returns it, its
// timestamps in UTC. An encoding failure is returned, as HandleCreated's is.
func (h *Handler) HandleUpdated(_ context.Context, e contract.CardUpdated) error {
	return sse.PublishJSON(h.broker, e.OwnerID, domain.CardUpdatedEventName, domain.CardUpdatedEvent{
		ID:           e.ID,
		Title:        e.Title,
		Description:  e.Description,
		CreatedAt:    e.CreatedAt.UTC(),
		UpdatedAt:    e.UpdatedAt.UTC(),
		ChangeNumber: e.ChangeNumber,
	})
}

// HandleDeleted publishes e to its owner's streams as a card.deleted event,
// carrying the card's ID and the deletion's number. An encoding failure is
// returned, as HandleCreated's is.
func (h *Handler) HandleDeleted(_ context.Context, e contract.CardDeleted) error {
	return sse.PublishJSON(h.broker, e.OwnerID, domain.CardDeletedEventName, domain.CardDeletedEvent{
		ID:           e.ID,
		ChangeNumber: e.ChangeNumber,
	})
}
