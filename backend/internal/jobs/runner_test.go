//go:build unit

package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	kitjobs "github.com/apotourlyan/ludustudii/internal/kit/jobs"
)

const jobName = "test.job"

// testConfig is the runner's configuration in the tests, with a run timeout
// no run reaches but the one of its own test.
var testConfig = Config{RunTimeout: 24 * time.Hour}

// recorder is a slog.Handler that keeps every record, at every level.
type recorder struct {
	mu      sync.Mutex
	records []slog.Record
}

func (h *recorder) Enabled(context.Context, slog.Level) bool { return true }

func (h *recorder) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, r.Clone())
	return nil
}

func (h *recorder) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *recorder) WithGroup(string) slog.Handler      { return h }

// entry is a logged record with its attributes by key.
type entry struct {
	level slog.Level
	msg   string
	attrs map[string]slog.Value
}

func (h *recorder) entries() []entry {
	h.mu.Lock()
	defer h.mu.Unlock()
	var es []entry
	for _, r := range h.records {
		e := entry{level: r.Level, msg: r.Message, attrs: map[string]slog.Value{}}
		r.Attrs(func(a slog.Attr) bool {
			e.attrs[a.Key] = a.Value
			return true
		})
		es = append(es, e)
	}
	return es
}

// at returns the entries logged at level.
func (h *recorder) at(level slog.Level) []entry {
	var es []entry
	for _, e := range h.entries() {
		if e.level == level {
			es = append(es, e)
		}
	}
	return es
}

// assertJobAttrs checks that e names the job and carries a duration.
func assertJobAttrs(t *testing.T, e entry) {
	t.Helper()
	if got := e.attrs["job"].String(); got != jobName {
		t.Errorf("%q: job %q, want %q", e.msg, got, jobName)
	}
	if d, ok := e.attrs["duration"]; !ok || d.Kind() != slog.KindDuration {
		t.Errorf("%q: duration %v, want a duration", e.msg, d)
	}
}

// startRunner runs a Runner for periodic in the background and returns its
// log and a function that cancels the run and waits for Run to return.
func startRunner(t *testing.T, periodic ...kitjobs.Periodic) (*recorder, func()) {
	t.Helper()
	rec := &recorder{}
	r, err := NewRunner(slog.New(rec), periodic, testConfig)
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(done)
	}()
	return rec, func() {
		cancel()
		<-done
	}
}

// starts records when each run starts, as the time since the test began.
type starts struct {
	mu     sync.Mutex
	origin time.Time
	at     []time.Duration
}

func newStarts() *starts { return &starts{origin: time.Now()} }

func (s *starts) add() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.at = append(s.at, time.Since(s.origin))
}

func (s *starts) get() []time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.at)
}

// A job runs once at start, then once per interval, and each success is
// logged at DEBUG.
func TestRunner_Run_Schedule(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := newStarts()
		log, stop := startRunner(t, kitjobs.Periodic{
			Name: jobName, Interval: time.Hour,
			Handle: func(context.Context) error { s.add(); return nil },
		})

		synctest.Wait()
		if got := s.get(); !slices.Equal(got, []time.Duration{0}) {
			t.Errorf("before the first interval: runs at %v, want [0s]", got)
		}
		time.Sleep(3*time.Hour + time.Minute)
		synctest.Wait()
		stop()

		want := []time.Duration{0, time.Hour, 2 * time.Hour, 3 * time.Hour}
		if got := s.get(); !slices.Equal(got, want) {
			t.Errorf("runs at %v, want %v", got, want)
		}
		debug := log.at(slog.LevelDebug)
		if len(debug) != len(want) {
			t.Fatalf("debug records: got %d, want %d", len(debug), len(want))
		}
		for _, e := range debug {
			assertJobAttrs(t, e)
		}
	})
}

// A run that outlasts the interval doesn't overlap the next. The ticks it
// missed aren't queued: the ticker keeps one, so the next run starts right
// after, and the job is back on its schedule.
func TestRunner_Run_SlowRun(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := newStarts()
		var running, maxRunning atomic.Int32
		first := true
		_, stop := startRunner(t, kitjobs.Periodic{
			Name: jobName, Interval: time.Hour,
			Handle: func(context.Context) error {
				n := running.Add(1)
				defer running.Add(-1)
				if n > maxRunning.Load() {
					maxRunning.Store(n)
				}
				s.add()
				if first {
					first = false
					time.Sleep(3*time.Hour + 30*time.Minute)
				}
				return nil
			},
		})

		time.Sleep(5*time.Hour + time.Minute)
		synctest.Wait()
		stop()

		want := []time.Duration{0, 3*time.Hour + 30*time.Minute, 4 * time.Hour, 5 * time.Hour}
		if got := s.get(); !slices.Equal(got, want) {
			t.Errorf("runs at %v, want %v", got, want)
		}
		if n := maxRunning.Load(); n != 1 {
			t.Errorf("runs at once: got %d, want 1", n)
		}
	})
}

// A failed run is logged at ERROR with the job's name, the error and the
// duration, and the job keeps its schedule. A cancellation while the run's
// context is still live is a failure too.
func TestRunner_Run_Error(t *testing.T) {
	t.Parallel()
	for _, jobErr := range []error{errors.New("connection refused"), context.Canceled} {
		t.Run(jobErr.Error(), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var runs atomic.Int32
				log, stop := startRunner(t, kitjobs.Periodic{
					Name: jobName, Interval: time.Hour,
					Handle: func(context.Context) error { runs.Add(1); return jobErr },
				})

				time.Sleep(time.Hour + time.Minute)
				synctest.Wait()
				stop()

				if n := runs.Load(); n != 2 {
					t.Errorf("runs: got %d, want 2", n)
				}
				errs := log.at(slog.LevelError)
				if len(errs) != 2 {
					t.Fatalf("error records: got %d, want 2", len(errs))
				}
				for _, e := range errs {
					assertJobAttrs(t, e)
					if got, _ := e.attrs["error"].Any().(error); !errors.Is(got, jobErr) {
						t.Errorf("error: got %v, want %v", got, jobErr)
					}
				}
			})
		})
	}
}

// A run's context ends after the run timeout, counted from the run's start:
// the run that waits on it is logged at ERROR as failed, and the next one,
// on schedule, gets the whole timeout again.
func TestRunner_Run_Timeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := newStarts()
		log, stop := startRunner(t, kitjobs.Periodic{
			Name: jobName, Interval: 30 * time.Hour,
			Handle: func(ctx context.Context) error {
				s.add()
				<-ctx.Done()
				return fmt.Errorf("delete: %w", ctx.Err())
			},
		})

		time.Sleep(30*time.Hour + testConfig.RunTimeout + time.Minute)
		synctest.Wait()
		stop()

		if got, want := s.get(), []time.Duration{0, 30 * time.Hour}; !slices.Equal(got, want) {
			t.Errorf("runs at %v, want %v", got, want)
		}
		errs := log.at(slog.LevelError)
		if len(errs) != 2 {
			t.Fatalf("error records: got %d, want 2", len(errs))
		}
		for _, e := range errs {
			assertJobAttrs(t, e)
			if got, _ := e.attrs["error"].Any().(error); !errors.Is(got, context.DeadlineExceeded) {
				t.Errorf("error: got %v, want %v", got, context.DeadlineExceeded)
			}
			if got := e.attrs["duration"].Duration(); got != testConfig.RunTimeout {
				t.Errorf("duration: got %v, want %v", got, testConfig.RunTimeout)
			}
		}
	})
}

// A panic is recovered and logged at ERROR with the job's name, the value
// and the stack, and the job keeps its schedule.
func TestRunner_Run_Panic(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var runs atomic.Int32
		log, stop := startRunner(t, kitjobs.Periodic{
			Name: jobName, Interval: time.Hour,
			Handle: func(context.Context) error {
				if runs.Add(1) == 1 {
					panic("boom")
				}
				return nil
			},
		})

		time.Sleep(time.Hour + time.Minute)
		synctest.Wait()
		stop()

		if n := runs.Load(); n != 2 {
			t.Errorf("runs: got %d, want 2", n)
		}
		errs := log.at(slog.LevelError)
		if len(errs) != 1 {
			t.Fatalf("error records: got %d, want 1", len(errs))
		}
		e := errs[0]
		assertJobAttrs(t, e)
		if got := e.attrs["panic"].String(); got != "boom" {
			t.Errorf("panic: got %q, want %q", got, "boom")
		}
		if stack := e.attrs["stack"].String(); !strings.Contains(stack, "TestRunner_Run_Panic") {
			t.Errorf("stack doesn't reach the handler:\n%s", stack)
		}
		if n := len(log.at(slog.LevelDebug)); n != 1 {
			t.Errorf("debug records after the panic: got %d, want 1", n)
		}
	})
}

// Cancelling the context cancels a run in progress and stops every job.
// Run returns only after the run in progress has returned, and its
// cancellation is logged at DEBUG, not ERROR.
func TestRunner_Run_Cancel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		rec := &recorder{}
		release := make(chan struct{})
		var quickRuns atomic.Int32
		r, err := NewRunner(slog.New(rec), []kitjobs.Periodic{
			{
				Name: jobName, Interval: time.Hour,
				Handle: func(ctx context.Context) error {
					<-ctx.Done()
					<-release // finishing its work after the cancellation
					return fmt.Errorf("delete: %w", ctx.Err())
				},
			},
			{
				Name: "test.quick", Interval: time.Minute,
				Handle: func(context.Context) error { quickRuns.Add(1); return nil },
			},
		}, testConfig)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			r.Run(ctx)
			close(done)
		}()

		time.Sleep(30 * time.Second)
		cancel()
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("Run returned before the run in progress")
		default:
		}
		close(release)
		<-done

		time.Sleep(time.Hour)
		if n := quickRuns.Load(); n != 1 {
			t.Errorf("quick job runs: got %d, want 1", n)
		}
		if errs := rec.at(slog.LevelError); len(errs) != 0 {
			t.Errorf("error records: got %v, want none", errs)
		}
		var cancelled []entry
		for _, e := range rec.at(slog.LevelDebug) {
			if e.attrs["job"].String() == jobName {
				cancelled = append(cancelled, e)
			}
		}
		if len(cancelled) != 1 {
			t.Fatalf("debug records for %s: got %d, want 1", jobName, len(cancelled))
		}
		assertJobAttrs(t, cancelled[0])
		if got, _ := cancelled[0].attrs["error"].Any().(error); !errors.Is(got, context.Canceled) {
			t.Errorf("error: got %v, want %v", got, context.Canceled)
		}
	})
}

// The runner keeps its own copy of the jobs: changing the caller's slice
// after NewRunner doesn't change what Run runs, so it runs only what passed
// validation.
func TestRunner_Run_OwnCopy(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var declared, replaced atomic.Int32
		periodic := []kitjobs.Periodic{{
			Name: jobName, Interval: time.Hour,
			Handle: func(context.Context) error { declared.Add(1); return nil },
		}}
		r, err := NewRunner(slog.New(&recorder{}), periodic, testConfig)
		if err != nil {
			t.Fatal(err)
		}
		periodic[0] = kitjobs.Periodic{
			Name: "test.replaced", Interval: time.Minute,
			Handle: func(context.Context) error { replaced.Add(1); return nil },
		}

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			r.Run(ctx)
			close(done)
		}()
		time.Sleep(time.Hour + time.Minute)
		synctest.Wait()
		cancel()
		<-done

		if n := declared.Load(); n != 2 {
			t.Errorf("declared job runs: got %d, want 2", n)
		}
		if n := replaced.Load(); n != 0 {
			t.Errorf("replaced job runs: got %d, want 0", n)
		}
	})
}

// Without jobs, Run still returns only once its context is cancelled.
func TestRunner_Run_NoJobs(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		r, err := NewRunner(slog.New(&recorder{}), nil, testConfig)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			r.Run(ctx)
			close(done)
		}()
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("Run returned before its context was cancelled")
		default:
		}
		cancel()
		<-done
	})
}

func TestNewRunner(t *testing.T) {
	t.Parallel()
	handle := func(context.Context) error { return nil }
	job := func(name string) kitjobs.Periodic {
		return kitjobs.Periodic{Name: name, Interval: time.Hour, Handle: handle}
	}
	tests := []struct {
		name     string
		periodic []kitjobs.Periodic
		want     []string
	}{
		{name: "no jobs"},
		{
			name: "valid names",
			periodic: []kitjobs.Periodic{
				job("identity.delete_expired_sessions"), job("a.b"), job("lcards2.job_2"),
			},
		},
		{
			name:     "same job name in another service",
			periodic: []kitjobs.Periodic{job("identity.cleanup"), job("lcards.cleanup")},
		},
		{
			name:     "duplicate name",
			periodic: []kitjobs.Periodic{job("identity.x"), job("identity.y"), job("identity.x")},
			want:     []string{`periodic job "identity.x": name: must be unique`},
		},
		{
			name:     "zero interval",
			periodic: []kitjobs.Periodic{{Name: "identity.x", Handle: handle}},
			want:     []string{`periodic job "identity.x": interval: must be positive, got 0s`},
		},
		{
			name:     "negative interval",
			periodic: []kitjobs.Periodic{{Name: "identity.x", Interval: -time.Hour, Handle: handle}},
			want:     []string{`periodic job "identity.x": interval: must be positive, got -1h0m0s`},
		},
		{
			name:     "nil handler",
			periodic: []kitjobs.Periodic{{Name: "identity.x", Interval: time.Hour}},
			want:     []string{`periodic job "identity.x": handler: must not be nil`},
		},
		{
			name:     "several jobs and rules",
			periodic: []kitjobs.Periodic{{Name: "Identity.x"}, job("identity.y"), {Name: "identity.z", Interval: time.Hour}},
			want: []string{
				`periodic job "Identity.x": name: does not match`,
				`periodic job "Identity.x": interval: must be positive`,
				`periodic job "Identity.x": handler: must not be nil`,
				`periodic job "identity.z": handler: must not be nil`,
			},
		},
	}
	for _, name := range []string{
		"", "identity", "identity.", ".x", "Identity.x", "identity.X", "1identity.x",
		"identity.1x", "identity._x", "identity_x.y", "identity.x.y", "identity.x-y", "identity. x",
	} {
		tests = append(tests, struct {
			name     string
			periodic []kitjobs.Periodic
			want     []string
		}{
			name:     fmt.Sprintf("name %q", name),
			periodic: []kitjobs.Periodic{job(name)},
			want:     []string{fmt.Sprintf("periodic job %q: name: does not match %s", name, namePattern)},
		})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r, err := NewRunner(slog.New(&recorder{}), tt.periodic, testConfig)
			if len(tt.want) == 0 {
				if err != nil || r == nil {
					t.Fatalf("got %v, %v; want a runner", r, err)
				}
				return
			}
			if err == nil || r != nil {
				t.Fatalf("got %v, %v; want an error", r, err)
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q doesn't contain %q", err, w)
				}
			}
			if strings.Contains(err.Error(), `"identity.y"`) {
				t.Errorf("error %q names a valid job", err)
			}
		})
	}
}

// A run timeout that isn't positive is an error, reported with the jobs'.
func TestNewRunner_RunTimeout(t *testing.T) {
	t.Parallel()
	for timeout, want := range map[time.Duration]string{
		0:            "run timeout: must be positive, got 0s",
		-time.Second: "run timeout: must be positive, got -1s",
	} {
		r, err := NewRunner(slog.New(&recorder{}), []kitjobs.Periodic{{Name: "identity.x"}}, Config{RunTimeout: timeout})
		if err == nil || r != nil {
			t.Fatalf("%v: got %v, %v; want an error", timeout, r, err)
		}
		for _, w := range []string{want, `periodic job "identity.x": interval`} {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%v: error %q doesn't contain %q", timeout, err, w)
			}
		}
	}
}
