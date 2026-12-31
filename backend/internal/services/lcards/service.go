// Package lcards provides the learning cards API. app.Run builds the service
// with New from its Config, routes.go registers its endpoints, and jobs.go
// declares its periodic jobs (ADR 0051). Each endpoint lives in its own
// subpackage with a Handler and a Store, which holds the endpoint's SQL; the
// rules the endpoints share are in domain. publishes.go declares the events the
// service publishes, and answers.go the questions it answers, all from its
// contract, through kit/dispatch (ADR 0066).
//
// Every change to a user's cards takes the user's next number, and a deleted
// card stays, marked, until a job removes it, so a client can ask what it
// missed (ADR 0080). A query on cards leaves the deleted ones out, unless it's
// about them.
package lcards

import (
	"database/sql"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/check"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
)

// Config is what the service is configured with.
type Config struct {
	// OperationTimeout is how long answering a question may take (ADR 0077).
	// The service's other work gets its limit from what runs it.
	OperationTimeout time.Duration
}

// Service holds the dependencies the learning card endpoints share.
type Service struct {
	db               *sql.DB
	events           dispatch.Publisher
	operationTimeout time.Duration
}

// New builds the service on db from cfg, publishing the changes to a user's
// cards to events. Answering a question may take cfg.OperationTimeout, and New
// returns an error when it isn't positive. It panics when events is nil: that's
// a wiring error, not configuration.
func New(db *sql.DB, events dispatch.Publisher, cfg Config) (*Service, error) {
	if events == nil {
		panic("lcards.New: events is nil")
	}
	if err := check.Value("operation timeout", cfg.OperationTimeout, check.Positive); err != nil {
		return nil, err
	}
	return &Service{db: db, events: events, operationTimeout: cfg.OperationTimeout}, nil
}
