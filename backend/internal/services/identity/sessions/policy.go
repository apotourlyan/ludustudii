package sessions

import (
	"errors"
	"fmt"
	"time"
)

// Policy decides when a session expires: IdleTimeout after its last use, and
// no later than AbsoluteTimeout after its creation. Build one with NewPolicy.
type Policy struct {
	IdleTimeout     time.Duration
	AbsoluteTimeout time.Duration
}

// NewPolicy returns the Policy for the idle and absolute timeouts. It reports
// each timeout that isn't positive, joined when both fail.
func NewPolicy(idle, absolute time.Duration) (Policy, error) {
	var errs []error
	if idle <= 0 {
		errs = append(errs, fmt.Errorf("validate idle timeout: must be positive, got %v", idle))
	}
	if absolute <= 0 {
		errs = append(errs, fmt.Errorf("validate absolute timeout: must be positive, got %v", absolute))
	}
	if err := errors.Join(errs...); err != nil {
		return Policy{}, err
	}
	return Policy{IdleTimeout: idle, AbsoluteTimeout: absolute}, nil
}

// ExpiresAt returns when a session created at createdAt and last used at
// lastSeenAt expires: the earlier of its idle and absolute limits.
func (p Policy) ExpiresAt(createdAt, lastSeenAt time.Time) time.Time {
	idle := lastSeenAt.Add(p.IdleTimeout)
	absolute := createdAt.Add(p.AbsoluteTimeout)
	if idle.Before(absolute) {
		return idle
	}
	return absolute
}
