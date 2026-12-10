package validator

import (
	"fmt"
	"maps"
	"slices"
)

// Bounds limit how many entries a list or a map has. A zero field means no
// limit: Min 0 accepts an empty collection, and Max 0 any number of
// entries.
type Bounds struct {
	Min, Max int
}

// count checks that n entries are within b. It reports CodeMinLength below
// Min and CodeMaxLength above Max, as for a string too short or too long.
func (b Bounds) count(field string, n int) error {
	if b.Min > 0 && n < b.Min {
		return NewFieldError(field, CodeMinLength,
			fmt.Errorf("%q %d/%d: %w", field, n, b.Min, ErrMinLength))
	}
	if b.Max > 0 && n > b.Max {
		return NewFieldError(field, CodeMaxLength,
			fmt.Errorf("%q %d/%d: %w", field, n, b.Max, ErrMaxLength))
	}
	return nil
}

// Items checks that items has as many entries as b allows, and then checks
// each with check, in index order, naming item i field[i], such as
// "reports[2]". A nil check checks the count only.
//
// The count comes first, and when it is out of range it is the only error:
// no item is checked, so a long list can't cause a check per item. Before
// each item, Items stops once c is full (see Collector).
func Items[T any](c *Collector, field string, items []T, b Bounds, check func(c *Collector, field string, item T)) {
	if err := b.count(field, len(items)); err != nil {
		c.Add(err)
		return
	}
	if check == nil {
		return
	}
	for i, item := range items {
		if c.Full() {
			return
		}
		check(c, fmt.Sprintf("%s[%d]", field, i), item)
	}
}

// Properties checks m as Items checks a list, like the spec's minProperties
// and maxProperties for the count, and its keys in sorted order, so the
// errors come in the same order every time. For each key k, key(field, k),
// a plain check, comes first; a key that fails is added on field itself
// and its value isn't checked, so a failing key never appears in a field's
// path. Otherwise check(c, field+"."+k, value) checks the value, naming it
// such as "params.id". Either function may be nil. Before each key,
// Properties stops once c is full.
func Properties[V any](c *Collector, field string, m map[string]V, b Bounds,
	key func(field, key string) error, check func(c *Collector, field string, val V),
) {
	if err := b.count(field, len(m)); err != nil {
		c.Add(err)
		return
	}
	if key == nil && check == nil {
		return
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if c.Full() {
			return
		}
		if key != nil {
			if err := key(field, k); err != nil {
				c.Add(err)
				continue
			}
		}
		if check != nil {
			check(c, field+"."+k, m[k])
		}
	}
}

// NilOrPointer checks the value v points to with check, passing field
// through. It checks nothing when v is nil, an absent optional object, or
// when c is full.
func NilOrPointer[T any](c *Collector, field string, v *T, check func(c *Collector, field string, v T)) {
	if v == nil || c.Full() {
		return
	}
	check(c, field, *v)
}
