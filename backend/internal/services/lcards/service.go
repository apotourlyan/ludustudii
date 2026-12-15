// Package lcards provides the learning cards API. app.Run builds the service
// with New, and routes.go registers its endpoints. Each endpoint lives in its
// own subpackage with a Handler and a Store, which holds the endpoint's SQL;
// the rules the endpoints share, and the events they publish, are in domain.
package lcards

import "database/sql"

// Publisher sends an event, encoded for an event stream, to the streams of
// the user whose ID is userID (ADR 0065). It never blocks and can't fail:
// a stream that misses an event recovers when it reconnects. app.Run passes
// the broker the events service streams from.
type Publisher interface {
	Publish(userID string, event []byte)
}

// Service holds the dependencies the learning card endpoints share.
type Service struct {
	db     *sql.DB
	events Publisher
}

// New builds the service on db, publishing the changes to a user's cards
// to events. It panics when events is nil: that's a wiring error, not
// configuration.
func New(db *sql.DB, events Publisher) *Service {
	if events == nil {
		panic("lcards.New: events is nil")
	}
	return &Service{db: db, events: events}
}
