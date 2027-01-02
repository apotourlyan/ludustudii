//go:build integration

package commands

import (
	"strings"
	"testing"
)

func TestUp(t *testing.T) {
	t.Parallel()
	db, conn := newEmptyDB(t)
	text, err := runOn(t, "up", conn)
	if err != nil {
		t.Fatalf("up: %v", err)
	}
	sources := provider(t, db).ListSources()
	for _, source := range sources {
		assertContains(t, "text", text, source.Path)
	}
	latest := sources[len(sources)-1].Version
	if got := dbVersion(t, db); got != latest {
		t.Errorf("db version: got %d, want %d", got, latest)
	}
}

func TestUp_NothingPending(t *testing.T) {
	t.Parallel()
	_, conn := newMigratedDB(t)
	text, err := runOn(t, "up", conn)
	if err != nil {
		t.Fatalf("up: %v", err)
	}
	if want := "no migrations to apply\n"; text != want {
		t.Errorf("text: got %q, want %q", text, want)
	}
}

func TestUp_FailedMigration(t *testing.T) {
	t.Parallel()
	db, conn := newEmptyDB(t)
	// The second migration creates this table, so it fails.
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE users ()"); err != nil {
		t.Fatalf("create table: %v", err)
	}
	text, err := runOn(t, "up", conn)
	if err == nil {
		t.Fatal("expected error, got none")
	}
	assertContains(t, "error", err.Error(), "apply migrations")
	sources := provider(t, db).ListSources()
	assertContains(t, "text", text, sources[0].Path)
	if strings.Contains(text, sources[1].Path) {
		t.Errorf("text %q names the migration that failed", text)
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
		text, err := runOn(t, "up", conn)
		if err != nil {
			t.Fatalf("up: %v", err)
		}
		assertContains(t, "text", text, "no migrations to apply")
	})

	t.Run("older ones pending", func(t *testing.T) {
		t.Parallel()
		db, conn := newEmptyDB(t)
		addMigrationWithoutFile(t, db)
		text, err := runOn(t, "up", conn)
		if err == nil {
			t.Fatal("expected error, got none")
		}
		assertContains(t, "error", err.Error(), "missing (out-of-order)")
		if text != "" {
			t.Errorf("text: got %q, want none", text)
		}
	})
}
