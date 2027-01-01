//go:build unit

package validator

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// fe returns a field error for field.
func fe(field string) *FieldError {
	return NewFieldError(field, CodeRequired, fmt.Errorf("%q: %w", field, ErrRequired))
}

// recorder records what its checks are called with, in order.
type recorder struct{ calls []string }

// failing returns a check that records each call by its field and fails.
func failing[T any](r *recorder) func(field string, _ T) error {
	return func(field string, _ T) error {
		r.calls = append(r.calls, field)
		return fe(field)
	}
}

// passing returns a check that records each call by its field and passes.
func passing[T any](r *recorder) func(field string, _ T) error {
	return func(field string, _ T) error {
		r.calls = append(r.calls, field)
		return nil
	}
}

// returning returns a check that returns err, whatever its input.
func returning(err error) func(string, int) error {
	return func(string, int) error { return err }
}

// firstError pulls rule's results until the first that failed and returns
// it, so the rule's consumer stops there; nil when none failed.
func firstError(rule Rule) error {
	for err := range rule {
		if err != nil {
			return err
		}
	}
	return nil
}

// Validate keeps field errors in the order its rules find them until it
// holds its limit, here set through validate, a check's several errors
// counting one by one, and then pulls nothing more: no check after that
// runs.
func TestValidate_Limit(t *testing.T) {
	t.Parallel()

	var r recorder
	err := validate(3,
		Field("a", 0, failing[int](&r)),
		Field("ok", 0, passing[int](&r)),
		Field("bc", 0, func(field string, _ int) error {
			r.calls = append(r.calls, field)
			return errors.Join(fe("b"), fmt.Errorf("wrapped: %w", fe("c")), fe("dropped"))
		}),
		Field("d", 0, failing[int](&r)),
	)
	assertFields(t, fields(err), []string{"a: required", "b: required", "c: required"})
	assertFields(t, r.calls, []string{"a", "ok", "bc"})
}

// The check that brings Validate to its limit is the last to run, within
// an object as across objects and lists.
func TestValidate_NoCheckAfterTheLimit(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		rules func(r *recorder) []Rule
		want  []string
	}{
		{
			name: "one object",
			rules: func(r *recorder) []Rule {
				return []Rule{All(
					Field("a", 0, passing[int](r)),
					Field("b", 0, failing[int](r)),
					Field("c", 0, failing[int](r)),
					Field("d", 0, failing[int](r)),
				)}
			},
			want: []string{"a", "b", "c"},
		},
		{
			name: "a list's items",
			rules: func(r *recorder) []Rule {
				return []Rule{
					Field("a", 0, failing[int](r)),
					Slice("items", list(3), Bounds{}, func(field string, _ int) Rule {
						return All(Field(field+".x", 0, passing[int](r)), Field(field+".y", 0, failing[int](r)))
					}),
					Field("b", 0, failing[int](r)),
				}
			},
			want: []string{"a", "items[0].x", "items[0].y"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var r recorder
			err := validate(2, tc.rules(&r)...)
			if got := len(FieldErrors(err)); got != 2 {
				t.Errorf("errors: got %d, want 2", got)
			}
			assertFields(t, r.calls, tc.want)
		})
	}
}

// Validate keeps DefaultMaxErrors field errors, and the check after the
// one that reaches them doesn't run.
func TestValidate_DefaultMaxErrors(t *testing.T) {
	t.Parallel()

	var r recorder
	rules := make([]Rule, DefaultMaxErrors+1)
	for i := range rules {
		rules[i] = Field(fmt.Sprintf("f%d", i), 0, failing[int](&r))
	}
	err := Validate(rules...)
	if got := len(FieldErrors(err)); got != DefaultMaxErrors {
		t.Errorf("errors: got %d, want %d", got, DefaultMaxErrors)
	}
	if len(r.calls) != DefaultMaxErrors {
		t.Errorf("checks run: got %d, want %d", len(r.calls), DefaultMaxErrors)
	}
}

// Validate returns nil when every check passed, and when it has no rules.
func TestValidate_Empty(t *testing.T) {
	t.Parallel()

	if err := validate(1, Field("a", 0, returning(nil)), Field("b", 0, returning(nil))); err != nil {
		t.Errorf("no field errors: got %v, want nil", err)
	}
	if err := Validate(); err != nil {
		t.Errorf("no rules: got %v, want nil", err)
	}
}

// Validate joins the field errors, so errors.Is finds their sentinels.
func TestValidate_Joins(t *testing.T) {
	t.Parallel()

	err := Validate(Field("a", "", Required), Field("b", "long", MaxLengthOf(1)))
	if !errors.Is(err, ErrRequired) || !errors.Is(err, ErrMaxLength) {
		t.Errorf("got %v, want both sentinels", err)
	}
}

// validate, which sets the limit in tests, refuses one below 1.
func TestValidate_PanicsBelowOne(t *testing.T) {
	t.Parallel()

	for _, limit := range []int{0, -1} {
		func() {
			defer func() {
				want := fmt.Sprintf("validator.validate: limit %d is below 1", limit)
				if got := recover(); got != want {
					t.Errorf("limit %d: panic %v, want %q", limit, got, want)
				}
			}()
			_ = validate(limit)
		}()
	}
}

// A check that returns an error holding no *FieldError panics, whether a
// field's check or a map's key check, rather than pass what it refused.
func TestValidate_PanicsOnAPlainError(t *testing.T) {
	t.Parallel()

	plain := errors.New("not a field error")
	for name, rule := range map[string]Rule{
		"check":   All(Field("a", 0, returning(fe("a"))), Field("b", 0, returning(plain))),
		"wrapped": Field("a", 0, returning(fmt.Errorf("wrapped: %w", plain))),
		"key": Map[int]("params", map[string]int{"a": 1}, Bounds{},
			func(string, string) error { return plain }, nil),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				got := fmt.Sprint(recover())
				if !strings.Contains(got, "holds no *FieldError") || !strings.Contains(got, plain.Error()) {
					t.Errorf("panic: got %q, want one naming the plain error", got)
				}
			}()
			_ = Validate(rule)
		})
	}
}

// Field runs its check only when its result is pulled, with its field and
// value, and yields the check's result, nil included.
func TestField(t *testing.T) {
	t.Parallel()

	var gotField string
	var gotVal, calls int
	rule := Field("field", 42, func(field string, val int) error {
		calls++
		gotField, gotVal = field, val
		return fe(field)
	})
	if calls != 0 {
		t.Fatalf("check ran %d times before a pull, want none", calls)
	}
	var results []error
	for err := range rule {
		results = append(results, err)
	}
	if calls != 1 || gotField != "field" || gotVal != 42 {
		t.Errorf("check: %d calls with %q, %d; want one with field, 42", calls, gotField, gotVal)
	}
	assertFields(t, fields(errors.Join(results...)), []string{"field: required"})

	results = nil
	for err := range Field("field", 0, returning(nil)) {
		results = append(results, err)
	}
	if len(results) != 1 || results[0] != nil {
		t.Errorf("passing check: got %v, want one nil result", results)
	}
}

// FieldOf's function builds a rule that runs check once, with its field
// and value, only when its result is pulled.
func TestFieldOf(t *testing.T) {
	t.Parallel()

	var gotField string
	var gotVal, calls int
	rule := FieldOf(func(field string, val int) error {
		calls++
		gotField, gotVal = field, val
		return fe(field)
	})("field", 42)
	if calls != 0 {
		t.Fatalf("check ran %d times before a pull, want none", calls)
	}
	var results []error
	for err := range rule {
		results = append(results, err)
	}
	if calls != 1 || gotField != "field" || gotVal != 42 {
		t.Errorf("check: %d calls with %q, %d; want one with field, 42", calls, gotField, gotVal)
	}
	assertFields(t, fields(errors.Join(results...)), []string{"field: required"})
}

// A Slice of plain values checks each item with FieldOf's rule, reporting
// every item that fails by its index.
func TestFieldOf_Slice(t *testing.T) {
	t.Parallel()

	err := Validate(
		Slice("tags", []string{"a", "long", "b", "longer"}, Bounds{}, FieldOf(MaxLengthOf(1))))
	assertFields(t, fields(err), []string{"tags[1]: max_length", "tags[3]: max_length"})
}

// All runs its rules in order, nested ones too, and stops when its
// consumer stops.
func TestAll(t *testing.T) {
	t.Parallel()

	var r recorder
	rule := All(
		Field("a", 0, passing[int](&r)),
		All(Field("b", 0, failing[int](&r)), Field("c", 0, failing[int](&r))),
		Field("d", 0, failing[int](&r)),
	)
	err := Validate(rule)
	assertFields(t, r.calls, []string{"a", "b", "c", "d"})
	assertFields(t, fields(err), []string{"b: required", "c: required", "d: required"})

	r.calls = nil
	assertFields(t, fields(firstError(rule)), []string{"b: required"})
	assertFields(t, r.calls, []string{"a", "b"})
}

// OrNil accepts a nil pointer without calling checkFn, and checks the value
// any other points to.
func TestOrNil(t *testing.T) {
	t.Parallel()

	var r recorder
	check := OrNil(failing[int](&r))
	if err := check("field", nil); err != nil {
		t.Errorf("nil: got %v, want nil", err)
	}
	if len(r.calls) != 0 {
		t.Errorf("nil: check called for %q, want never", r.calls)
	}

	val := 0
	var got *int
	err := OrNil(func(field string, v int) error { got = &v; return IntRange(field, v, 1, 2) })("field", &val)
	assertCheck(t, err, CodeOutOfRange, ErrOutOfRange)
	if got == nil || *got != 0 {
		t.Errorf("check got %v, want the value 0", got)
	}
}

// OrEmpty accepts an empty string without calling checkFn, and checks any
// other.
func TestOrEmpty(t *testing.T) {
	t.Parallel()

	var r recorder
	check := OrEmpty(failing[string](&r))
	if err := check("field", ""); err != nil {
		t.Errorf("empty: got %v, want nil", err)
	}
	if len(r.calls) != 0 {
		t.Errorf("empty: check called for %q, want never", r.calls)
	}
	assertCheck(t, OrEmpty(UUID7)("field", " "), CodeInvalidUUID7, ErrInvalidUUID7)
	assertCheck(t, OrEmpty(UUID7)("field", "01a1730e-199d-7f9f-b59d-3bcd6f84066c"), "", ErrInvalidUUID7)
}
