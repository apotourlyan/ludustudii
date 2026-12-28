//go:build unit

package check

import (
	"errors"
	"testing"
	"time"
)

// assertCheck fails the test unless err's message is want, or err is nil
// when want is empty.
func assertCheck(t *testing.T, err error, want string) {
	t.Helper()
	got := ""
	if err != nil {
		got = err.Error()
	}
	if got != want {
		t.Errorf("error: got %q, want %q", got, want)
	}
}

func TestAtLeast(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		val  int
		want string
	}{
		{val: 1, want: "must be at least 2, got 1"},
		{val: 2},
		{val: 3},
	} {
		assertCheck(t, AtLeast(2)(tt.val), tt.want)
	}
}

// A bound and a value print in their type's own form.
func TestAtLeast_Duration(t *testing.T) {
	t.Parallel()

	assertCheck(t, AtLeast(time.Second)(time.Second), "")
	assertCheck(t, AtLeast(time.Second)(999*time.Millisecond),
		"must be at least 1s, got 999ms")
}

func TestBetween(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		val  uint32
		want string
	}{
		{val: 1, want: "must be 2 to 4, got 1"},
		{val: 2},
		{val: 3},
		{val: 4},
		{val: 5, want: "must be 2 to 4, got 5"},
	} {
		assertCheck(t, Between[uint32](2, 4)(tt.val), tt.want)
	}
}

func TestPositive(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		val  time.Duration
		want string
	}{
		{val: -1, want: "must be positive, got -1ns"},
		{val: 0, want: "must be positive, got 0s"},
		{val: 1},
	} {
		assertCheck(t, Positive(tt.val), tt.want)
	}
}

func TestZeroOrMore(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		val  time.Duration
		want string
	}{
		{val: -1, want: "must be 0 or more, got -1ns"},
		{val: 0},
		{val: 1},
	} {
		assertCheck(t, ZeroOrMore(tt.val), tt.want)
	}
}

func TestZeroOrAtLeast(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		val  time.Duration
		want string
	}{
		{val: -time.Second, want: "must be 0 or at least 1s"},
		{val: -1, want: "must be 0 or at least 1s"},
		{val: 0},
		{val: 1, want: "must be 0 or at least 1s"},
		{val: 999 * time.Millisecond, want: "must be 0 or at least 1s"},
		{val: time.Second},
	} {
		assertCheck(t, ZeroOrAtLeast(time.Second)(tt.val), tt.want)
	}
}

// Every range check's error is ErrOutOfRange, whose text its message
// leaves out.
func TestRangeChecks_ErrOutOfRange(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		err  error
	}{
		{name: "AtLeast", err: AtLeast(2)(1)},
		{name: "Between", err: Between(2, 4)(5)},
		{name: "Positive", err: Positive(0)},
		{name: "ZeroOrMore", err: ZeroOrMore(-1)},
		{name: "ZeroOrAtLeast", err: ZeroOrAtLeast(time.Second)(1)},
	} {
		if !errors.Is(tt.err, ErrOutOfRange) {
			t.Errorf("%s: got %v, want an error that is ErrOutOfRange", tt.name, tt.err)
		}
	}
}

func TestMinCount(t *testing.T) {
	t.Parallel()

	assertCheck(t, MinCount(2)(1), "1/2: is below minimum length")
	assertCheck(t, MinCount(2)(2), "")
	assertCheck(t, MinCount(2)(3), "")
	if err := MinCount(2)(1); !errors.Is(err, ErrMinLength) {
		t.Errorf("got %v, want %v", err, ErrMinLength)
	}
}

func TestMaxCount(t *testing.T) {
	t.Parallel()

	assertCheck(t, MaxCount(2)(1), "")
	assertCheck(t, MaxCount(2)(2), "")
	assertCheck(t, MaxCount(2)(3), "3/2: exceeds maximum length")
	if err := MaxCount(2)(3); !errors.Is(err, ErrMaxLength) {
		t.Errorf("got %v, want %v", err, ErrMaxLength)
	}
}

func TestOneOf(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name    string
		allowed []int
		val     int
		want    string
	}{
		{name: "first", allowed: []int{1, 2}, val: 1},
		{name: "last", allowed: []int{1, 2}, val: 2},
		{name: "another", allowed: []int{1, 2}, val: 3, want: "is not an allowed value"},
		{name: "nothing allowed", val: 1, want: "is not an allowed value"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertCheck(t, OneOf(tt.allowed)(tt.val), tt.want)
		})
	}
}

func TestRequiredTime(t *testing.T) {
	t.Parallel()

	assertCheck(t, RequiredTime(time.Unix(0, 0)), "")
	assertCheck(t, RequiredTime(time.Time{}), "is required")
}
