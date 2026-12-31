// Package contract is what lcards offers other services (ADR 0066): the
// events it publishes, through kit/dispatch. They're plain types, which any
// service may import, and the package imports no service, lcards included.
// Each event names itself with DispatchKey, a key that never changes once
// published.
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
	// ChangeNumber is the change's number, one more than the owner's last
	// (ADR 0080).
	ChangeNumber int64
}

// DispatchKey names it to kit/dispatch.
func (CardCreated) DispatchKey() string { return "lcards.card_created" }

// CardUpdated is published once a card's update is stored: the card as the
// update left it.
type CardUpdated struct {
	ID          string
	OwnerID     string
	Title       string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// ChangeNumber is the change's number, one more than the owner's last
	// (ADR 0080).
	ChangeNumber int64
}

// DispatchKey names it to kit/dispatch.
func (CardUpdated) DispatchKey() string { return "lcards.card_updated" }

// CardDeleted is published once a card is deleted.
type CardDeleted struct {
	ID      string
	OwnerID string
	// ChangeNumber is the deletion's number, one more than the owner's last
	// change (ADR 0080).
	ChangeNumber int64
}

// DispatchKey names it to kit/dispatch.
func (CardDeleted) DispatchKey() string { return "lcards.card_deleted" }
