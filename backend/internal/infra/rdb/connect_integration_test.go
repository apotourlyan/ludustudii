//go:build integration

package rdb

import (
	"database/sql"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/testkit"
)

func connect(t *testing.T, timeout time.Duration) *sql.DB {
	t.Helper()
	db, err := Connect(Options{
		ConnectionString: testkit.ConnectionString(t),
		MaxOpenConns:     1,
		MaxIdleConns:     1,
		ConnMaxLifetime:  time.Minute,
		ConnMaxIdleTime:  time.Minute,
		StatementTimeout: timeout,
	})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

func TestConnect_StatementTimeout(t *testing.T) {
	t.Parallel()
	db := connect(t, 100*time.Millisecond)

	// The context has no deadline: only the server's timeout ends the sleep.
	start := time.Now()
	_, err := db.ExecContext(t.Context(), "SELECT pg_sleep(5)")
	testkit.AssertPgCode(t, err, testkit.PgCodeQueryCanceled)
	if elapsed := time.Since(start); elapsed >= 5*time.Second {
		t.Errorf("statement ran %s, want it cancelled after 100ms", elapsed)
	}

	// The pool's only connection is free again, with the same timeout.
	var got string
	if err := db.QueryRowContext(t.Context(), "SHOW statement_timeout").Scan(&got); err != nil {
		t.Fatalf("show statement_timeout: %v", err)
	}
	if got != "100ms" {
		t.Errorf("statement_timeout: got %q, want %q", got, "100ms")
	}
}

func TestConnect_StatementTimeoutWholeMilliseconds(t *testing.T) {
	t.Parallel()
	// The fraction is dropped, and the whole seconds leave the SHOW room to
	// run within the timeout it reads.
	db := connect(t, 10*time.Second+500*time.Microsecond)

	var got string
	if err := db.QueryRowContext(t.Context(), "SHOW statement_timeout").Scan(&got); err != nil {
		t.Fatalf("show statement_timeout: %v", err)
	}
	if got != "10s" {
		t.Errorf("statement_timeout: got %q, want %q", got, "10s")
	}
}

func TestConnect_NoStatementTimeout(t *testing.T) {
	t.Parallel()
	db := connect(t, 0)

	// A setting the client sent at connection start has the source "client".
	var source string
	err := db.QueryRowContext(t.Context(),
		"SELECT source FROM pg_settings WHERE name = 'statement_timeout'").Scan(&source)
	if err != nil {
		t.Fatalf("select statement_timeout source: %v", err)
	}
	if source == "client" {
		t.Errorf("statement_timeout source: got %q, want the server's", source)
	}
}
