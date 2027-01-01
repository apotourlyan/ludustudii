//go:build unit

package check

import (
	"testing"
	"time"
)

func TestRequiredTime(t *testing.T) {
	t.Parallel()

	assertCheck(t, RequiredTime(time.Unix(0, 0)), "")
	assertCheck(t, RequiredTime(time.Time{}), "is required")
}

// A pointer to a zero value is a value that was given.
func TestRequiredPointer(t *testing.T) {
	t.Parallel()

	assertCheck(t, RequiredPointer(new(int)), "")
	assertCheck(t, RequiredPointer[int](nil), "is required")
}
