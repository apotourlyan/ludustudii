package domain

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/sse"
	"github.com/google/uuid"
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
	// eventName returns the event's name, one of the Event constants.
	eventName() string
	// eventData returns the value to encode as the event's data.
	eventData() any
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

func (CardCreatedEventData) eventName() string { return EventCardCreated }

// eventData returns d with its timestamps in UTC, as the GET returns them.
func (d CardCreatedEventData) eventData() any {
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

func (CardUpdatedEventData) eventName() string { return EventCardUpdated }

// eventData returns d with its timestamps in UTC, as the GET returns them.
func (d CardUpdatedEventData) eventData() any {
	d.CreatedAt = d.CreatedAt.UTC()
	d.UpdatedAt = d.UpdatedAt.UTC()
	return d
}

// CardDeletedEventData is the data of a card.deleted event: the deleted
// card's ID. It matches the spec's CardDeletedEvent schema.
type CardDeletedEventData struct {
	ID string `json:"id"`
}

func (CardDeletedEventData) eventName() string { return EventCardDeleted }

func (d CardDeletedEventData) eventData() any { return d }

// EncodeEvent returns e's data as JSON under e's name, encoded for an
// event stream, with a new UUIDv7 as its ID. Invalid UTF-8 in a string is
// encoded as U+FFFD, as httpkit.JSON encodes responses.
func EncodeEvent(e Event) ([]byte, error) {
	name := e.eventName()
	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("encode %s: event ID: %w", name, err)
	}
	payload, err := json.Marshal(e.eventData(), jsontext.AllowInvalidUTF8(true))
	if err != nil {
		return nil, fmt.Errorf("encode %s: data: %w", name, err)
	}
	var b bytes.Buffer
	if err := sse.WriteEvent(&b, sse.Event{ID: id.String(), Name: name, Data: payload}); err != nil {
		return nil, fmt.Errorf("encode %s: %w", name, err)
	}
	return b.Bytes(), nil
}
