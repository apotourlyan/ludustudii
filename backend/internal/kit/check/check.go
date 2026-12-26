// Package check provides checks of a single value. A check is a func(T)
// error and says only what is wrong with the value, such as "must be at
// least 1, got 0". Its caller says which value it is.
package check

import (
	"cmp"
	"fmt"
	"time"
)

// number is any type whose values are integers or floating-point numbers,
// time.Duration included.
type number interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr |
		~float32 | ~float64
}

// The checks a floating-point number can reach compare with cmp.Less, which
// orders a NaN below every number, so that a NaN fails them: <, > and <= are
// all false for it.

// AtLeast returns a check that a value is lowest or more.
func AtLeast[T cmp.Ordered](lowest T) func(T) error {
	return func(val T) error {
		if cmp.Less(val, lowest) {
			return fmt.Errorf("must be at least %v, got %v", lowest, val)
		}
		return nil
	}
}

// Between returns a check that a value is from lowest to highest, both
// included.
func Between[T cmp.Ordered](lowest, highest T) func(T) error {
	return func(val T) error {
		if cmp.Less(val, lowest) || cmp.Less(highest, val) {
			return fmt.Errorf("must be %v to %v, got %v", lowest, highest, val)
		}
		return nil
	}
}

// Positive checks that a number is above 0.
func Positive[T number](val T) error {
	if !cmp.Less(0, val) {
		return fmt.Errorf("must be positive, got %v", val)
	}
	return nil
}

// ZeroOrMore checks that a number isn't negative.
func ZeroOrMore[T number](val T) error {
	if cmp.Less(val, 0) {
		return fmt.Errorf("must be 0 or more, got %v", val)
	}
	return nil
}

// ZeroOrAtLeast returns a check that a duration is 0, or lowest or more.
func ZeroOrAtLeast(lowest time.Duration) func(time.Duration) error {
	return func(val time.Duration) error {
		if val != 0 && val < lowest {
			return fmt.Errorf("must be 0 or at least %v", lowest)
		}
		return nil
	}
}
