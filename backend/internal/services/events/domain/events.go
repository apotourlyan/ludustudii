package domain

import "time"

// Names of the events the stream carries, each starting with its source
// (ADR 0065).
const (
	CardCreatedEventName = "card.created"
	CardUpdatedEventName = "card.updated"
	CardDeletedEventName = "card.deleted"
	// CardLatestChangeEventName is the event each stream opens with, after
	// its first heartbeat (ADR 0080).
	CardLatestChangeEventName = "card.latest_change"
	// SessionEndedEventName is the last event of a session's streams when
	// the session ended with nothing in its place.
	SessionEndedEventName = "session.ended"
)

// CardCreatedEvent is the data of a card.created event: the created card,
// as GET /api/library/cards/{id} returns it. It matches the spec's
// CardCreatedEvent schema.
type CardCreatedEvent struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	ChangeNumber int64     `json:"change_number"`
}

// CardUpdatedEvent is the data of a card.updated event: the card as the
// update left it, as GET /api/library/cards/{id} returns it. It matches the
// spec's CardUpdatedEvent schema.
type CardUpdatedEvent struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	ChangeNumber int64     `json:"change_number"`
}

// CardDeletedEvent is the data of a card.deleted event: the deleted card's ID
// and the deletion's number (ADR 0080). It matches the spec's CardDeletedEvent
// schema.
type CardDeletedEvent struct {
	ID           string `json:"id"`
	ChangeNumber int64  `json:"change_number"`
}

// CardLatestChangeEvent is the data of a card.latest_change event: the number
// of the latest change to the user's cards, or 0 when there was none (ADR
// 0080). It matches the spec's CardLatestChangeEvent schema.
type CardLatestChangeEvent struct {
	ChangeNumber int64 `json:"change_number"`
}

// SessionEndedEvent is the data of a session.ended event: none, an empty
// object. It matches the spec's SessionEndedEvent schema.
type SessionEndedEvent struct{}
