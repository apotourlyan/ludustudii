// Package lcards provides the learning cards API. app.Run builds the service
// with New, and routes.go registers its endpoints. Each endpoint lives in its
// own subpackage with a Handler and a Store, which holds the endpoint's SQL;
// the rules the endpoints share are in domain. publishes.go declares the
// events the service publishes, from its contract, through kit/dispatch (ADR
// 0066).
package lcards

import (
	"database/sql"

	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
)

// Service holds the dependencies the learning card endpoints share.
type Service struct {
	db     *sql.DB
	events dispatch.Publisher
}

// New builds the service on db, publishing the changes to a user's cards
// to events. It panics when events is nil: that's a wiring error, not
// configuration.
func New(db *sql.DB, events dispatch.Publisher) *Service {
	if events == nil {
		panic("lcards.New: events is nil")
	}
	return &Service{db: db, events: events}
}
