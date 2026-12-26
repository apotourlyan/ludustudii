//go:build unit

package env

import (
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
	for _, tt := range []struct {
		val  int
		want string
	}{
		{val: 1, want: "must be at least 2, got 1"},
		{val: 2},
		{val: 3},
	} {
		assertCheck(t, atLeast(2)(tt.val), tt.want)
	}
}

// A bound and a value print in their type's own form.
func TestAtLeast_Duration(t *testing.T) {
	assertCheck(t, atLeast(time.Second)(time.Second), "")
	assertCheck(t, atLeast(time.Second)(999*time.Millisecond),
		"must be at least 1s, got 999ms")
}

func TestBetween(t *testing.T) {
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
		assertCheck(t, between[uint32](2, 4)(tt.val), tt.want)
	}
}

func TestPositive(t *testing.T) {
	for _, tt := range []struct {
		val  time.Duration
		want string
	}{
		{val: -1, want: "must be positive, got -1ns"},
		{val: 0, want: "must be positive, got 0s"},
		{val: 1},
	} {
		assertCheck(t, positive(tt.val), tt.want)
	}
}

func TestZeroOrMore(t *testing.T) {
	for _, tt := range []struct {
		val  time.Duration
		want string
	}{
		{val: -1, want: "must be 0 or more, got -1ns"},
		{val: 0},
		{val: 1},
	} {
		assertCheck(t, zeroOrMore(tt.val), tt.want)
	}
}

func TestZeroOrAtLeast(t *testing.T) {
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
		assertCheck(t, zeroOrAtLeast(time.Second)(tt.val), tt.want)
	}
}

func TestPostgresURL(t *testing.T) {
	const want = "must be a postgres:// or postgresql:// URL"
	for _, tt := range []struct {
		val  string
		want string
	}{
		{val: "postgres://localhost:5432/db"},
		{val: "postgresql://localhost:5432/db"},
		{val: "mysql://localhost:3306/db", want: want},
		{val: "localhost/db", want: want},
		{val: "postgres://dbuser:hunter12@localhost:notaport/db", want: want},
	} {
		assertCheck(t, postgresURL(tt.val), tt.want)
	}
}
