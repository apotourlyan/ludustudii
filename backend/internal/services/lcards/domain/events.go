package domain

import (
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/sse"
)

// Names of the events the learning card endpoints publish to their owner's
// event streams (ADR 0065).
const (
	EventCardCreated = "card.created"
	EventCardUpdated = "card.updated"
	EventCardDeleted = "card.deleted"
)

// Event is the data of an event a learning card endpoint publishes,
// which EncodeEvent encodes under its name. Only this package's event data
// types implement it.
type Event interface {
	// name returns the event's name, one of the Event constants.
	name() string
	// data returns the value to encode as the event's data.
	data() any
}

// CardCreatedEventData is the data of a card.created event: the created
// card, as GET /api/library/cards/{id} returns it. It matches the spec's
// CardCreatedEvent schema.
type CardCreatedEventData struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (CardCreatedEventData) name() string { return EventCardCreated }

// data returns d with its timestamps in UTC, as the GET returns them.
func (d CardCreatedEventData) data() any {
	d.CreatedAt = d.CreatedAt.UTC()
	d.UpdatedAt = d.UpdatedAt.UTC()
	return d
}

// CardUpdatedEventData is the data of a card.updated event: the card as the
// update left it, as GET /api/library/cards/{id} returns it. It matches the
// spec's CardUpdatedEvent schema.
type CardUpdatedEventData struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (CardUpdatedEventData) name() string { return EventCardUpdated }

// data returns d with its timestamps in UTC, as the GET returns them.
func (d CardUpdatedEventData) data() any {
	d.CreatedAt = d.CreatedAt.UTC()
	d.UpdatedAt = d.UpdatedAt.UTC()
	return d
}

// CardDeletedEventData is the data of a card.deleted event: the deleted
// card's ID. It matches the spec's CardDeletedEvent schema.
type CardDeletedEventData struct {
	ID string `json:"id"`
}

func (CardDeletedEventData) name() string { return EventCardDeleted }

func (d CardDeletedEventData) data() any { return d }

// EncodeEvent returns e's data as JSON under e's name, encoded for an
// event stream by sse.EncodeJSON. It's here rather than in kit/sse because
// only this package's types are card events: Event can't be implemented
// elsewhere, so a handler can't publish anything but one of them.
func EncodeEvent(e Event) ([]byte, error) {
	return sse.EncodeJSON(e.name(), e.data())
}
