//go:build unit

package validator

import (
	"errors"
	"fmt"
	"testing"
)

// fe returns a field error for field.
func fe(field string) *FieldError {
	return NewFieldError(field, CodeRequired, fmt.Errorf("%q: %w", field, ErrRequired))
}

// A Collector records field errors in the order they're added until it holds
// its limit, and then nothing more, whatever is added.
func TestCollector_Limit(t *testing.T) {
	t.Parallel()

	c := NewCollector(3)
	c.Add(fe("a"), nil, errors.New("not a field error"))
	if c.Full() {
		t.Fatal("full with one error")
	}
	c.Add(errors.Join(fe("b"), fmt.Errorf("wrapped: %w", fe("c"))), fe("d"))
	if !c.Full() {
		t.Fatal("not full with three errors")
	}
	c.Add(fe("e"))
	assertFields(t, fields(c.Err()), []string{"a: required", "b: required", "c: required"})
}

// Err is nil when nothing was recorded, field errors added or not.
func TestCollector_ErrEmpty(t *testing.T) {
	t.Parallel()

	c := NewCollector(1)
	c.Add(nil, errors.New("not a field error"))
	if err := c.Err(); err != nil {
		t.Errorf("got %v, want nil", err)
	}
}

// Err joins the field errors, so errors.Is finds their sentinels.
func TestCollector_ErrJoins(t *testing.T) {
	t.Parallel()

	c := NewCollector(DefaultMaxErrors)
	c.Add(fe("a"), MaxLength("b", "long", 1))
	err := c.Err()
	if !errors.Is(err, ErrRequired) || !errors.Is(err, ErrMaxLength) {
		t.Errorf("got %v, want both sentinels", err)
	}
}

func TestNewCollector_PanicsBelowOne(t *testing.T) {
	t.Parallel()

	for _, limit := range []int{0, -1} {
		func() {
			defer func() {
				want := fmt.Sprintf("validator.NewCollector: limit %d is below 1", limit)
				if got := recover(); got != want {
					t.Errorf("limit %d: panic %v, want %q", limit, got, want)
				}
			}()
			NewCollector(limit)
		}()
	}
}
