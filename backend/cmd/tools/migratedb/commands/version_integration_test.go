//go:build integration

package commands

import (
	"fmt"
	"testing"
)

func TestVersion(t *testing.T) {
	t.Parallel()
	db, conn := newMigratedDB(t)
	sources := provider(t, db).ListSources()
	text, err := runOn(t, "version", conn)
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if want := fmt.Sprintf("database version: %d\n", sources[len(sources)-1].Version); text != want {
		t.Errorf("text: got %q, want %q", text, want)
	}
}

func TestVersion_NothingApplied(t *testing.T) {
	t.Parallel()
	_, conn := newEmptyDB(t)
	text, err := runOn(t, "version", conn)
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if want := "database version: 0\n"; text != want {
		t.Errorf("text: got %q, want %q", text, want)
	}
}

// The version is the database's own, whatever files we have.
func TestVersion_MigrationWithoutFile(t *testing.T) {
	t.Parallel()
	db, conn := newMigratedDB(t)
	addMigrationWithoutFile(t, db)
	text, err := runOn(t, "version", conn)
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if want := fmt.Sprintf("database version: %d\n", int64(versionWithoutFile)); text != want {
		t.Errorf("text: got %q, want %q", text, want)
	}
}
