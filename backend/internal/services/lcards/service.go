// Package lcards provides the learning cards API. app.Run builds the service
// with New, and routes.go registers its endpoints. Each endpoint lives in its
// own subpackage with a Handler and a Store, which holds the endpoint's SQL;
// the rules the endpoints share are in domain.
package lcards

import "database/sql"

// Service holds the dependencies the learning card endpoints share.
type Service struct {
	db *sql.DB
}

// New builds the service on db.
func New(db *sql.DB) *Service {
	return &Service{db: db}
}
