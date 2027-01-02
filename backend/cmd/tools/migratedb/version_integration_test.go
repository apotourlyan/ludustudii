//go:build integration

package main

import (
	"fmt"
	"testing"
)

func TestVersion(t *testing.T) {
	t.Parallel()
	db, conn := newMigratedDB(t)
	sources := provider(t, db).ListSources()
	out, err := runOn(t, "version", conn)
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if want := fmt.Sprintf("database version: %d\n", sources[len(sources)-1].Version); out != want {
		t.Errorf("output: got %q, want %q", out, want)
	}
}

func TestVersion_NothingApplied(t *testing.T) {
	t.Parallel()
	_, conn := newEmptyDB(t)
	out, err := runOn(t, "version", conn)
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if want := "database version: 0\n"; out != want {
		t.Errorf("output: got %q, want %q", out, want)
	}
}

// The version is the database's own, whatever files we have.
func TestVersion_MigrationWithoutFile(t *testing.T) {
	t.Parallel()
	db, conn := newMigratedDB(t)
	addMigrationWithoutFile(t, db)
	out, err := runOn(t, "version", conn)
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if want := fmt.Sprintf("database version: %d\n", int64(versionWithoutFile)); out != want {
		t.Errorf("output: got %q, want %q", out, want)
	}
}
