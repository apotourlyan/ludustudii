//go:build unit

package identity

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/jobs"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/password"
	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

// noEvents is a publisher that drops every event.
type noEvents struct{}

func (noEvents) Publish(context.Context, dispatch.Keyed) {}

func validConfig() Config {
	return Config{
		Argon2:                 password.Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32},
		HashConcurrency:        1,
		SessionIdleTimeout:     time.Hour,
		SessionAbsoluteTimeout: 2 * time.Hour,
		SessionLookupTimeout:   time.Minute,
		LoginIPLimit:           ratelimit.Limit{Count: 10, Per: time.Minute},
		LoginAccountLimit:      ratelimit.Limit{Count: 5, Per: 15 * time.Minute},
		RegisterIPLimit:        ratelimit.Limit{Count: 5, Per: time.Hour},
	}
}

// A nil publisher is a wiring error, so New panics rather than report it.
func TestNew_NilPublisher(t *testing.T) {
	t.Parallel()
	defer func() {
		if got, want := recover(), "identity.New: events is nil"; got != want {
			t.Errorf("panic: got %v, want %q", got, want)
		}
	}()
	_, _ = New(nil, nil, validConfig())
	t.Error("New returned with a nil publisher")
}

func TestNew_Errors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		modify func(*Config)
		want   []string
		absent []string
	}{
		{
			name:   "invalid argon2id params",
			modify: func(cfg *Config) { cfg.Argon2.Iterations = 0 },
			want:   []string{"create password hasher: validate argon2id params:"},
			absent: []string{"create session policy"},
		},
		{
			name:   "invalid concurrency",
			modify: func(cfg *Config) { cfg.HashConcurrency = 0 },
			want:   []string{"create password hasher: concurrency:"},
			absent: []string{"create session policy"},
		},
		{
			name:   "zero idle timeout",
			modify: func(cfg *Config) { cfg.SessionIdleTimeout = 0 },
			want:   []string{"create session policy: idle timeout: must be positive, got 0s"},
			absent: []string{"create password hasher"},
		},
		{
			name:   "negative absolute timeout",
			modify: func(cfg *Config) { cfg.SessionAbsoluteTimeout = -time.Hour },
			want:   []string{"create session policy: absolute timeout: must be at least 1s, got -1h0m0s"},
			absent: []string{"create password hasher"},
		},
		{
			name:   "zero session lookup timeout",
			modify: func(cfg *Config) { cfg.SessionLookupTimeout = 0 },
			want:   []string{"session lookup timeout: must be positive, got 0s"},
			absent: []string{"create password hasher", "create session policy", "create login IP limiter"},
		},
		{
			name:   "invalid login IP limit",
			modify: func(cfg *Config) { cfg.LoginIPLimit.Count = 0 },
			want:   []string{"create login IP limiter: count: must be at least 1, got 0"},
			absent: []string{"create password hasher", "create session policy", "create login account limiter"},
		},
		{
			name:   "zero login IP limit",
			modify: func(cfg *Config) { cfg.LoginIPLimit = ratelimit.Limit{} },
			want: []string{
				"create login IP limiter: count: must be at least 1, got 0",
				"period: must be positive, got 0s",
			},
			absent: []string{"create password hasher", "create session policy"},
		},
		{
			name:   "invalid login account limit",
			modify: func(cfg *Config) { cfg.LoginAccountLimit.Per = -time.Minute },
			want:   []string{"create login account limiter: period: must be positive, got -1m0s"},
			absent: []string{"create password hasher", "create session policy", "create login IP limiter"},
		},
		{
			name:   "invalid register IP limit",
			modify: func(cfg *Config) { cfg.RegisterIPLimit.Count = -1 },
			want:   []string{"create register IP limiter: count: must be at least 1, got -1"},
			absent: []string{"create password hasher", "create session policy", "create login IP limiter", "create login account limiter"},
		},
		{
			name: "both",
			modify: func(cfg *Config) {
				cfg.Argon2.Iterations = 0
				cfg.SessionIdleTimeout = 0
			},
			want: []string{
				"create password hasher: validate argon2id params:",
				"create session policy: idle timeout:",
			},
		},
		{
			name: "every part",
			modify: func(cfg *Config) {
				cfg.Argon2.Iterations = 0
				cfg.SessionIdleTimeout = 0
				cfg.SessionLookupTimeout = -time.Second
				cfg.LoginIPLimit.Per = 0
				cfg.LoginAccountLimit.Count = 0
				cfg.RegisterIPLimit.Per = -time.Hour
			},
			want: []string{
				"create password hasher: validate argon2id params:",
				"create session policy: idle timeout:",
				"session lookup timeout: must be positive, got -1s",
				"create login IP limiter: period: must be positive, got 0s",
				"create login account limiter: count: must be at least 1, got 0",
				"create register IP limiter: period: must be positive, got -1h0m0s",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := validConfig()
			tt.modify(&cfg)
			s, err := New(nil, noEvents{}, cfg)
			if err == nil {
				t.Fatal("got nil error")
			}
			if s != nil {
				t.Errorf("service: got %v, want nil", s)
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q doesn't contain %q", err, w)
				}
			}
			for _, a := range tt.absent {
				if strings.Contains(err.Error(), a) {
					t.Errorf("error %q contains %q", err, a)
				}
			}
		})
	}
}

// A valid configuration builds a service whose routes register: a GET on
// each path is method-not-allowed with Allow: POST, without reaching a handler.
func TestNew_RegistersRoutes(t *testing.T) {
	t.Parallel()
	s, err := New(nil, noEvents{}, validConfig())
	if err != nil {
		t.Fatal(err)
	}
	var got error
	api := httpkit.NewAPI(httpkit.APIConfig{
		Timeout:   time.Minute,
		OnError:   func(_ http.ResponseWriter, _ *http.Request, err error) { got = err },
		Protected: []httpkit.RouteMiddleware{func(next httpkit.HandlerFunc) httpkit.HandlerFunc { return next }},
		Active:    []httpkit.RouteMiddleware{func(next httpkit.HandlerFunc) httpkit.HandlerFunc { return next }},
	})
	s.RegisterRoutes(api)

	for _, path := range []string{"/api/users", "/api/sessions"} {
		got = nil
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		if !errors.Is(got, httpkit.ErrMethodNotAllowed) {
			t.Errorf("GET %s: error %v, want %v", path, got, httpkit.ErrMethodNotAllowed)
		}
		if allow := rec.Header().Get("Allow"); allow != "POST" {
			t.Errorf("GET %s: Allow %q, want %q", path, allow, "POST")
		}
	}
}

// The service declares its expired-session cleanup as an hourly job, which
// the jobs runner accepts.
func TestService_PeriodicJobs(t *testing.T) {
	t.Parallel()
	s, err := New(nil, noEvents{}, validConfig())
	if err != nil {
		t.Fatal(err)
	}

	periodic := s.PeriodicJobs()
	if len(periodic) != 1 {
		t.Fatalf("jobs: got %d, want 1", len(periodic))
	}
	p := periodic[0]
	if p.Name != "identity.delete_expired_sessions" {
		t.Errorf("name: got %q, want %q", p.Name, "identity.delete_expired_sessions")
	}
	if p.Interval != time.Hour {
		t.Errorf("interval: got %v, want %v", p.Interval, time.Hour)
	}
	if p.Handle == nil {
		t.Error("handle: got nil")
	}
	if _, err := jobs.NewRunner(slog.New(slog.DiscardHandler), periodic, jobs.Config{RunTimeout: time.Minute}); err != nil {
		t.Errorf("new runner: %v", err)
	}
}

// The service declares the questions it answers: IsSessionActive, so a
// dispatcher on which it's asked checks.
func TestService_Answers(t *testing.T) {
	t.Parallel()
	s, err := New(nil, noEvents{}, validConfig())
	if err != nil {
		t.Fatal(err)
	}
	d := dispatch.New(slog.New(slog.DiscardHandler))
	d.RegisterAnswers(s)
	d.RegisterQuestions(sessionQuestions{})
	if err := d.Check(); err != nil {
		t.Error(err)
	}
}

// sessionQuestions asks whether a session is active.
type sessionQuestions struct{}

func (sessionQuestions) Asks() []dispatch.Question {
	return []dispatch.Question{dispatch.QuestionOf[contract.IsSessionActive, contract.IsSessionActiveAnswer]()}
}

// The service declares the events it publishes: SessionDeleted.
func TestService_Publishes(t *testing.T) {
	t.Parallel()
	s, err := New(nil, noEvents{}, validConfig())
	if err != nil {
		t.Fatal(err)
	}
	want := []dispatch.Event{dispatch.EventOf[contract.SessionDeleted]()}
	if got := s.Publishes(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
