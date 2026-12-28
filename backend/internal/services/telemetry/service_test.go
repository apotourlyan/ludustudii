//go:build unit

package telemetry_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry"
)

func validConfig() telemetry.Config {
	return telemetry.Config{
		ClientErrorsUserLimit:   ratelimit.Limit{Count: 10, Per: time.Minute},
		ClientErrorsIPLimit:     ratelimit.Limit{Count: 10, Per: time.Minute},
		ClientErrorsServerLimit: ratelimit.Limit{Count: 300, Per: time.Minute},
	}
}

// discard is a logger that drops what it's given.
func discard() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func TestNew(t *testing.T) {
	t.Parallel()
	if _, err := telemetry.New(discard(), validConfig()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// A nil logger is a wiring error, so New panics rather than report it.
func TestNew_NilLogger(t *testing.T) {
	t.Parallel()
	defer func() {
		if got, want := recover(), "telemetry.New: log is nil"; got != want {
			t.Errorf("panic: got %v, want %q", got, want)
		}
	}()
	_, _ = telemetry.New(nil, validConfig())
	t.Error("New returned with a nil logger")
}

func TestNew_Errors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		modify func(*telemetry.Config)
		want   []string
		absent []string
	}{
		{
			name:   "invalid user limit",
			modify: func(c *telemetry.Config) { c.ClientErrorsUserLimit.Count = 0 },
			want:   []string{"create client errors user limiter: validate limit: count: must be at least 1, got 0"},
			absent: []string{"IP limiter", "server limiter"},
		},
		{
			name:   "invalid IP limit",
			modify: func(c *telemetry.Config) { c.ClientErrorsIPLimit.Per = -time.Minute },
			want:   []string{"create client errors IP limiter: validate limit: period: must be positive, got -1m0s"},
			absent: []string{"user limiter", "server limiter"},
		},
		{
			name:   "every limit invalid",
			modify: func(c *telemetry.Config) { *c = telemetry.Config{} },
			want: []string{
				"create client errors user limiter",
				"create client errors IP limiter",
				"create client errors server limiter",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := validConfig()
			tc.modify(&cfg)
			s, err := telemetry.New(discard(), cfg)
			if err == nil {
				t.Fatalf("expected error, got service %v", s)
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err, w)
				}
			}
			for _, a := range tc.absent {
				if strings.Contains(err.Error(), a) {
					t.Errorf("error %q contains %q", err, a)
				}
			}
		})
	}
}
