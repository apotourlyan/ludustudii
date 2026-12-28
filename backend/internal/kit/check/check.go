// Package check provides the generic checks of a single value, a file for
// each kind: of a range (range.go), of a length (length.go), that a value is
// present (required.go) and of a text (text.go). OneOf is of any type.
//
// A check is a func(T) error and says only what is wrong with the value, such
// as "must be at least 1, got 0". Its caller says which value it is, as Value
// does. Each error is or wraps one of the Err sentinels. An error may give a
// number, such as a text's length, or the pattern a text has to match, but
// never holds the text, nor a parser's error that quotes it: a text can be a
// secret, such as a password.
package check

import (
	"fmt"
	"slices"
)

// Value runs checks on val in order, up to the first that fails, and
// returns that failure prefixed with name, or nil when every check passes. A
// constructor joins the results for its parameters with errors.Join, to
// report every invalid one at once.
//
// name says only which value it is, in plain words, with its unit in
// parentheses when it needs one, such as "idle timeout" or "memory (KiB)".
// It gives no action and no package: the constructor's caller adds the
// context.
func Value[T any](name string, val T, checks ...func(T) error) error {
	for _, check := range checks {
		if err := check(val); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// OneOf returns a check that a value is one of allowed.
func OneOf[T comparable](allowed []T) func(T) error {
	return func(val T) error {
		if !slices.Contains(allowed, val) {
			return ErrNotAllowed
		}
		return nil
	}
}
