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

// Options configures the connection pool opened by Connect. The pool fields
// are passed to the matching *sql.DB setters.
//
// StatementTimeout bounds how long the server runs each statement, its lock
// waits included, on every connection of the pool: a statement that runs
// longer fails with SQLSTATE 57014 (query_canceled) and frees its
// connection. It is sent at connection start as PostgreSQL's
// statement_timeout, in whole milliseconds, and overrides one in
// ConnectionString. Zero sends none, leaving the connection string's or the
// server's setting.
type Options struct {
	ConnectionString string
	MaxOpenConns     int
	MaxIdleConns     int
	ConnMaxLifetime  time.Duration
	ConnMaxIdleTime  time.Duration
	StatementTimeout time.Duration
}

// Connect opens a pgx-backed *sql.DB for opts.ConnectionString, configures
// its pool and pings the database, giving up after 5 seconds. It fails
// without connecting when opts.StatementTimeout is negative or between zero
// and a millisecond. If the ping fails, the DB is closed. Otherwise the
// caller must close the returned DB.
func Connect(opts Options) (*sql.DB, error) {
	if opts.StatementTimeout < 0 ||
		(opts.StatementTimeout > 0 && opts.StatementTimeout < time.Millisecond) {
		return nil, fmt.Errorf("validate statement timeout: must be 0 or at least 1ms, got %v",
			opts.StatementTimeout)
	}
	config, err := pgx.ParseConfig(opts.ConnectionString)
	if err != nil {
		return nil, fmt.Errorf("parse connection string: %w", err)
	}
	if opts.StatementTimeout > 0 {
		ms := opts.StatementTimeout.Milliseconds()
		config.RuntimeParams["statement_timeout"] = strconv.FormatInt(ms, 10)
	}

	db := stdlib.OpenDB(*config)
	db.SetMaxOpenConns(opts.MaxOpenConns)
	db.SetMaxIdleConns(opts.MaxIdleConns)
	db.SetConnMaxLifetime(opts.ConnMaxLifetime)
	db.SetConnMaxIdleTime(opts.ConnMaxIdleTime)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("ping database: %w", err), db.Close())
	}

	return db, nil
}
