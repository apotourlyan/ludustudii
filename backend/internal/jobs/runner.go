// Package jobs is the jobs subsystem of ADR 0051 at its first stage: the
// in-process runner for the periodic jobs that services declare through
// kit/jobs. app.Run builds a Runner from every service's declarations and
// runs it for the server's lifetime. At the first on-demand job, a durable
// queue in PostgreSQL replaces the runner, and the job declarations stay
// the same.
//
// The subsystem decides when a job runs and never what it does: it imports
// no service, and services never import it.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/check"
	kitjobs "github.com/apotourlyan/ludustudii/internal/kit/jobs"
)

// namePattern is a job name: "<service>.<job>" in lower snake case.
var namePattern = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*$`)

// Config is what the Runner is configured with.
type Config struct {
	// RunTimeout is how long one run of a job may take (ADR 0076).
	RunTimeout time.Duration
}

// Runner runs periodic jobs in-process.
type Runner struct {
	log        *slog.Logger
	periodic   []kitjobs.Periodic
	runTimeout time.Duration
}

// NewRunner returns a Runner for periodic, configured by cfg, which logs to
// log. The run timeout must be positive. Every job needs a name that matches
// "<service>.<job>" in lower snake case and that no other job has, a positive
// interval and a handler. It reports each broken rule, a job's with its name,
// joined when several are.
func NewRunner(log *slog.Logger, periodic []kitjobs.Periodic, cfg Config) (*Runner, error) {
	// Validate the runner's own copy, so it runs exactly what passed.
	periodic = slices.Clone(periodic)
	if err := errors.Join(
		check.Value("run timeout", cfg.RunTimeout, check.Positive),
		validateJobs(periodic),
	); err != nil {
		return nil, err
	}
	return &Runner{log: log, periodic: periodic, runTimeout: cfg.RunTimeout}, nil
}

// validateJobs reports each rule a job in periodic breaks, prefixed with the
// job's name, joined when several are.
func validateJobs(periodic []kitjobs.Periodic) error {
	var errs []error
	seen := make(map[string]bool, len(periodic))
	for _, p := range periodic {
		for _, err := range validateJob(p) {
			errs = append(errs, fmt.Errorf("periodic job %q: %w", p.Name, err))
		}
		if seen[p.Name] {
			errs = append(errs, fmt.Errorf("periodic job %q: name: must be unique", p.Name))
		}
		seen[p.Name] = true
	}
	return errors.Join(errs...)
}

// validateJob returns an error for each rule p's own fields break. Whether
// its name is unique depends on the other jobs, so validateJobs checks that.
func validateJob(p kitjobs.Periodic) []error {
	var errs []error
	if err := check.Value("name", p.Name, check.Matches(namePattern)); err != nil {
		errs = append(errs, err)
	}
	if err := check.Value("interval", p.Interval, check.Positive); err != nil {
		errs = append(errs, err)
	}
	if p.Handle == nil {
		errs = append(errs, errors.New("handler: must not be nil"))
	}
	return errs
}

// Run runs every job in its own goroutine until ctx is cancelled, and
// returns once ctx is cancelled and every job has returned.
//
// A job runs once right away, then at its interval. Its runs never overlap:
// a run that takes longer than the interval delays the next, and the ticks
// it missed are dropped rather than queued. Each run gets ctx, which also ends
// after the run timeout, so cancelling ctx cancels a run in progress. A run
// that fails, such as by running out of time, or panics is logged, and the
// job keeps its schedule.
func (r *Runner) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, p := range r.periodic {
		wg.Go(func() { r.schedule(ctx, p) })
	}
	wg.Wait()
	<-ctx.Done()
}

// schedule runs p once, then on every tick of its interval, until ctx is
// cancelled.
func (r *Runner) schedule(ctx context.Context, p kitjobs.Periodic) {
	ticker := time.NewTicker(p.Interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		r.run(ctx, p)
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

// run runs p once, within the run timeout, and logs the outcome: a failure or
// a panic at ERROR, and success at DEBUG. A cancellation once ctx is done is
// logged at DEBUG too: shutting down isn't a failure (ADR 0050). A panic is
// recovered, since one in a background goroutine would crash the process.
func (r *Runner) run(ctx context.Context, p kitjobs.Periodic) {
	start := time.Now()
	defer func() {
		if v := recover(); v != nil {
			r.log.ErrorContext(ctx, "Periodic job panicked",
				"job", p.Name, "panic", v, "duration", time.Since(start), "stack", string(debug.Stack()))
		}
	}()

	runCtx, cancel := context.WithTimeout(ctx, r.runTimeout)
	defer cancel()
	err := p.Handle(runCtx)
	duration := time.Since(start)
	switch {
	case err == nil:
		r.log.DebugContext(ctx, "Periodic job finished", "job", p.Name, "duration", duration)
	case ctx.Err() != nil && errors.Is(err, context.Canceled):
		r.log.DebugContext(ctx, "Periodic job cancelled", "job", p.Name, "error", err, "duration", duration)
	default:
		r.log.ErrorContext(ctx, "Periodic job failed", "job", p.Name, "error", err, "duration", duration)
	}
}
