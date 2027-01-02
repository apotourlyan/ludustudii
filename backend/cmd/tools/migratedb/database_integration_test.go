//go:build integration

package main

import (
	"bytes"
	"database/sql"
	"net/url"
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/migrations"
	"github.com/pressly/goose/v3"
)

// newMigratedDB returns a database with every migration applied, and its
// connection string.
func newMigratedDB(t *testing.T) (*sql.DB, *url.URL) {
	t.Helper()
	db := testkit.NewDB(t)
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

// newEmptyDB is newMigratedDB with every migration rolled back.
func newEmptyDB(t *testing.T) (*sql.DB, *url.URL) {
	t.Helper()
	db, conn := newMigratedDB(t)
	if _, err := provider(t, db).DownTo(t.Context(), 0); err != nil {
		t.Fatalf("roll back migrations: %v", err)
	}
	return db, conn
}

func provider(t *testing.T, db *sql.DB) *goose.Provider {
	t.Helper()
	p, err := migrations.NewProvider(db)
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	return p
}

// dbVersion returns the version of db's latest migration.
func dbVersion(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	version, err := provider(t, db).GetDBVersion(t.Context())
	if err != nil {
		t.Fatalf("get db version: %v", err)
	}
	return version
}

// versionWithoutFile is the version of a migration no file has, later than
// those of all the files.
const versionWithoutFile = 99990101000000

// addMigrationWithoutFile records versionWithoutFile in db as applied, as a
// database has it when its migration's file was deleted or combined with
// another.
func addMigrationWithoutFile(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(),
		"INSERT INTO goose_db_version (version_id, is_applied) VALUES ($1, true)", int64(versionWithoutFile),
	); err != nil {
		t.Fatalf("insert version: %v", err)
	}
}

// runOn runs the subcommand name on the database conn names, and returns what
// it printed.
func runOn(t *testing.T, name string, conn *url.URL) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(t.Context(), &out, []string{name, conn.String()})
	return out.String(), err
}

func assertContains(t *testing.T, what, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("%s: got %q, want it to contain %q", what, got, want)
	}
}

func TestRun_WrongPassword(t *testing.T) {
	t.Parallel()
	_, conn := newMigratedDB(t)
	conn.User = url.UserPassword(conn.User.Username(), "hunter12")
	for name := range subcommands {
		if name == "create" { // the only one that takes no connection string
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out, err := runOn(t, name, conn)
			if err == nil {
				t.Fatal("expected error, got none")
			}
			msg := err.Error()
			assertContains(t, "error", msg, "SQLSTATE 28P01")
			if strings.Contains(msg+out, "hunter12") {
				t.Errorf("error %q or output %q quotes the password", msg, out)
			}
		})
	}
}
