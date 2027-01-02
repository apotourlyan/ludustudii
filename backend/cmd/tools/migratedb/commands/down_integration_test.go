//go:build integration

package commands

import "testing"

func TestDown(t *testing.T) {
	t.Parallel()
	db, conn := newMigratedDB(t)
	text, err := runOn(t, "down", conn)
	if err != nil {
		t.Fatalf("down: %v", err)
	}
	sources := provider(t, db).ListSources()
	latest, previous := sources[len(sources)-1], sources[len(sources)-2]
	if got := dbVersion(t, db); got != previous.Version {
		t.Errorf("db version: got %d, want %d", got, previous.Version)
	}
	assertContains(t, "text", text, latest.Path)
}

func TestDown_NothingApplied(t *testing.T) {
	t.Parallel()
	_, conn := newEmptyDB(t)
	text, err := runOn(t, "down", conn)
	if err != nil {
		t.Fatalf("down: %v", err)
	}
	if want := "no migrations to roll back\n"; text != want {
		t.Errorf("text: got %q, want %q", text, want)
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
	assertContains(t, "error", err.Error(), "roll back the latest migration: version not found")
	if got := dbVersion(t, db); got != versionWithoutFile {
		t.Errorf("db version: got %d, want %d", got, int64(versionWithoutFile))
	}
}
