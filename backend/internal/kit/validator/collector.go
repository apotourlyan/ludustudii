package validator

import (
	"errors"
	"fmt"
)

// DefaultMaxErrors is the most field errors a request's validation
// collects, unless its endpoint names another limit in its domain
// (ADR 0058).
const DefaultMaxErrors = 50

// A Collector holds a request's field errors, up to a limit (ADR 0058). The
// limit keeps a small request from causing unbounded checking or a huge
// response: a body of a few kilobytes with lists in it could otherwise fail
// thousands of checks.
//
// Once it holds its limit, it records nothing more, and the checks that
// call other checks, Items, Properties and NilOrPointer, call nothing more,
// so checking stops where the limit is reached. A validate function runs
// its checks depth first, in the order of the request's fields, so the
// errors kept are the first in that order, the same for the same request
// every time.
//
// It isn't safe for concurrent use; one request's validation runs on one
// goroutine.
type Collector struct {
	limit int
	errs  []*FieldError
}

// NewCollector returns an empty Collector that holds at most limit field
// errors.
// It panics when limit is below 1: that's a programming error.
func NewCollector(limit int) *Collector {
	if limit < 1 {
		panic(fmt.Sprintf("validator.NewCollector: limit %d is below 1", limit))
	}
	return &Collector{limit: limit}
}

// Add records the *FieldErrors in each of errs, as FieldErrors finds them,
// in order, until c holds its limit, and drops the rest. A nil error, or
// one without field errors, records nothing.
func (c *Collector) Add(errs ...error) {
	for _, err := range errs {
		for _, fe := range FieldErrors(err) {
			if c.Full() {
				return
			}
			c.errs = append(c.errs, fe)
		}
	}
}

// Full reports whether c holds its limit.
func (c *Collector) Full() bool {
	return len(c.errs) >= c.limit
}

// Err returns the recorded field errors joined, in the order they were
// added; nil when there are none.
func (c *Collector) Err() error {
	if len(c.errs) == 0 {
		return nil
	}
	joined := make([]error, len(c.errs))
	for i, fe := range c.errs {
		joined[i] = fe
	}
	return errors.Join(joined...)
}
