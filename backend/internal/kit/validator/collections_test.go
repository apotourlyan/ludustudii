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

// fail returns a check that records each call and adds n field errors,
// named field#1, field#2 and so on.
func fail[T any](r *recorder, n int) func(c *Collector, field string, _ T) {
	return func(c *Collector, field string, _ T) {
		r.calls = append(r.calls, field)
		for i := range n {
			c.Add(fe(field + "#" + string(rune('1'+i))))
		}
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
// is the only error: no item is checked.
func TestItems_Count(t *testing.T) {
	t.Parallel()

	for _, tt := range countCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var r recorder
			c := NewCollector(DefaultMaxErrors)
			Items(c, "field", list(tt.n), Bounds{Min: 2, Max: 3}, fail[int](&r, 0))
			assertCheck(t, c.Err(), tt.code, tt.sentinel)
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
	c := NewCollector(DefaultMaxErrors)
	Items(c, "items", list(0), Bounds{}, fail[int](&r, 1))
	if err := c.Err(); err != nil {
		t.Errorf("no items: got %v, want nil", err)
	}
	Items(c, "items", list(3), Bounds{}, fail[int](&r, 1))
	assertFields(t, r.calls, []string{"items[0]", "items[1]", "items[2]"})
	assertFields(t, fields(c.Err()), []string{"items[0]#1: required", "items[1]#1: required", "items[2]#1: required"})
}

// No item is checked once the collector is full, nested ones included: an
// item's own errors fill it, and its nested list stops there.
func TestItems_StopsWhenFull(t *testing.T) {
	t.Parallel()

	var r recorder
	c := NewCollector(3)
	Items(c, "items", list(3), Bounds{}, func(c *Collector, field string, _ int) {
		r.calls = append(r.calls, field)
		c.Add(fe(field + ".a"))
		Items(c, field+".sub", list(3), Bounds{}, fail[int](&r, 1))
	})
	assertFields(t, r.calls, []string{"items[0]", "items[0].sub[0]", "items[0].sub[1]"})
	assertFields(t, fields(c.Err()), []string{
		"items[0].a: required", "items[0].sub[0]#1: required", "items[0].sub[1]#1: required",
	})

	// A full collector checks no item at all, but its count still runs.
	r = recorder{}
	Items(c, "more", list(2), Bounds{}, fail[int](&r, 1))
	if len(r.calls) != 0 {
		t.Errorf("checked %q once full, want nothing", r.calls)
	}
}

// A nil check checks the count only.
func TestItems_NilCheck(t *testing.T) {
	t.Parallel()

	c := NewCollector(DefaultMaxErrors)
	Items[int](c, "field", list(2), Bounds{Max: 2}, nil)
	if err := c.Err(); err != nil {
		t.Errorf("in range: got %v, want nil", err)
	}
	Items[int](c, "field", list(3), Bounds{Max: 2}, nil)
	assertCheck(t, c.Err(), CodeMaxLength, ErrMaxLength)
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
			c := NewCollector(DefaultMaxErrors)
			Properties(c, "field", props(tt.n), Bounds{Min: 2, Max: 3}, key, fail[int](&values, 0))
			assertCheck(t, c.Err(), tt.code, tt.sentinel)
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
		c := NewCollector(DefaultMaxErrors)
		Properties(c, "params", m, Bounds{}, key, fail[int](&r, 1))
		assertFields(t, r.calls, []string{
			"key Z", "params.Z", "key a", "params.a", "key b", "params.b", "key id", "params.id",
		})
		assertFields(t, fields(c.Err()), []string{
			"params.Z#1: required", "params.a#1: required", "params.b#1: required", "params.id#1: required",
		})
	}
}

// A key that fails is reported on the field itself and its value isn't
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
	c := NewCollector(DefaultMaxErrors)
	Properties(c, "params", map[string]int{"a": 1, "b.c": 2, "d": 3}, Bounds{}, key, fail[int](&values, 1))
	assertFields(t, fields(c.Err()), []string{"params.a#1: required", "params: invalid_format", "params.d#1: required"})
	assertFields(t, values.calls, []string{"params.a", "params.d"})
}

// No key or value is checked once the collector is full.
func TestProperties_StopsWhenFull(t *testing.T) {
	t.Parallel()

	var r recorder
	key := func(_, k string) error { r.calls = append(r.calls, "key "+k); return nil }
	c := NewCollector(3)
	Properties(c, "params", props(4), Bounds{}, key, fail[int](&r, 2))
	assertFields(t, r.calls, []string{"key k0", "params.k0", "key k1", "params.k1"})
	assertFields(t, fields(c.Err()), []string{
		"params.k0#1: required", "params.k0#2: required", "params.k1#1: required",
	})
}

// Either function may be nil: a nil key accepts every key, a nil check
// every value, and with both nil only the count is checked.
func TestProperties_NilFunctions(t *testing.T) {
	t.Parallel()

	var values recorder
	c := NewCollector(DefaultMaxErrors)
	Properties(c, "params", props(2), Bounds{}, nil, fail[int](&values, 1))
	assertFields(t, fields(c.Err()), []string{"params.k0#1: required", "params.k1#1: required"})

	rejectAll := func(field, _ string) error { return NewFieldError(field, CodeInvalidFormat, ErrNotAllowed) }
	c = NewCollector(DefaultMaxErrors)
	Properties[int](c, "params", props(2), Bounds{}, rejectAll, nil)
	assertFields(t, fields(c.Err()), []string{"params: invalid_format", "params: invalid_format"})

	c = NewCollector(DefaultMaxErrors)
	Properties[int](c, "field", props(2), Bounds{Max: 2}, nil, nil)
	if err := c.Err(); err != nil {
		t.Errorf("both nil, in range: got %v, want nil", err)
	}
	Properties[int](c, "field", props(3), Bounds{Max: 2}, nil, nil)
	assertCheck(t, c.Err(), CodeMaxLength, ErrMaxLength)
}

func TestNilOrPointer(t *testing.T) {
	t.Parallel()

	t.Run("nil checks nothing", func(t *testing.T) {
		t.Parallel()
		var r recorder
		NilOrPointer[int](NewCollector(1), "field", nil, fail[int](&r, 1))
		if len(r.calls) != 0 {
			t.Errorf("checked %q, want nothing", r.calls)
		}
	})
	t.Run("full checks nothing", func(t *testing.T) {
		t.Parallel()
		var r recorder
		c := NewCollector(1)
		c.Add(fe("first"))
		v := 1
		NilOrPointer(c, "field", &v, fail[int](&r, 1))
		if len(r.calls) != 0 {
			t.Errorf("checked %q, want nothing", r.calls)
		}
	})
	t.Run("passes field and value through", func(t *testing.T) {
		t.Parallel()
		v := 42
		var gotField string
		var gotVal int
		c := NewCollector(DefaultMaxErrors)
		NilOrPointer(c, "field", &v, func(c *Collector, field string, val int) {
			gotField, gotVal = field, val
			c.Add(fe(field))
		})
		if gotField != "field" || gotVal != 42 {
			t.Errorf("check got %q, %d; want field, 42", gotField, gotVal)
		}
		assertFields(t, fields(c.Err()), []string{"field: required"})
	})
}
