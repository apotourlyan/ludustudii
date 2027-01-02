package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/apotourlyan/ludustudii/internal/infra/rdb"
	"github.com/apotourlyan/ludustudii/migrations"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
)

// withDatabase makes a subcommand whose argument is a connection string from
// execute, which gets goose's provider for that database and the embedded
// migrations. The database is closed once execute returns.
func withDatabase(execute func(ctx context.Context, out io.Writer, p *goose.Provider) error) subcommand {
	return func(ctx context.Context, out io.Writer, connection string) error {
		if err := rdb.CheckConnectionString(connection); err != nil {
			return err
		}
		db, err := rdb.Connect(rdb.Config{ConnectionString: connection}) //nolint:contextcheck // Connect takes no context; it gives up after 5 seconds.
		if err != nil {
			return connectError(err)
		}
		p, err := migrations.NewProvider(db)
		if err != nil {
			return errors.Join(fmt.Errorf("read migrations: %w", err), db.Close())
		}
		return errors.Join(execute(ctx, out, p), db.Close())
	}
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
