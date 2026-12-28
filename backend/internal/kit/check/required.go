package check

import "time"

// Required checks that val is not empty.
func Required(val string) error {
	if val == "" {
		return ErrRequired
	}
	return nil
}

// RequiredTime checks that val is not the zero time.
func RequiredTime(val time.Time) error {
	if val.IsZero() {
		return ErrRequired
	}
	return nil
}
