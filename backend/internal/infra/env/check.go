package env

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"time"
)

// The checks below return an error when a variable's value is out of range.
// The error says what the value must be; its caller names the variable.

// atLeast checks that a value is lowest or more.
func atLeast[T cmp.Ordered](lowest T) func(T) error {
	return func(val T) error {
		if val < lowest {
			return fmt.Errorf("must be at least %v, got %v", lowest, val)
		}
		return nil
	}
}

// between checks that a value is from lowest to highest, both included.
func between[T cmp.Ordered](lowest, highest T) func(T) error {
	return func(val T) error {
		if val < lowest || val > highest {
			return fmt.Errorf("must be %v to %v, got %v", lowest, highest, val)
		}
		return nil
	}
}

// positive checks that a duration is above 0.
func positive(val time.Duration) error {
	if val <= 0 {
		return fmt.Errorf("must be positive, got %v", val)
	}
	return nil
}

// zeroOrMore checks that a duration isn't negative.
func zeroOrMore(val time.Duration) error {
	if val < 0 {
		return fmt.Errorf("must be 0 or more, got %v", val)
	}
	return nil
}

// zeroOrAtLeast checks that a duration is 0, or lowest or more.
func zeroOrAtLeast(lowest time.Duration) func(time.Duration) error {
	return func(val time.Duration) error {
		if val != 0 && val < lowest {
			return fmt.Errorf("must be 0 or at least %v", lowest)
		}
		return nil
	}
}

// postgresURL checks that a string is a postgres:// or postgresql:// URL. Its
// error quotes none of the string, which can hold a password.
func postgresURL(val string) error {
	u, err := url.Parse(val)
	if err != nil || u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return errors.New("must be a postgres:// or postgresql:// URL")
	}
	return nil
}
