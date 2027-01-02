//go:build integration

package main

import (
	"bytes"
	"database/sql"
	"fmt"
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

// runOn runs a subcommand on the database conn names, and returns what it
// printed.
func runOn(t *testing.T, subcommand string, conn *url.URL) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(&out, []string{subcommand, conn.String()})
	return out.String(), err
}

func assertContains(t *testing.T, what, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("%s: got %q, want it to contain %q", what, got, want)
	}
}

func TestUp(t *testing.T) {
	t.Parallel()
	db, conn := newEmptyDB(t)
	out, err := runOn(t, "up", conn)
	if err != nil {
		t.Fatalf("up: %v", err)
	}
	sources := provider(t, db).ListSources()
	for _, source := range sources {
		assertContains(t, "output", out, source.Path)
	}
	latest := sources[len(sources)-1].Version
	if got := dbVersion(t, db); got != latest {
		t.Errorf("db version: got %d, want %d", got, latest)
	}
	assertContains(t, "output", out, fmt.Sprintf("database version: %d\n", latest))
}

func TestUp_NothingPending(t *testing.T) {
	t.Parallel()
	db, conn := newMigratedDB(t)
	out, err := runOn(t, "up", conn)
	if err != nil {
		t.Fatalf("up: %v", err)
	}
	if want := fmt.Sprintf("no migrations to apply\ndatabase version: %d\n", dbVersion(t, db)); out != want {
		t.Errorf("output: got %q, want %q", out, want)
	}
}

func TestUp_FailedMigration(t *testing.T) {
	t.Parallel()
	db, conn := newEmptyDB(t)
	// The second migration creates this table, so it fails.
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE users ()"); err != nil {
		t.Fatalf("create table: %v", err)
	}
	out, err := runOn(t, "up", conn)
	if err == nil {
		t.Fatal("expected error, got none")
	}
	assertContains(t, "error", err.Error(), "apply migrations")
	sources := provider(t, db).ListSources()
	assertContains(t, "output", out, sources[0].Path)
	if strings.Contains(out, sources[1].Path) {
		t.Errorf("output %q names the migration that failed", out)
	}
}

// A migration the database has and we don't is ignored, as long as none of
// ours is pending before it.
func TestUp_MigrationWithoutFile(t *testing.T) {
	t.Parallel()

	t.Run("nothing pending", func(t *testing.T) {
		t.Parallel()
		db, conn := newMigratedDB(t)
		addMigrationWithoutFile(t, db)
		out, err := runOn(t, "up", conn)
		if err != nil {
			t.Fatalf("up: %v", err)
		}
		assertContains(t, "output", out, "no migrations to apply")
	})

	t.Run("older ones pending", func(t *testing.T) {
		t.Parallel()
		db, conn := newEmptyDB(t)
		addMigrationWithoutFile(t, db)
		out, err := runOn(t, "up", conn)
		if err == nil {
			t.Fatal("expected error, got none")
		}
		assertContains(t, "error", err.Error(), "missing (out-of-order)")
		if out != "" {
			t.Errorf("output: got %q, want none", out)
		}
	})
}

func TestDown(t *testing.T) {
	t.Parallel()
	db, conn := newMigratedDB(t)
	out, err := runOn(t, "down", conn)
	if err != nil {
		t.Fatalf("down: %v", err)
	}
	sources := provider(t, db).ListSources()
	latest, previous := sources[len(sources)-1], sources[len(sources)-2]
	if got := dbVersion(t, db); got != previous.Version {
		t.Errorf("db version: got %d, want %d", got, previous.Version)
	}
	assertContains(t, "output", out, latest.Path)
	assertContains(t, "output", out, fmt.Sprintf("database version: %d\n", previous.Version))
}

func TestDown_NothingApplied(t *testing.T) {
	t.Parallel()
	_, conn := newEmptyDB(t)
	out, err := runOn(t, "down", conn)
	if err != nil {
		t.Fatalf("down: %v", err)
	}
	if want := "no migrations to roll back\ndatabase version: 0\n"; out != want {
		t.Errorf("output: got %q, want %q", out, want)
	}
}

// The latest migration can't be rolled back without its file, so down fails
// rather than roll back the one before it.
func TestDown_MigrationWithoutFile(t *testing.T) {
	t.Parallel()
	db, conn := newMigratedDB(t)
	addMigrationWithoutFile(t, db)
	_, err := runOn(t, "down", conn)
	if err == nil {
		t.Fatal("expected error, got none")
	}
	assertContains(t, "error", err.Error(), fmt.Sprintf("roll back migration %d: version not found", int64(versionWithoutFile)))
	if got := dbVersion(t, db); got != versionWithoutFile {
		t.Errorf("db version: got %d, want %d", got, int64(versionWithoutFile))
	}
}

func TestStatus(t *testing.T) {
	t.Parallel()
	db, conn := newMigratedDB(t)
	if _, err := provider(t, db).Down(t.Context()); err != nil {
		t.Fatalf("roll back the latest migration: %v", err)
	}
	out, err := runOn(t, "status", conn)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	// The first line is the header; each migration has one after it, in order.
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")[1:]
	sources := provider(t, db).ListSources()
	if len(lines) != len(sources) {
		t.Fatalf("output: got %d migrations, want %d:\n%s", len(lines), len(sources), out)
	}
	for i, source := range sources {
		assertContains(t, "line", lines[i], source.Path)
		pending := strings.HasPrefix(lines[i], "pending ")
		if want := i == len(sources)-1; pending != want {
			t.Errorf("line %q: got pending %t, want %t", lines[i], pending, want)
		}
	}
}

func TestRun_WrongPassword(t *testing.T) {
	t.Parallel()
	_, conn := newMigratedDB(t)
	conn.User = url.UserPassword(conn.User.Username(), "hunter12")
	for subcommand := range databaseSubcommands {
		t.Run(subcommand, func(t *testing.T) {
			t.Parallel()
			out, err := runOn(t, subcommand, conn)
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
