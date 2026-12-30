//go:build integration

package rdb

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/testkit"
)

func connect(t *testing.T, timeout time.Duration) *sql.DB {
	t.Helper()
	db, err := Connect(Config{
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

// connectTimeout is the limit for opening a connection in the tests below.
const connectTimeout = 2 * time.Second

// waitFor waits until ok returns true, and fails the test when it doesn't
// within 5 seconds.
func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("waited 5s for %s", what)
		}
	}
}

// The pool works again once a database that went silent is back (ADR 0077).
// Its only connection is lost to a query that gave up while others waited
// for it, so database/sql opens the next one itself, without a deadline, on
// the silent database. That one is never answered, and without
// ConnectTimeout, it would keep the only place forever.
//
// Two queries wait: the first gets the lost connection, discards it, and
// waits again, behind the second. A query that waits alone would open the
// next connection itself, with its own deadline.
func TestConnect_PoolRecoversAfterSilence(t *testing.T) {
	t.Parallel()
	connection, proxy := testkit.ProxyConnectionString(t)
	db, err := Connect(Config{
		ConnectionString: connection,
		MaxOpenConns:     1,
		MaxIdleConns:     1,
		ConnMaxLifetime:  time.Minute,
		ConnMaxIdleTime:  time.Minute,
		ConnectTimeout:   connectTimeout,
	})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	query := func(ctx context.Context) error {
		var one int
		return db.QueryRowContext(ctx, "SELECT 1").Scan(&one)
	}

	proxy.Silence()
	holding, giveUp := context.WithCancel(t.Context())
	defer giveUp()
	var queries sync.WaitGroup
	queries.Go(func() {
		if err := query(holding); err == nil {
			t.Error("the query on the silent database got an answer")
		}
	})
	waitFor(t, "the query to hold the connection", func() bool { return db.Stats().InUse == 1 })
	waiting, cancel := context.WithTimeout(t.Context(), connectTimeout/4)
	defer cancel()
	for range 2 {
		queries.Go(func() {
			if err := query(waiting); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("a waiting query: got %v, want %v", err, context.DeadlineExceeded)
			}
		})
	}
	waitFor(t, "two queries to wait", func() bool { return db.Stats().WaitCount == 2 })
	giveUp()
	queries.Wait()

	// No query is left, so what holds the place is the connection that
	// database/sql is opening: otherwise this tests nothing.
	if n := db.Stats().InUse; n != 1 {
		t.Fatalf("connections in use after every query gave up: %d, want 1, being opened", n)
	}

	proxy.Restore()
	waitFor(t, "a query to work again", func() bool {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		return query(ctx) == nil
	})
}

// assertConnectGivesUp connects to connection, which leads to databases that
// never answer, and fails the test unless Connect fails after at least
// atLeast and before before.
func assertConnectGivesUp(t *testing.T, connection string, atLeast, before time.Duration) {
	t.Helper()
	start := time.Now()
	db, err := Connect(Config{ConnectionString: connection, ConnectTimeout: connectTimeout})
	elapsed := time.Since(start)
	if err == nil {
		_ = db.Close()
		t.Fatal("connected to a silent database")
	}
	if elapsed < atLeast || elapsed >= before {
		t.Errorf("Connect gave up after %v, want from %v to below %v", elapsed, atLeast, before)
	}
}

// The limit is a total: a connection string with two addresses, neither of
// which answers, gets it once, not once for each.
func TestConnect_ConnectTimeoutIsATotal(t *testing.T) {
	t.Parallel()
	connection, first := testkit.ProxyConnectionString(t)
	other, second := testkit.ProxyConnectionString(t)
	first.Silence()
	second.Silence()
	u, err := url.Parse(connection)
	if err != nil {
		t.Fatal(err)
	}
	v, err := url.Parse(other)
	if err != nil {
		t.Fatal(err)
	}
	u.Host += "," + v.Host

	assertConnectGivesUp(t, u.String(), connectTimeout, 2*connectTimeout)
}

// A connect_timeout in the connection string that is shorter than the limit
// still applies.
func TestConnect_ConnectionStringConnectTimeout(t *testing.T) {
	t.Parallel()
	connection, proxy := testkit.ProxyConnectionString(t)
	proxy.Silence()
	u, err := url.Parse(connection)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("connect_timeout", "1")
	u.RawQuery = q.Encode()

	assertConnectGivesUp(t, u.String(), time.Second, connectTimeout)
}
