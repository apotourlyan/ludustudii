// Package check provides the generic checks of a single value: of a number's
// or a duration's range, of a text (text.go), and of a value of any type. A
// check is a func(T) error and says only what is wrong with the value, such
// as "must be at least 1, got 0". Its caller says which value it is. Each
// error is or wraps one of the Err sentinels. A range check's error quotes
// the value; a text check's and OneOf's never do, since a text can be a
// secret.
package check

import (
	"fmt"
	"slices"
	"time"
)

// integer is any type whose values are integers, time.Duration included.
type integer interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr
}

// AtLeast returns a check that a value is lowest or more.
func AtLeast[T integer](lowest T) func(T) error {
	return func(val T) error {
		if val < lowest {
			return outOfRange("must be at least %v, got %v", lowest, val)
		}
		return nil
	}
}

// Between returns a check that a value is from lowest to highest, both
// included.
func Between[T integer](lowest, highest T) func(T) error {
	return func(val T) error {
		if val < lowest || val > highest {
			return outOfRange("must be %v to %v, got %v", lowest, highest, val)
		}
		return nil
	}
}

// Positive checks that a duration is above 0.
func Positive(val time.Duration) error {
	if val <= 0 {
		return outOfRange("must be positive, got %v", val)
	}
	return nil
}

// ZeroOrMore checks that a duration isn't negative.
func ZeroOrMore(val time.Duration) error {
	if val < 0 {
		return outOfRange("must be 0 or more, got %v", val)
	}
	return nil
}

// ZeroOrAtLeast returns a check that a duration is 0, or lowest or more.
func ZeroOrAtLeast(lowest time.Duration) func(time.Duration) error {
	return func(val time.Duration) error {
		if val != 0 && val < lowest {
			return outOfRange("must be 0 or at least %v", lowest)
		}
		return nil
	}
}

// outOfRange returns a range check's error, with the message format and args
// make.
func outOfRange(format string, args ...any) error {
	return &rangeError{msg: fmt.Sprintf(format, args...)}
}

// MinCount returns a check that a count, such as a list's length, is lowest
// or more.
func MinCount(lowest int) func(int) error {
	return func(n int) error {
		if n < lowest {
			return fmt.Errorf("%d/%d: %w", n, lowest, ErrMinLength)
		}
		return nil
	}
}

// MaxCount returns a check that a count, such as a list's length, is
// highest or less.
func MaxCount(highest int) func(int) error {
	return func(n int) error {
		if n > highest {
			return fmt.Errorf("%d/%d: %w", n, highest, ErrMaxLength)
		}
		return nil
	}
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

// RequiredTime checks that val is not the zero time.
func RequiredTime(val time.Time) error {
	if val.IsZero() {
		return ErrRequired
	}
	return nil
}
