//go:build unit

package validator

import (
	"errors"
	"strings"
	"testing"
)

// fields returns each *FieldError in err as "field: code", in order.
func fields(err error) []string {
	var got []string
	for _, fe := range FieldErrors(err) {
		got = append(got, fe.Field+": "+fe.Code)
	}
	return got
}

func assertFields(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, ", ") != strings.Join(want, ", ") {
		t.Errorf("field errors: got %q, want %q", got, want)
	}
}

// recorder records the fields its checks are called with.
type recorder struct{ calls []string }

// fail returns a check that records each call and fails it with n field
// errors, named field#1, field#2 and so on.
func fail[T any](r *recorder, n int) func(field string, _ T) error {
	return func(field string, _ T) error {
		r.calls = append(r.calls, field)
		errs := make([]error, n)
		for i := range errs {
			errs[i] = NewFieldError(field+"#"+string(rune('1'+i)), CodeRequired, ErrRequired)
		}
		return errors.Join(errs...)
	}
}

// list returns n items.
func list(n int) []int { return make([]int, n) }

// props returns a map with n keys, k0 to k<n-1>.
func props(n int) map[string]int {
	m := make(map[string]int, n)
	for i := range n {
		m["k"+string(rune('0'+i))] = i
	}
	return m
}

// checked returns how many of n entries a count check failing with code, or
// passing when code is empty, leaves to be checked: none when it fails.
func checked(n int, code string) int {
	if code != "" {
		return 0
	}
	return n
}

// The count is checked against each bound, and when it is out of range it
// is the only failure: no item is checked.
func TestItems_Count(t *testing.T) {
	t.Parallel()

	b := Bounds{Min: 2, Max: 3}
	for _, tt := range []struct {
		name     string
		n        int
		code     string
		sentinel error
	}{
		{"below min", 1, CodeMinLength, ErrMinLength},
		{"none", 0, CodeMinLength, ErrMinLength},
		{"at min", 2, "", nil},
		{"at max", 3, "", nil},
		{"above max", 4, CodeMaxLength, ErrMaxLength},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var r recorder
			err := Items("field", list(tt.n), b, fail[int](&r, 0))
			assertCheck(t, err, tt.code, tt.sentinel)
			if want := checked(tt.n, tt.code); len(r.calls) != want {
				t.Errorf("checked %d items, want %d", len(r.calls), want)
			}
		})
	}
}

// Zero bounds accept any count and check every item, returning every
// failure, in index order.
func TestItems_NoLimits(t *testing.T) {
	t.Parallel()

	var r recorder
	if err := Items("items", list(0), Bounds{}, fail[int](&r, 1)); err != nil {
		t.Errorf("no items: got %v, want nil", err)
	}
	err := Items("items", list(12), Bounds{}, fail[int](&r, 2))
	if got := len(FieldErrors(err)); got != 24 {
		t.Errorf("field errors: got %d, want all 24", got)
	}
	if len(r.calls) != 12 || r.calls[0] != "items[0]" || r.calls[11] != "items[11]" {
		t.Errorf("checked %q, want items[0] to items[11] in order", r.calls)
	}
}

// Checking stops after the item whose failures reach MaxErrors, and exactly
// MaxErrors are returned, the first ones in index order.
func TestItems_MaxErrors(t *testing.T) {
	t.Parallel()

	var r recorder
	err := Items("items", list(6), Bounds{MaxErrors: 5}, fail[int](&r, 2))
	assertFields(t, fields(err), []string{
		"items[0]#1: required", "items[0]#2: required",
		"items[1]#1: required", "items[1]#2: required",
		"items[2]#1: required",
	})
	assertFields(t, r.calls, []string{"items[0]", "items[1]", "items[2]"})

	// Items that pass count nothing towards the cap.
	r = recorder{}
	check := func(field string, i int) error {
		r.calls = append(r.calls, field)
		if i%2 == 0 {
			return nil
		}
		return NewFieldError(field, CodeRequired, ErrRequired)
	}
	err = Items("items", []int{0, 1, 2, 3, 4, 5}, Bounds{MaxErrors: 2}, check)
	assertFields(t, fields(err), []string{"items[1]: required", "items[3]: required"})
	if len(r.calls) != 4 {
		t.Errorf("checked %q, want items[0] to items[3]", r.calls)
	}
}

func TestItems_NilWhenAllPass(t *testing.T) {
	t.Parallel()

	var r recorder
	if err := Items("items", list(3), Bounds{Max: 3, MaxErrors: 1}, fail[int](&r, 0)); err != nil {
		t.Errorf("got %v, want nil", err)
	}
}

// A nil check checks the count only.
func TestItems_NilCheck(t *testing.T) {
	t.Parallel()

	if err := Items[int]("field", list(2), Bounds{Max: 2}, nil); err != nil {
		t.Errorf("in range: got %v, want nil", err)
	}
	assertCheck(t, Items[int]("field", list(3), Bounds{Max: 2}, nil), CodeMaxLength, ErrMaxLength)
}

// The count is checked against each bound, and when it is out of range it
// is the only failure: no key or value is checked.
func TestProperties_Count(t *testing.T) {
	t.Parallel()

	b := Bounds{Min: 2, Max: 3}
	for _, tt := range []struct {
		name     string
		n        int
		code     string
		sentinel error
	}{
		{"below min", 1, CodeMinLength, ErrMinLength},
		{"none", 0, CodeMinLength, ErrMinLength},
		{"at min", 2, "", nil},
		{"at max", 3, "", nil},
		{"above max", 4, CodeMaxLength, ErrMaxLength},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var keys, values recorder
			key := func(_, k string) error { keys.calls = append(keys.calls, k); return nil }
			err := Properties("field", props(tt.n), b, key, fail[int](&values, 0))
			assertCheck(t, err, tt.code, tt.sentinel)
			want := checked(tt.n, tt.code)
			if len(keys.calls) != want || len(values.calls) != want {
				t.Errorf("checked %d keys and %d values, want %d of each", len(keys.calls), len(values.calls), want)
			}
		})
	}
}

// Keys come in sorted order, whatever the map's iteration order, with no
// limits checking every value and returning every failure.
func TestProperties_KeyOrder(t *testing.T) {
	t.Parallel()

	m := map[string]int{"id": 1, "b": 2, "a": 3, "Z": 4}
	for range 20 {
		var r recorder
		err := Properties("params", m, Bounds{}, nil, fail[int](&r, 1))
		assertFields(t, r.calls, []string{"params.Z", "params.a", "params.b", "params.id"})
		assertFields(t, fields(err), []string{
			"params.Z#1: required", "params.a#1: required", "params.b#1: required", "params.id#1: required",
		})
	}
}

// An invalid key is reported on the field itself and its value isn't
// checked; the other keys' values are.
func TestProperties_InvalidKey(t *testing.T) {
	t.Parallel()

	var values recorder
	key := func(field, k string) error {
		if strings.Contains(k, ".") {
			return NewFieldError(field, CodeInvalidFormat, ErrNotAllowed)
		}
		return nil
	}
	m := map[string]int{"a": 1, "b.c": 2, "d": 3}
	err := Properties("params", m, Bounds{}, key, fail[int](&values, 1))
	assertFields(t, fields(err), []string{"params.a#1: required", "params: invalid_format", "params.d#1: required"})
	assertFields(t, values.calls, []string{"params.a", "params.d"})
}

// Checking stops after the key whose failures reach MaxErrors, invalid keys
// included, and exactly MaxErrors are returned, in key order.
func TestProperties_MaxErrors(t *testing.T) {
	t.Parallel()

	var values recorder
	key := func(field, k string) error {
		if k == "k1" {
			return NewFieldError(field, CodeInvalidFormat, ErrNotAllowed)
		}
		return nil
	}
	err := Properties("params", props(6), Bounds{MaxErrors: 4}, key, fail[int](&values, 2))
	assertFields(t, fields(err), []string{
		"params.k0#1: required", "params.k0#2: required",
		"params: invalid_format",
		"params.k2#1: required",
	})
	assertFields(t, values.calls, []string{"params.k0", "params.k2"})
}

// Either function may be nil: a nil key accepts every key, a nil check
// every value, and with both nil only the count is checked.
func TestProperties_NilFunctions(t *testing.T) {
	t.Parallel()

	var values recorder
	err := Properties("params", props(2), Bounds{}, nil, fail[int](&values, 1))
	assertFields(t, fields(err), []string{"params.k0#1: required", "params.k1#1: required"})

	rejectAll := func(field, _ string) error { return NewFieldError(field, CodeInvalidFormat, ErrNotAllowed) }
	err = Properties[int]("params", props(2), Bounds{}, rejectAll, nil)
	assertFields(t, fields(err), []string{"params: invalid_format", "params: invalid_format"})

	if err := Properties[int]("field", props(2), Bounds{Max: 2}, nil, nil); err != nil {
		t.Errorf("both nil, in range: got %v, want nil", err)
	}
	assertCheck(t, Properties[int]("field", props(3), Bounds{Max: 2}, nil, nil), CodeMaxLength, ErrMaxLength)
}
