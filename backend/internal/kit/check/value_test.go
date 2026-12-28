//go:build unit

package check

import (
	"errors"
	"testing"
)

func TestValue(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name   string
		val    int
		checks []func(int) error
		want   string
	}{
		{name: "no checks", val: 1},
		{name: "all pass", val: 5, checks: []func(int) error{AtLeast(3), Between(4, 9)}},
		{name: "last fails", val: 3, checks: []func(int) error{AtLeast(3), Between(4, 9)}, want: "limit: must be 4 to 9, got 3"},
		{name: "first of several", val: 2, checks: []func(int) error{AtLeast(3), Between(4, 9)}, want: "limit: must be at least 3, got 2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertCheck(t, Value("limit", tt.val, tt.checks...), tt.want)
		})
	}
}

func TestValue_KeepsTheSentinel(t *testing.T) {
	t.Parallel()

	if err := Value("limit", 0, AtLeast(1)); !errors.Is(err, ErrOutOfRange) {
		t.Errorf("got %v, want an error that is ErrOutOfRange", err)
	}
}

// A check runs only when every check before it passed.
func TestValue_StopsAtFailure(t *testing.T) {
	t.Parallel()

	ran := false
	after := func(int) error {
		ran = true
		return nil
	}
	if err := Value("limit", 1, AtLeast(1), after); err != nil || !ran {
		t.Fatalf("passing checks: got %v, ran the last: %v; want no error, true", err, ran)
	}
	ran = false
	if err := Value("limit", 0, AtLeast(1), after); err == nil || ran {
		t.Errorf("failing check: got %v, ran the next: %v; want an error, false", err, ran)
	}
}
