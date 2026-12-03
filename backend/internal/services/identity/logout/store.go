package logout

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
)

//go:embed delete_session.sql
var deleteSessionSQL string

// Store deletes sessions from the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// DeleteSession deletes the session with tokenHash; deleting none isn't an
// error.
func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	if _, err := s.db.ExecContext(ctx, deleteSessionSQL, tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}
