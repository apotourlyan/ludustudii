//go:build unit

package validator

import (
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
		t.Errorf("got %q, want %q", got, want)
	}
}

// recorder records what its checks are called with, in order.
type recorder struct{ calls []string }

// fail returns a check function that records each call and returns a rule
// adding n field errors, named field#1, field#2 and so on.
func fail[T any](r *recorder, n int) func(field string, _ T) Rule {
	return func(field string, _ T) Rule {
		r.calls = append(r.calls, field)
		errs := make([]error, n)
		for i := range n {
			errs[i] = fe(field + "#" + string(rune('1'+i)))
		}
		return Checks(errs...)
	}
}

// filled is a rule that reaches a limit of 1.
var filled = Checks(fe("first"))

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

// countCases are counts below, at and above Bounds{Min: 2, Max: 3}, with
// the error each reports.
var countCases = []struct {
	name     string
	n        int
	code     string
	sentinel error
}{
	{"none", 0, CodeMinLength, ErrMinLength},
	{"below min", 1, CodeMinLength, ErrMinLength},
	{"at min", 2, "", nil},
	{"at max", 3, "", nil},
	{"above max", 4, CodeMaxLength, ErrMaxLength},
}

// checked returns how many of n entries are checked after a count check
// that fails with code, or passes when code is empty: none when it fails.
func checked(n int, code string) int {
	if code != "" {
		return 0
	}
	return n
}

// The count is checked against each bound, and when it is out of range it
// is the only error: no item is checked.
func TestItems_Count(t *testing.T) {
	t.Parallel()

	for _, tt := range countCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var r recorder
			err := Validate(DefaultMaxErrors, Items("field", list(tt.n), Bounds{Min: 2, Max: 3}, fail[int](&r, 0)))
			assertCheck(t, err, tt.code, tt.sentinel)
			if want := checked(tt.n, tt.code); len(r.calls) != want {
				t.Errorf("checked %d items, want %d", len(r.calls), want)
			}
		})
	}
}

// Zero bounds accept any count and check every item in index order, naming
// each by its index.
func TestItems_NoBounds(t *testing.T) {
	t.Parallel()

	var r recorder
	if err := Validate(DefaultMaxErrors, Items("items", list(0), Bounds{}, fail[int](&r, 1))); err != nil {
		t.Errorf("no items: got %v, want nil", err)
	}
	err := Validate(DefaultMaxErrors, Items("items", list(3), Bounds{}, fail[int](&r, 1)))
	assertFields(t, r.calls, []string{"items[0]", "items[1]", "items[2]"})
	assertFields(t, fields(err), []string{"items[0]#1: required", "items[1]#1: required", "items[2]#1: required"})
}

// No item is checked once the limit is reached, nested ones included: an
// item's own errors reach it, and its nested list stops there. Nor is a
// later list's.
func TestItems_StopsWhenFull(t *testing.T) {
	t.Parallel()

	var r, more recorder
	err := Validate(3,
		Items("items", list(3), Bounds{}, func(field string, _ int) Rule {
			r.calls = append(r.calls, field)
			return All(
				Checks(fe(field+".a")),
				Items(field+".sub", list(3), Bounds{}, fail[int](&r, 1)),
			)
		}),
		Items("more", list(2), Bounds{}, fail[int](&more, 1)),
	)
	assertFields(t, r.calls, []string{"items[0]", "items[0].sub[0]", "items[0].sub[1]"})
	assertFields(t, fields(err), []string{
		"items[0].a: required", "items[0].sub[0]#1: required", "items[0].sub[1]#1: required",
	})
	if len(more.calls) != 0 {
		t.Errorf("checked %q once full, want nothing", more.calls)
	}
}

// Once the limit is reached, an item's check function is never called.
func TestItems_NotCalledWhenFull(t *testing.T) {
	t.Parallel()

	var r recorder
	_ = Validate(1, filled, Items("items", list(3), Bounds{}, fail[int](&r, 1)))
	_ = Validate(1, Items("items", list(3), Bounds{}, fail[int](&r, 1)))
	if len(r.calls) != 1 {
		t.Errorf("called %d times (%q), want once", len(r.calls), r.calls)
	}
}

// A nil check checks the count only.
func TestItems_NilCheck(t *testing.T) {
	t.Parallel()

	if err := Validate(DefaultMaxErrors, Items[int]("field", list(2), Bounds{Max: 2}, nil)); err != nil {
		t.Errorf("in range: got %v, want nil", err)
	}
	err := Validate(DefaultMaxErrors, Items[int]("field", list(3), Bounds{Max: 2}, nil))
	assertCheck(t, err, CodeMaxLength, ErrMaxLength)
}

// The count is checked against each bound, and when it is out of range it
// is the only error: no key or value is checked.
func TestProperties_Count(t *testing.T) {
	t.Parallel()

	for _, tt := range countCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var keys, values recorder
			key := func(_, k string) error { keys.calls = append(keys.calls, k); return nil }
			err := Validate(DefaultMaxErrors,
				Properties("field", props(tt.n), Bounds{Min: 2, Max: 3}, key, fail[int](&values, 0)))
			assertCheck(t, err, tt.code, tt.sentinel)
			want := checked(tt.n, tt.code)
			if len(keys.calls) != want || len(values.calls) != want {
				t.Errorf("checked %d keys and %d values, want %d of each", len(keys.calls), len(values.calls), want)
			}
		})
	}
}

// Keys come in sorted order, whatever the map's iteration order, each key
// checked before its value.
func TestProperties_Order(t *testing.T) {
	t.Parallel()

	m := map[string]int{"id": 1, "b": 2, "a": 3, "Z": 4}
	for range 20 {
		var r recorder
		key := func(_, k string) error { r.calls = append(r.calls, "key "+k); return nil }
		err := Validate(DefaultMaxErrors, Properties("params", m, Bounds{}, key, fail[int](&r, 1)))
		assertFields(t, r.calls, []string{
			"key Z", "params.Z", "key a", "params.a", "key b", "params.b", "key id", "params.id",
		})
		assertFields(t, fields(err), []string{
			"params.Z#1: required", "params.a#1: required", "params.b#1: required", "params.id#1: required",
		})
	}
}

// A key that fails is reported on the field itself, only the first one, and
// no failing key's value is checked; the other keys' values are.
func TestProperties_InvalidKey(t *testing.T) {
	t.Parallel()

	var values recorder
	key := func(field, k string) error {
		if strings.Contains(k, ".") {
			return NewFieldError(field, CodeInvalidFormat, ErrNotAllowed)
		}
		return nil
	}
	err := Validate(DefaultMaxErrors,
		Properties("params", map[string]int{"a": 1, "b.c": 2, "d": 3, "e.f": 4, "g": 5}, Bounds{}, key, fail[int](&values, 1)))
	assertFields(t, fields(err), []string{
		"params.a#1: required", "params: invalid_format", "params.d#1: required", "params.g#1: required",
	})
	assertFields(t, values.calls, []string{"params.a", "params.d", "params.g"})
}

// No key or value is checked once the limit is reached.
func TestProperties_StopsWhenFull(t *testing.T) {
	t.Parallel()

	var r recorder
	key := func(_, k string) error { r.calls = append(r.calls, "key "+k); return nil }
	err := Validate(3, Properties("params", props(4), Bounds{}, key, fail[int](&r, 2)))
	assertFields(t, r.calls, []string{"key k0", "params.k0", "key k1", "params.k1"})
	assertFields(t, fields(err), []string{
		"params.k0#1: required", "params.k0#2: required", "params.k1#1: required",
	})
}

// Once the limit is reached, neither the key check nor a value's check
// function is ever called.
func TestProperties_NotCalledWhenFull(t *testing.T) {
	t.Parallel()

	var r recorder
	key := func(_, k string) error { r.calls = append(r.calls, "key "+k); return nil }
	_ = Validate(1, filled, Properties("params", props(3), Bounds{}, key, fail[int](&r, 1)))
	_ = Validate(1, Properties("params", props(3), Bounds{}, key, fail[int](&r, 1)))
	assertFields(t, r.calls, []string{"key k0", "params.k0"})
}

// Either function may be nil: a nil key accepts every key, a nil check
// every value, and with both nil only the count is checked.
func TestProperties_NilFunctions(t *testing.T) {
	t.Parallel()

	var values recorder
	err := Validate(DefaultMaxErrors, Properties("params", props(2), Bounds{}, nil, fail[int](&values, 1)))
	assertFields(t, fields(err), []string{"params.k0#1: required", "params.k1#1: required"})

	rejectAll := func(field, _ string) error { return NewFieldError(field, CodeInvalidFormat, ErrNotAllowed) }
	err = Validate(DefaultMaxErrors, Properties[int]("params", props(2), Bounds{}, rejectAll, nil))
	assertFields(t, fields(err), []string{"params: invalid_format"})

	if err := Validate(DefaultMaxErrors, Properties[int]("field", props(2), Bounds{Max: 2}, nil, nil)); err != nil {
		t.Errorf("both nil, in range: got %v, want nil", err)
	}
	err = Validate(DefaultMaxErrors, Properties[int]("field", props(3), Bounds{Max: 2}, nil, nil))
	assertCheck(t, err, CodeMaxLength, ErrMaxLength)
}

func TestNilOrPointer(t *testing.T) {
	t.Parallel()

	t.Run("nil checks nothing", func(t *testing.T) {
		t.Parallel()
		var r recorder
		if err := Validate(1, NilOrPointer[int]("field", nil, fail[int](&r, 1))); err != nil {
			t.Errorf("got %v, want nil", err)
		}
		if len(r.calls) != 0 {
			t.Errorf("checked %q, want nothing", r.calls)
		}
	})
	t.Run("full never calls check", func(t *testing.T) {
		t.Parallel()
		var r recorder
		v := 1
		err := Validate(1, filled, NilOrPointer("field", &v, fail[int](&r, 1)))
		assertFields(t, fields(err), []string{"first: required"})
		_ = Validate(1, NilOrPointer("field", &v, fail[int](&r, 1)))
		if len(r.calls) != 1 {
			t.Errorf("called %d times (%q), want once", len(r.calls), r.calls)
		}
	})
	t.Run("passes field and value through", func(t *testing.T) {
		t.Parallel()
		v := 42
		var gotField string
		var gotVal int
		err := Validate(DefaultMaxErrors, NilOrPointer("field", &v, func(field string, val int) Rule {
			gotField, gotVal = field, val
			return Checks(fe(field))
		}))
		if gotField != "field" || gotVal != 42 {
			t.Errorf("check got %q, %d; want field, 42", gotField, gotVal)
		}
		assertFields(t, fields(err), []string{"field: required"})
	})
}
