// Package db connects migratedb's commands to the database they work on.
package db

import (
	"errors"
	"fmt"

	"github.com/apotourlyan/ludustudii/internal/infra/rdb"
	"github.com/apotourlyan/ludustudii/migrations"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
)

// Connect connects to the database connection names, and returns goose's
// provider for it and the embedded migrations. The caller must close it, which
// closes the database. Its error repeats none of the connection string.
func Connect(connection string) (*goose.Provider, error) {
	if err := rdb.CheckConnectionString(connection); err != nil {
		return nil, err
	}
	db, err := rdb.Connect(rdb.Config{ConnectionString: connection})
	if err != nil {
		return nil, connectError(err)
	}
	p, err := migrations.NewProvider(db)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("read migrations: %w", err), db.Close())
	}
	return p, nil
}

// connectError replaces err, from a connection that failed, with an error
// that quotes none of the connection string. pgx's names the host, the user
// and the database, and a "/" left unescaped in a password makes the rest of
// the password part of the database's name. The server's error code, if it
// answered, says what it refused.
func connectError(err error) error {
	const msg = "connect to the database: check that its server is running " +
		"and that the connection string is right"
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return fmt.Errorf("%s (SQLSTATE %s)", msg, pgErr.Code)
	}
	return errors.New(msg)
}
