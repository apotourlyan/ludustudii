//go:build unit

package validator

import (
	"errors"
	"fmt"
	"testing"
)

func TestNewFieldError(t *testing.T) {
	t.Parallel()

	err := errors.New("message")
	got := NewFieldError("field", "code", err)
	if got.Field != "field" || got.Code != "code" || got.Err != err { //nolint:errorlint // The constructor must retain the exact error, not a wrapper.
		t.Errorf("field error: got %+v, want field/code/%v", got, err)
	}
}

func TestFieldError_Error(t *testing.T) {
	t.Parallel()

	fe := NewFieldError("field", "code", errors.New("message"))
	if got := fe.Error(); got != "message" {
		t.Errorf("error: got %q, want %q", got, "message")
	}
}

func TestFieldError_Unwrap(t *testing.T) {
	t.Parallel()

	fe := NewFieldError("field", CodeRequired, fmt.Errorf("%q: %w", "field", ErrRequired))
	if !errors.Is(fe, ErrRequired) {
		t.Errorf("errors.Is(fe, ErrRequired): got false, want true")
	}
	joined := errors.Join(errors.New("other"), fe)
	if !errors.Is(joined, ErrRequired) {
		t.Errorf("errors.Is(joined, ErrRequired): got false, want true")
	}
	if errors.Is(fe, ErrMaxLength) {
		t.Errorf("errors.Is(fe, ErrMaxLength): got true, want false")
	}
}

func TestFieldErrors(t *testing.T) {
	t.Parallel()

	a := NewFieldError("a", CodeRequired, ErrRequired)
	b := NewFieldError("b", CodeMaxLength, ErrMaxLength)
	c := NewFieldError("c", CodeOutOfRange, ErrOutOfRange)
	unrelated := errors.New("unrelated")
	outer := NewFieldError("outer", CodeInvalidFormat, fmt.Errorf("cause: %w", a))

	for _, tt := range []struct {
		name string
		err  error
		want []*FieldError
	}{
		{name: "nil"},
		{name: "not a field error", err: unrelated},
		{name: "field error", err: a, want: []*FieldError{a}},
		{name: "wrapped", err: fmt.Errorf("outer: %w", fmt.Errorf("inner: %w", a)), want: []*FieldError{a}},
		{name: "joined, others skipped", err: errors.Join(a, unrelated, b), want: []*FieldError{a, b}},
		{
			name: "nested joins, depth first",
			err:  errors.Join(errors.Join(a, fmt.Errorf("context: %w", errors.Join(b, unrelated))), c),
			want: []*FieldError{a, b, c},
		},
		{name: "several wrapped", err: fmt.Errorf("%w; %w", c, errors.Join(a, b)), want: []*FieldError{c, a, b}},
		{name: "a field error's cause isn't searched", err: outer, want: []*FieldError{outer}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := FieldErrors(tt.err)
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("[%d]: got %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}
