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
