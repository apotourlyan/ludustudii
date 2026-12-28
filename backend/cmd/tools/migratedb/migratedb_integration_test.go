//go:build integration

package main

import (
	"database/sql"
	"net/url"
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/migrations"
	"github.com/pressly/goose/v3"
)

// newEmptyDB returns a database with every migration rolled back, and its
// connection string.
func newEmptyDB(t *testing.T) (*sql.DB, *url.URL) {
	t.Helper()
	db := testkit.NewDB(t)
	if _, err := provider(t, db).DownTo(t.Context(), 0); err != nil {
		t.Fatalf("roll back migrations: %v", err)
	}
	var name string
	if err := db.QueryRowContext(t.Context(), "SELECT current_database()").Scan(&name); err != nil {
		t.Fatalf("select database name: %v", err)
	}
	conn, err := url.Parse(testkit.ConnectionString(t))
	if err != nil {
		t.Fatal("parse DB_TEST_CONNECTION: not a URL")
	}
	conn.Path = "/" + name
	return db, conn
}

func provider(t *testing.T, db *sql.DB) *goose.Provider {
	t.Helper()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	return p
}

func hasPending(t *testing.T, db *sql.DB) bool {
	t.Helper()
	pending, err := provider(t, db).HasPending(t.Context())
	if err != nil {
		t.Fatalf("check pending migrations: %v", err)
	}
	return pending
}

func TestMigrate(t *testing.T) {
	t.Parallel()
	db, conn := newEmptyDB(t)
	if !hasPending(t, db) {
		t.Fatal("no migrations are pending before migrate")
	}
	if err := migrate(conn.String()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if hasPending(t, db) {
		t.Error("migrations are pending after migrate")
	}
}

func TestMigrate_FailedMigration(t *testing.T) {
	t.Parallel()
	db, conn := newEmptyDB(t)
	// The first migration creates this table, so it fails.
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE learning_cards ()"); err != nil {
		t.Fatalf("create table: %v", err)
	}
	err := migrate(conn.String())
	if err == nil {
		t.Fatal("expected error, got none")
	}
	if want := "apply migrations"; !strings.Contains(err.Error(), want) {
		t.Errorf("error: got %q, want it to contain %q", err, want)
	}
}

func TestMigrate_WrongPassword(t *testing.T) {
	t.Parallel()
	_, conn := newEmptyDB(t)
	conn.User = url.UserPassword(conn.User.Username(), "hunter12")
	err := migrate(conn.String())
	if err == nil {
		t.Fatal("expected error, got none")
	}
	msg := err.Error()
	if want := "SQLSTATE 28P01"; !strings.Contains(msg, want) {
		t.Errorf("error: got %q, want it to contain %q", msg, want)
	}
	if strings.Contains(msg, "hunter12") {
		t.Errorf("error %q quotes the password", msg)
	}
}
