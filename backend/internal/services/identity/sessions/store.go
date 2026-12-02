package sessions

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"
)

//go:embed create.sql
var createSQL string

// Session is a stored session. Its token isn't part of it: only the token's
// hash is stored.
type Session struct {
	ID         string
	UserID     string
	LastSeenAt time.Time
	ExpiresAt  time.Time
	CreatedAt  time.Time
}

// NewSession is what Create stores.
type NewSession struct {
	UserID     string
	TokenHash  []byte
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// Store keeps sessions, which are found by the hash of their token. Postgres
// is the implementation; another store, such as Redis behind a gateway,
// would implement the same methods.
type Store interface {
	// Create stores a session and returns it as stored, with its ID and
	// creation time.
	Create(ctx context.Context, s NewSession) (Session, error)
}

// Postgres is the Store in the sessions table.
type Postgres struct {
	db *sql.DB
}

var _ Store = (*Postgres)(nil)

// NewPostgres returns a Postgres store that uses db.
func NewPostgres(db *sql.DB) *Postgres {
	return &Postgres{db: db}
}

// Create inserts a session; the database generates its ID and creation time.
// The times it returns are the stored ones, to the microsecond.
func (p *Postgres) Create(ctx context.Context, s NewSession) (Session, error) {
	var out Session
	err := p.db.
		QueryRowContext(ctx, createSQL, s.UserID, s.TokenHash, s.LastSeenAt, s.ExpiresAt).
		Scan(&out.ID, &out.UserID, &out.LastSeenAt, &out.ExpiresAt, &out.CreatedAt)
	if err != nil {
		return Session{}, fmt.Errorf("create session: %w", err)
	}
	return out, nil
}
