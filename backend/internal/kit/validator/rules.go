package validator

import (
	"errors"
	"fmt"
)

// DefaultMaxErrors is the most field errors a request's validation
// collects, unless its endpoint names another limit in its domain
// (ADR 0058).
const DefaultMaxErrors = 50

// collector holds a request's field errors, up to a limit (ADR 0058). Once
// it holds its limit it records nothing more, and the rules that run other
// rules run nothing more, so checking stops where the limit is reached.
//
// It isn't safe for concurrent use; one request's validation runs on one
// goroutine.
type collector struct {
	limit int
	errs  []*FieldError
}

// add records the *FieldErrors in each of errs, as FieldErrors finds them,
// in order, until c holds its limit, and drops the rest. A nil error records
// nothing. It panics on an error that holds no *FieldError, a programming
// error: recording nothing would pass the input the check refused.
func (c *collector) add(errs ...error) {
	for _, err := range errs {
		fes := FieldErrors(err)
		if err != nil && len(fes) == 0 {
			panic(fmt.Sprintf("validator: a check returned %q, which holds no *FieldError", err))
		}
		for _, fe := range fes {
			if c.full() {
				return
			}
			c.errs = append(c.errs, fe)
		}
	}
}

// full reports whether c holds its limit.
func (c *collector) full() bool {
	return len(c.errs) >= c.limit
}

// A Rule is a check that Validate runs, adding its field errors to the
// request's until the limit is reached. Rules are built only from this
// package's functions, Checks, All, Items, Properties and NilOrPointer:
// that is what keeps a rule from bypassing the limit.
type Rule func(c *collector)

// Validate runs rules in order and returns their field errors joined, at
// most limit of them, the first in the order the rules found them; nil
// when there are none (ADR 0058). The limit keeps a small request from
// causing unbounded checking or a huge response: a body of a few kilobytes
// with lists in it could otherwise fail thousands of checks.
//
// A request's rules run depth first, in the order of its fields, so the
// errors kept are the first in that order, the same for the same request
// every time. Once the limit is reached, no further rule runs, nor any
// function that builds the rules of a nested object.
//
// It panics when limit is below 1, or when a check returns an error that
// holds no *FieldError: both are programming errors.
func Validate(limit int, rules ...Rule) error {
	if limit < 1 {
		panic(fmt.Sprintf("validator.Validate: limit %d is below 1", limit))
	}
	c := &collector{limit: limit}
	All(rules...)(c)
	if len(c.errs) == 0 {
		return nil
	}
	joined := make([]error, len(c.errs))
	for i, fe := range c.errs {
		joined[i] = fe
	}
	return errors.Join(joined...)
}

// Checks returns a rule that adds the results of plain checks, such as
// Required or MaxLength, in order. A nil result adds nothing; a result that
// holds no *FieldError panics when the rule runs.
func Checks(errs ...error) Rule {
	return func(c *collector) {
		c.add(errs...)
	}
}

// All returns a rule that runs rules in order, stopping once the limit is
// reached.
func All(rules ...Rule) Rule {
	return func(c *collector) {
		for _, r := range rules {
			if c.full() {
				return
			}
			r(c)
		}
	}
}
