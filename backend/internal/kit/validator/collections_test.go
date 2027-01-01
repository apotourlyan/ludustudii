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

// fail returns a check function that records each call and returns a rule
// of n checks that fail, on field#1, field#2 and so on.
func fail[T any](r *recorder, n int) func(field string, _ T) Rule {
	return func(field string, _ T) Rule {
		r.calls = append(r.calls, field)
		rules := make([]Rule, n)
		for i := range n {
			rules[i] = Field(field+"#"+string(rune('1'+i)), 0, func(f string, _ int) error { return fe(f) })
		}
		return All(rules...)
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
// is the only error: checkFn isn't called for any item.
func TestSlice_Count(t *testing.T) {
	t.Parallel()

	for _, tt := range countCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var r recorder
			err := Validate(Slice("field", list(tt.n), Bounds{Min: 2, Max: 3}, fail[int](&r, 0)))
			assertCheck(t, err, tt.code, tt.sentinel)
			if want := checked(tt.n, tt.code); len(r.calls) != want {
				t.Errorf("checked %d items, want %d", len(r.calls), want)
			}
		})
	}
}

// Zero bounds accept any count, a nil slice too, and check every item in
// index order, naming each by its index.
func TestSlice_NoBounds(t *testing.T) {
	t.Parallel()

	var r recorder
	if err := Validate(Slice[int]("items", nil, Bounds{}, fail[int](&r, 1))); err != nil {
		t.Errorf("nil: got %v, want nil", err)
	}
	err := Validate(Slice("items", list(3), Bounds{}, fail[int](&r, 1)))
	assertFields(t, r.calls, []string{"items[0]", "items[1]", "items[2]"})
	assertFields(t, fields(err), []string{"items[0]#1: required", "items[1]#1: required", "items[2]#1: required"})
}

// checkFn is called for an item only when the rule reaches it, and for none
// once the consumer stops: not for the next item, nor for a nested list's
// next item, nor for a later list.
func TestSlice_StopsWhenConsumerStops(t *testing.T) {
	t.Parallel()

	var r recorder
	rule := Slice("items", list(3), Bounds{}, fail[int](&r, 1))
	if len(r.calls) != 0 {
		t.Fatalf("called for %q before a pull, want nothing", r.calls)
	}
	assertFields(t, fields(firstError(rule)), []string{"items[0]#1: required"})
	assertFields(t, r.calls, []string{"items[0]"})

	var nested, more recorder
	err := validate(3,
		Slice("items", list(3), Bounds{}, func(field string, _ int) Rule {
			nested.calls = append(nested.calls, field)
			return All(
				Field(field+".a", 0, returning(fe(field+".a"))),
				Slice(field+".sub", list(3), Bounds{}, fail[int](&nested, 1)),
			)
		}),
		Slice("more", list(2), Bounds{}, fail[int](&more, 1)),
	)
	assertFields(t, nested.calls, []string{"items[0]", "items[0].sub[0]", "items[0].sub[1]"})
	assertFields(t, fields(err), []string{
		"items[0].a: required", "items[0].sub[0]#1: required", "items[0].sub[1]#1: required",
	})
	if len(more.calls) != 0 {
		t.Errorf("checked %q once full, want nothing", more.calls)
	}
}

// A nil checkFn checks the count only.
func TestSlice_NilCheck(t *testing.T) {
	t.Parallel()

	if err := Validate(Slice[int]("field", list(2), Bounds{Max: 2}, nil)); err != nil {
		t.Errorf("in range: got %v, want nil", err)
	}
	err := Validate(Slice[int]("field", list(3), Bounds{Max: 2}, nil))
	assertCheck(t, err, CodeMaxLength, ErrMaxLength)
}

// The count is checked against each bound, and when it is out of range it
// is the only error: no key or value is checked.
func TestMap_Count(t *testing.T) {
	t.Parallel()

	for _, tt := range countCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var keys, values recorder
			err := Validate(
				Map("field", props(tt.n), Bounds{Min: 2, Max: 3}, passing[string](&keys), fail[int](&values, 0)))
			assertCheck(t, err, tt.code, tt.sentinel)
			want := checked(tt.n, tt.code)
			if len(keys.calls) != want || len(values.calls) != want {
				t.Errorf("checked %d keys and %d values, want %d of each", len(keys.calls), len(values.calls), want)
			}
		})
	}
}

// Keys come in sorted order, whatever the map's iteration order, each key
// checked before its value. A nil map is an empty one.
func TestMap_Order(t *testing.T) {
	t.Parallel()

	m := map[string]int{"id": 1, "b": 2, "a": 3, "Z": 4}
	for range 20 {
		var r recorder
		key := func(_, k string) error { r.calls = append(r.calls, "key "+k); return nil }
		err := Validate(Map("params", m, Bounds{}, key, fail[int](&r, 1)))
		assertFields(t, r.calls, []string{
			"key Z", "params.Z", "key a", "params.a", "key b", "params.b", "key id", "params.id",
		})
		assertFields(t, fields(err), []string{
			"params.Z#1: required", "params.a#1: required", "params.b#1: required", "params.id#1: required",
		})
	}
	if err := Validate(Map[int]("params", nil, Bounds{}, nil, nil)); err != nil {
		t.Errorf("nil: got %v, want nil", err)
	}
}

// A key that fails is reported on the field itself, only the first one, and
// no failing key's value is checked; the other keys' values are.
func TestMap_InvalidKey(t *testing.T) {
	t.Parallel()

	var values recorder
	key := func(field, k string) error {
		if strings.Contains(k, ".") {
			return NewFieldError(field, CodeInvalidFormat, ErrNotAllowed)
		}
		return nil
	}
	err := Validate(
		Map("params", map[string]int{"a": 1, "b.c": 2, "d": 3, "e.f": 4, "g": 5}, Bounds{}, key, fail[int](&values, 1)))
	assertFields(t, fields(err), []string{
		"params.a#1: required", "params: invalid_format", "params.d#1: required", "params.g#1: required",
	})
	assertFields(t, values.calls, []string{"params.a", "params.d", "params.g"})
}

// Neither function is called for a key before the rule reaches it, nor
// once the consumer stops, whether it stops at a value or at a key.
func TestMap_StopsWhenConsumerStops(t *testing.T) {
	t.Parallel()

	var r recorder
	key := func(_, k string) error { r.calls = append(r.calls, "key "+k); return nil }
	rule := Map("params", props(3), Bounds{}, key, fail[int](&r, 2))
	if len(r.calls) != 0 {
		t.Fatalf("called for %q before a pull, want nothing", r.calls)
	}
	assertFields(t, fields(firstError(rule)), []string{"params.k0#1: required"})
	assertFields(t, r.calls, []string{"key k0", "params.k0"})

	r.calls = nil
	err := validate(3, Map("params", props(4), Bounds{}, key, fail[int](&r, 2)))
	assertFields(t, r.calls, []string{"key k0", "params.k0", "key k1", "params.k1"})
	assertFields(t, fields(err), []string{
		"params.k0#1: required", "params.k0#2: required", "params.k1#1: required",
	})

	var values recorder
	rejectAll := func(field, k string) error {
		values.calls = append(values.calls, "key "+k)
		return NewFieldError(field, CodeInvalidFormat, ErrNotAllowed)
	}
	assertFields(t, fields(firstError(Map("params", props(3), Bounds{}, rejectAll, fail[int](&values, 1)))),
		[]string{"params: invalid_format"})
	assertFields(t, values.calls, []string{"key k0"})
}

// Either function may be nil: a nil key accepts every key, a nil checkFn
// every value, and with both nil only the count is checked.
func TestMap_NilFunctions(t *testing.T) {
	t.Parallel()

	var values recorder
	err := Validate(Map("params", props(2), Bounds{}, nil, fail[int](&values, 1)))
	assertFields(t, fields(err), []string{"params.k0#1: required", "params.k1#1: required"})

	rejectAll := func(field, _ string) error { return NewFieldError(field, CodeInvalidFormat, ErrNotAllowed) }
	err = Validate(Map[int]("params", props(2), Bounds{}, rejectAll, nil))
	assertFields(t, fields(err), []string{"params: invalid_format"})

	if err := Validate(Map[int]("field", props(2), Bounds{Max: 2}, nil, nil)); err != nil {
		t.Errorf("both nil, in range: got %v, want nil", err)
	}
	err = Validate(Map[int]("field", props(3), Bounds{Max: 2}, nil, nil))
	assertCheck(t, err, CodeMaxLength, ErrMaxLength)
}

func TestPointer(t *testing.T) {
	t.Parallel()

	t.Run("nil is required, and isn't checked", func(t *testing.T) {
		t.Parallel()
		var r recorder
		err := Validate(Pointer[int]("field", nil, fail[int](&r, 1)))
		assertFields(t, fields(err), []string{"field: required"})
		if len(r.calls) != 0 {
			t.Errorf("checked %q, want nothing", r.calls)
		}
	})
	t.Run("stops when the consumer stops", func(t *testing.T) {
		t.Parallel()
		var r recorder
		v := 1
		rule := Pointer("field", &v, func(field string, _ int) Rule {
			return All(Field(field+".a", 0, failing[int](&r)), Field(field+".b", 0, failing[int](&r)))
		})
		assertFields(t, fields(firstError(rule)), []string{"field.a: required"})
		assertFields(t, r.calls, []string{"field.a"})
	})
	t.Run("passes field and value through", func(t *testing.T) {
		t.Parallel()
		v := 0
		gotField, gotVal := "", -1
		err := Validate(Pointer("field", &v, FieldOf(func(field string, val int) error {
			gotField, gotVal = field, val
			return nil
		})))
		if err != nil {
			t.Errorf("got %v, want nil", err)
		}
		if gotField != "field" || gotVal != 0 {
			t.Errorf("check got %q, %d; want field, 0", gotField, gotVal)
		}
	})
}

func TestPointerOrNil(t *testing.T) {
	t.Parallel()

	t.Run("nil checks nothing", func(t *testing.T) {
		t.Parallel()
		var r recorder
		if err := validate(1, PointerOrNil[int]("field", nil, fail[int](&r, 1))); err != nil {
			t.Errorf("got %v, want nil", err)
		}
		if len(r.calls) != 0 {
			t.Errorf("checked %q, want nothing", r.calls)
		}
	})
	t.Run("stops when the consumer stops", func(t *testing.T) {
		t.Parallel()
		var r recorder
		v := 1
		rule := PointerOrNil("field", &v, func(field string, _ int) Rule {
			return All(Field(field+".a", 0, failing[int](&r)), Field(field+".b", 0, failing[int](&r)))
		})
		assertFields(t, fields(firstError(rule)), []string{"field.a: required"})
		assertFields(t, r.calls, []string{"field.a"})
	})
	t.Run("not called once full", func(t *testing.T) {
		t.Parallel()
		var r recorder
		v := 1
		err := validate(1, Field("first", 0, returning(fe("first"))), PointerOrNil("field", &v, fail[int](&r, 1)))
		assertFields(t, fields(err), []string{"first: required"})
		if len(r.calls) != 0 {
			t.Errorf("called for %q once full, want never", r.calls)
		}
	})
	t.Run("passes field and value through", func(t *testing.T) {
		t.Parallel()
		v := 42
		var gotField string
		var gotVal int
		err := Validate(PointerOrNil("field", &v, func(field string, val int) Rule {
			gotField, gotVal = field, val
			return Field(field, val, returning(fe(field)))
		}))
		if gotField != "field" || gotVal != 42 {
			t.Errorf("check got %q, %d; want field, 42", gotField, gotVal)
		}
		assertFields(t, fields(err), []string{"field: required"})
	})
}
