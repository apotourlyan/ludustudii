package main

import (
	"errors"
	"flag"
	"fmt"

	"github.com/apotourlyan/ludustudii/internal/infra/rdb"
	"github.com/apotourlyan/ludustudii/migrations"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
)

// parseConnectionFlag returns the connection string in args, the arguments of
// the command name, whose only flag is -connection.
func parseConnectionFlag(name string, args []string) (string, error) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	connection := flags.String("connection", "", "the database's connection string")
	if err := parseFlags(flags, args); err != nil {
		return "", err
	}
	return *connection, nil
}

// connect connects to the database connection names, and returns goose's
// provider for it and the embedded migrations. The caller must close it, which
// closes the database.
//
//nolint:contextcheck,nolintlint // rdb.Connect takes no context and gives up after 5 seconds; nolintlint misses that contextcheck reads this.
func connect(connection string) (*goose.Provider, error) {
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
