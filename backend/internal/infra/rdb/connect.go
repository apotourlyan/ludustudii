// Package rdb connects to the relational (PostgreSQL) database.
package rdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// Config configures the connection pool opened by Connect. The pool fields
// are passed to the matching *sql.DB setters.
//
// StatementTimeout bounds how long the server runs each statement, its lock
// waits included, on every connection of the pool: a statement that runs
// longer fails with SQLSTATE 57014 (query_canceled) and frees its
// connection. It must be 0 or at least 1ms, as env checks when it loads
// DB_STATEMENT_TIMEOUT. It is sent at connection start as PostgreSQL's
// statement_timeout, in whole milliseconds, and overrides one in
// ConnectionString. Zero sends none, leaving the connection string's or the
// server's setting.
//
// ConnectTimeout bounds how long opening a connection takes in total,
// whatever the addresses tried. It must be 0 or more, and zero sets none. A
// connect_timeout in ConnectionString still applies to each attempt, within
// it.
type Config struct {
	ConnectionString string
	MaxOpenConns     int
	MaxIdleConns     int
	ConnMaxLifetime  time.Duration
	ConnMaxIdleTime  time.Duration
	StatementTimeout time.Duration
	ConnectTimeout   time.Duration
}

// errConnectionString is the error of a connection string pgx can't parse.
// It is fixed: it names the connection string, quotes none of it and wraps
// no error of pgx's.
var errConnectionString = errors.New("parse connection string: " +
	"must be a valid PostgreSQL connection string; " +
	"check its port, its parameters, such as sslmode, the files they name, " +
	"and any PG* environment variables")

// CheckConnectionString returns an error if pgx can't parse s, as Connect
// would. pgx also reads the PG* environment variables, for what s leaves
// out, and the files its parameters name, such as sslrootcert. The error is
// fixed: it names the connection string and quotes none of it.
func CheckConnectionString(s string) error {
	_, err := parseConfig(s)
	return err
}

// parseConfig parses s with pgx, returning errConnectionString if it can't.
func parseConfig(s string) (*pgx.ConnConfig, error) {
	config, err := pgx.ParseConfig(s)
	if err != nil {
		return nil, errConnectionString
	}
	return config, nil
}

// Connect opens a pgx-backed *sql.DB for cfg.ConnectionString, configures
// its pool and pings the database, giving up after 5 seconds. If the ping
// fails, the DB is closed. Otherwise the caller must close the returned DB.
// A connection string that doesn't parse gets CheckConnectionString's error.
func Connect(cfg Config) (*sql.DB, error) {
	connConfig, err := parseConfig(cfg.ConnectionString)
	if err != nil {
		return nil, err
	}
	if cfg.StatementTimeout > 0 {
		ms := cfg.StatementTimeout.Milliseconds()
		connConfig.RuntimeParams["statement_timeout"] = strconv.FormatInt(ms, 10)
	}

	connector := withTimeout(stdlib.GetConnector(*connConfig), cfg.ConnectTimeout)
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	db.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("ping database: %w", err), db.Close())
	}

	return db, nil
}
