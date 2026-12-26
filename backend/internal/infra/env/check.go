package env

import (
	"cmp"
	"fmt"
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
