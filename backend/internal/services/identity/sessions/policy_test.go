//go:build unit

package sessions

import (
	"strings"
	"testing"
	"time"
)

const day = 24 * time.Hour

func TestNewPolicy(t *testing.T) {
	t.Parallel()

	p, err := NewPolicy(7*day, 30*day)
	if err != nil {
		t.Fatalf("valid timeouts: %v", err)
	}
	if want := (Policy{IdleTimeout: 7 * day, AbsoluteTimeout: 30 * day}); p != want {
		t.Errorf("policy: got %+v, want %+v", p, want)
	}
}

func TestNewPolicy_Invalid(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name           string
		idle, absolute time.Duration
		want           []string
	}{
		{name: "zero idle", idle: 0, absolute: day, want: []string{"validate idle timeout: must be positive, got 0s"}},
		{name: "negative absolute", idle: day, absolute: -time.Hour, want: []string{"validate absolute timeout: must be positive, got -1h0m0s"}},
		{name: "both", want: []string{"validate idle timeout: ", "validate absolute timeout: "}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, err := NewPolicy(tt.idle, tt.absolute)
			if err == nil {
				t.Fatalf("new policy: got %+v, want an error", p)
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("new policy: got %q, want it to mention %q", err, want)
				}
			}
		})
	}
}

func TestPolicy_ExpiresAt(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	policy := Policy{IdleTimeout: 7 * day, AbsoluteTimeout: 30 * day}
	for _, tt := range []struct {
		name     string
		policy   Policy
		lastSeen time.Duration // after creation
		want     time.Duration // after creation
	}{
		{"new session: the idle timeout", policy, 0, 7 * day},
		{"used after a day: extended", policy, day, 8 * day},
		{"used after 23 days: idle meets the absolute limit", policy, 23 * day, 30 * day},
		{"used after 29 days: the absolute limit", policy, 29 * day, 30 * day},
		{"absolute limit shorter than idle: wins from the start", Policy{IdleTimeout: time.Hour, AbsoluteTimeout: time.Minute}, 0, time.Minute},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.policy.ExpiresAt(created, created.Add(tt.lastSeen))
			if want := created.Add(tt.want); !got.Equal(want) {
				t.Errorf("expires at: got %v, want %v", got, want)
			}
		})
	}
}
