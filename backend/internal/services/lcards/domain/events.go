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
)

// Card is a card as its events carry it: as GET /api/library/cards/{id}
// returns it.
type Card struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CardCreated returns the card.created event of c, encoded for an event
// stream, with c's timestamps in UTC, as the GET returns them.
func CardCreated(c Card) ([]byte, error) {
	c.CreatedAt = c.CreatedAt.UTC()
	c.UpdatedAt = c.UpdatedAt.UTC()
	return encodeEvent(EventCardCreated, c)
}

// encodeEvent returns the event name with data as JSON, encoded for an
// event stream, with a new UUIDv7 as its ID. Invalid UTF-8 in a string is
// encoded as U+FFFD, as httpkit.JSON encodes responses.
func encodeEvent(name string, data any) ([]byte, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("encode %s: event ID: %w", name, err)
	}
	payload, err := json.Marshal(data, jsontext.AllowInvalidUTF8(true))
	if err != nil {
		return nil, fmt.Errorf("encode %s: data: %w", name, err)
	}
	var b bytes.Buffer
	if err := sse.WriteEvent(&b, sse.Event{ID: id.String(), Name: name, Data: payload}); err != nil {
		return nil, fmt.Errorf("encode %s: %w", name, err)
	}
	return b.Bytes(), nil
}
