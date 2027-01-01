package validator

import (
	"errors"
	"fmt"
	"iter"
)

// DefaultMaxErrors is the most field errors a request's validation
// collects, unless its endpoint names another limit in its domain
// (ADR 0058).
const DefaultMaxErrors = 50

// A Rule is a sequence of check results, one for each check it runs: nil
// for a check that passed, an error holding *FieldErrors for one that
// failed (ADR 0059). Its checks run only when Validate pulls their results,
// one at a time, in order, and Validate stops pulling at its limit, so no
// check after that runs.
//
// A rule must return as soon as yield returns false: Go panics if it
// calls yield again, which would turn a 400 validation error into a 500.
// Rules are normally built with Field, Slice, Map, Pointer, PointerOrNil and
// All, which keep that contract.
type Rule iter.Seq[error]

// Validate pulls the results of rules in order and returns their field
// errors joined, at most DefaultMaxErrors of them, the first in the order
// the rules found them; nil when there are none (ADR 0058). The limit keeps
// a small request from causing unbounded checking or a huge response: a
// body of a few kilobytes with lists in it could otherwise fail thousands
// of checks. An endpoint with a reason for another limit gets its own
// function, with that limit named in its domain, when it first needs one
// (ADR 0059).
//
// A request's rules run depth first, in the order of its fields, so the
// errors kept are the first in that order, the same for the same request
// every time. Once the limit is reached, Validate pulls nothing more, so
// no further check runs, nor any function that builds the rule of a nested
// object.
//
// It panics when a check returns an error that holds no *FieldError, a
// programming error: recording nothing would pass the input the check
// refused.
func Validate(rules ...Rule) error {
	return validate(DefaultMaxErrors, rules...)
}

// validate is Validate with limit for DefaultMaxErrors. It panics when
// limit is below 1, a programming error.
func validate(limit int, rules ...Rule) error {
	if limit < 1 {
		panic(fmt.Sprintf("validator.validate: limit %d is below 1", limit))
	}
	var errs []error
	for err := range All(rules...) {
		if err == nil {
			continue
		}
		fes := FieldErrors(err)
		if len(fes) == 0 {
			panic(fmt.Sprintf("validator: a check returned %q, which holds no *FieldError", err))
		}
		for _, fe := range fes {
			errs = append(errs, fe)
			if len(errs) == limit {
				return errors.Join(errs...)
			}
		}
	}
	return errors.Join(errs...)
}

// Field returns a rule that runs checkFn on val, the value of field, when
// its result is pulled: a rule of one check. checkFn is a plain check, such
// as UUID, or a domain's rule, such as domain.ValidateTitle, and OrNil or
// OrEmpty make it accept an absent value.
func Field[T any](field string, val T, checkFn func(field string, val T) error) Rule {
	return func(yield func(error) bool) {
		yield(checkFn(field, val))
	}
}

// FieldOf returns a function that builds Field(field, val, checkFn), the
// check function Slice and Map take for entries that are plain values,
// such as Slice("tags", tags, b, FieldOf(MaxLengthOf(20))).
// Building the rule runs nothing; checkFn runs once, when its result is
// pulled.
func FieldOf[T any](checkFn func(field string, val T) error) func(field string, val T) Rule {
	return func(field string, val T) Rule {
		return Field(field, val, checkFn)
	}
}

// All returns a rule that runs rules in order, the results of each before
// the next's. It stops when its consumer stops.
func All(rules ...Rule) Rule {
	return func(yield func(error) bool) {
		for _, r := range rules {
			for err := range r {
				if !yield(err) {
					return
				}
			}
		}
	}
}

// OrNil returns checkFn made to accept a nil pointer, an absent optional
// value, without calling checkFn; any other val is checked as the value it
// points to.
func OrNil[T any](checkFn func(field string, val T) error) func(field string, val *T) error {
	return func(field string, val *T) error {
		if val == nil {
			return nil
		}
		return checkFn(field, *val)
	}
}

// OrEmpty returns checkFn made to accept an empty string, an absent optional
// value, without calling checkFn; any other val is checked by checkFn.
func OrEmpty(checkFn func(field, val string) error) func(field, val string) error {
	return func(field, val string) error {
		if val == "" {
			return nil
		}
		return checkFn(field, val)
	}
}
