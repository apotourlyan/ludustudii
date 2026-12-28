package check

import (
	"fmt"
	"unicode/utf8"
)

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

// MinLength returns a check that a text has at least lowest characters,
// counted in runes.
func MinLength(lowest int) func(string) error {
	return func(val string) error {
		return MinCount(lowest)(utf8.RuneCountInString(val))
	}
}

// MaxLength returns a check that a text has at most highest characters,
// counted in runes.
func MaxLength(highest int) func(string) error {
	return func(val string) error {
		return MaxCount(highest)(utf8.RuneCountInString(val))
	}
}
