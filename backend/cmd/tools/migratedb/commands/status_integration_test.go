//go:build integration

package commands

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestStatus(t *testing.T) {
	t.Parallel()
	db, conn := newMigratedDB(t)
	if _, err := newProvider(t, db).Down(t.Context()); err != nil {
		t.Fatalf("roll back the latest migration: %v", err)
	}
	text, err := runOn(t, Status, conn)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	// The first line is the header; each migration has one after it, in order.
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")[1:]
	sources := newProvider(t, db).ListSources()
	if len(lines) != len(sources) {
		t.Fatalf("text: got %d migrations, want %d:\n%s", len(lines), len(sources), text)
	}
	for i, source := range sources {
		assertContains(t, "line", lines[i], source.Path)
		pending := strings.HasPrefix(lines[i], "pending ")
		if want := i == len(sources)-1; pending != want {
			t.Errorf("line %q: got pending %t, want %t", lines[i], pending, want)
		}
	}
}

// Connecting takes no context, so the cancelled one fails the read after it.
func TestStatus_FailedRead(t *testing.T) {
	t.Parallel()
	_, conn := newMigratedDB(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	text, err := Status(ctx, []string{"-connection", conn.String()})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error: got %v, want context.Canceled", err)
	}
	assertContains(t, "error", err.Error(), "read the migrations' status")
	if text != "" {
		t.Errorf("text: got %q, want none", text)
	}
}
