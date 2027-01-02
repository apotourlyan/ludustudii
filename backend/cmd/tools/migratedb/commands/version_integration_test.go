//go:build integration

package commands

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestVersion(t *testing.T) {
	t.Parallel()
	db, conn := newMigratedDB(t)
	sources := newProvider(t, db).ListSources()
	text, err := runOn(t, Version, conn)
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
	text, err := runOn(t, Version, conn)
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
	text, err := runOn(t, Version, conn)
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if want := fmt.Sprintf("database version: %d\n", int64(versionWithoutFile)); text != want {
		t.Errorf("text: got %q, want %q", text, want)
	}
}

// Connecting takes no context, so the cancelled one fails the read after it.
func TestVersion_FailedRead(t *testing.T) {
	t.Parallel()
	_, conn := newMigratedDB(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	text, err := Version(ctx, []string{"-connection", conn.String()})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error: got %v, want context.Canceled", err)
	}
	assertContains(t, "error", err.Error(), "read the database's version")
	if text != "" {
		t.Errorf("text: got %q, want none", text)
	}
}
