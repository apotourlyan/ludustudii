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

// Validate keeps field errors in the order its rules find them until it
// holds its limit, and then nothing more: a rule after that doesn't run.
func TestValidate_Limit(t *testing.T) {
	t.Parallel()

	ran := false
	err := Validate(3,
		Checks(fe("a"), nil, errors.New("not a field error")),
		Checks(errors.Join(fe("b"), fmt.Errorf("wrapped: %w", fe("c"))), fe("d")),
		func(c *collector) { ran = true },
	)
	assertFields(t, fields(err), []string{"a: required", "b: required", "c: required"})
	if ran {
		t.Error("ran a rule once full")
	}
}

// All runs its rules in order, and none once the limit is reached.
func TestAll(t *testing.T) {
	t.Parallel()

	var r recorder
	rule := func(field string) Rule {
		return func(c *collector) {
			r.calls = append(r.calls, field)
			c.add(fe(field))
		}
	}
	err := Validate(2, All(rule("a"), All(rule("b"), rule("c"))), rule("d"))
	assertFields(t, fields(err), []string{"a: required", "b: required"})
	assertFields(t, r.calls, []string{"a", "b"})
}

// Validate returns nil when nothing was found, field errors added or not,
// and when it has no rules.
func TestValidate_Empty(t *testing.T) {
	t.Parallel()

	if err := Validate(1, Checks(nil, errors.New("not a field error"))); err != nil {
		t.Errorf("no field errors: got %v, want nil", err)
	}
	if err := Validate(1); err != nil {
		t.Errorf("no rules: got %v, want nil", err)
	}
}

// Validate joins the field errors, so errors.Is finds their sentinels.
func TestValidate_Joins(t *testing.T) {
	t.Parallel()

	err := Validate(DefaultMaxErrors, Checks(fe("a"), MaxLength("b", "long", 1)))
	if !errors.Is(err, ErrRequired) || !errors.Is(err, ErrMaxLength) {
		t.Errorf("got %v, want both sentinels", err)
	}
}

func TestValidate_PanicsBelowOne(t *testing.T) {
	t.Parallel()

	for _, limit := range []int{0, -1} {
		func() {
			defer func() {
				want := fmt.Sprintf("validator.Validate: limit %d is below 1", limit)
				if got := recover(); got != want {
					t.Errorf("limit %d: panic %v, want %q", limit, got, want)
				}
			}()
			_ = Validate(limit)
		}()
	}
}
