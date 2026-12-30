// Package jobs is the contract between services and the jobs subsystem
// (ADR 0051). Services declare jobs here and never import the subsystem
// (internal/jobs), which decides when they run; the owning service decides
// what they do. Delivery is at least once, so every handler is idempotent.
package jobs

import (
	"context"
	"time"
)

// Periodic declares a job that runs on a fixed interval for the server's
// lifetime.
type Periodic struct {
	// Name is "<service>.<job>" in lower snake case, unique across the
	// application, such as "identity.delete_expired_sessions".
	Name string
	// Interval is the time between the starts of two runs.
	Interval time.Duration
	// Handle runs the job once. Its context is cancelled when the server
	// shuts down, and ends after the limit on one run, past which the run
	// counts as failed (ADR 0077). It must be idempotent.
	Handle func(ctx context.Context) error
}
