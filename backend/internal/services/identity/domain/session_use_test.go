//go:build unit

package domain

import (
	"testing"
	"time"
)

// A context carries the use WithSessionUse set, and none without it.
func TestPendingSessionUse(t *testing.T) {
	t.Parallel()

	if u, ok := PendingSessionUse(t.Context()); ok {
		t.Errorf("without a use: got %+v; want none", u)
	}

	at := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	want := SessionUse{ID: "019a0000-0000-7000-8000-000000000002", LastSeenAt: at, ExpiresAt: at.Add(7 * day)}
	if got, ok := PendingSessionUse(WithSessionUse(t.Context(), want)); !ok || got != want {
		t.Errorf("got %+v (%t); want %+v", got, ok, want)
	}
}
