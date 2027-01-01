// Package contract is what lcards offers other services (ADR 0066): the events
// it publishes and the questions it answers, through kit/dispatch. They're
// plain types, which any service may import, and the package imports no
// service, lcards included. Each event and question names itself with
// DispatchKey, a key that never changes once published.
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
	// ChangeNumber is the change's number, one more than the owner's latest
	// before it (ADR 0080).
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
	// ChangeNumber is the change's number, one more than the owner's latest
	// before it (ADR 0080).
	ChangeNumber int64
}

// DispatchKey names it to kit/dispatch.
func (CardUpdated) DispatchKey() string { return "lcards.card_updated" }

// CardDeleted is published once a card is deleted.
type CardDeleted struct {
	ID      string
	OwnerID string
	// ChangeNumber is the deletion's number, one more than the owner's latest
	// change before it (ADR 0080).
	ChangeNumber int64
}

// DispatchKey names it to kit/dispatch.
func (CardDeleted) DispatchKey() string { return "lcards.card_deleted" }

// LatestChange asks for the number of the latest change to the cards of the
// user OwnerID (ADR 0080). Lcards answers it with a LatestChangeAnswer.
type LatestChange struct {
	OwnerID string
}

// DispatchKey names it to kit/dispatch.
func (LatestChange) DispatchKey() string { return "lcards.latest_change" }

// LatestChangeAnswer is lcards' answer to LatestChange.
type LatestChangeAnswer struct {
	// ChangeNumber is the latest change's number, or 0 when there was none.
	// Every change up to it is committed, and any other gets a higher one.
	ChangeNumber int64
}
