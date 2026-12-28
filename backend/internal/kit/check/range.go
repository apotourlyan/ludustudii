package check

import (
	"fmt"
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

// rangeError is a range check's error. It says which values are in range
// rather than ErrOutOfRange's text, and still is ErrOutOfRange to errors.Is.
type rangeError struct {
	msg string
}

func (e *rangeError) Error() string { return e.msg }

func (e *rangeError) Unwrap() error { return ErrOutOfRange }
