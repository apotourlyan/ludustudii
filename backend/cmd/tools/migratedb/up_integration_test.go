//go:build integration

package main

import (
	"fmt"
	"strings"
	"testing"
)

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
