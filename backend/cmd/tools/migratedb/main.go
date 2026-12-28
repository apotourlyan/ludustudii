// Command migratedb applies all pending migrations to the PostgreSQL database
// its argument, a connection string, names. Its errors never print the
// connection string, which can hold a password.
//
// Usage: go run ./cmd/tools/migratedb <connection string>
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/apotourlyan/ludustudii/internal/infra/rdb"
	"github.com/apotourlyan/ludustudii/migrations"
	"github.com/jackc/pgx/v5/pgconn"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: migratedb <connection string>")
		os.Exit(2)
	}
	if err := migrate(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "migratedb:", err)
		os.Exit(1)
	}
}

// migrate applies all pending migrations to the database connection names.
func migrate(connection string) error {
	if err := rdb.CheckConnectionString(connection); err != nil {
		return err
	}
	db, err := rdb.Connect(rdb.Options{ConnectionString: connection})
	if err != nil {
		return connectError(err)
	}
	if err := migrations.Up(context.Background(), db); err != nil {
		return errors.Join(fmt.Errorf("apply migrations: %w", err), db.Close())
	}
	return db.Close()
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
