// Package contract is what lcards offers other services (ADR 0066): the
// events it publishes, through kit/dispatch. They're plain types, which any
// service may import, and the package imports no service, lcards included.
package contract

import "time"

// CardCreated is published once a card is stored: the card as stored.
type CardCreated struct {
	ID          string
	OwnerID     string
	Title       string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// CardUpdated is published once a card's update is stored: the card as the
// update left it.
type CardUpdated struct {
	ID          string
	OwnerID     string
	Title       string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// CardDeleted is published once a card is deleted.
type CardDeleted struct {
	ID      string
	OwnerID string
}
