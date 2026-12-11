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

// Items returns a rule that checks that items has as many entries as b
// allows, and then each item with the rule check returns for it, in index
// order, naming item i field[i], such as "reports[2]". A nil check checks
// the count only.
//
// The count comes first, and when it is out of range it is the only error:
// no item is checked, so a long list can't cause a check per item. Once the
// limit is reached, check isn't called for any further item.
func Items[T any](field string, items []T, b Bounds, check func(field string, item T) Rule) Rule {
	return func(c *collector) {
		if err := b.count(field, len(items)); err != nil {
			c.add(err)
			return
		}
		if check == nil {
			return
		}
		for i, item := range items {
			if c.full() {
				return
			}
			check(fmt.Sprintf("%s[%d]", field, i), item)(c)
		}
	}
}

// Properties returns a rule that checks m as Items checks a list, like the
// spec's minProperties and maxProperties for the count, and its keys in
// sorted order, so the errors come in the same order every time. For each
// key k, key(field, k), a plain check, comes first; a key that fails is
// added on field itself and its value isn't checked, so a failing key never
// appears in a field's path. Only the first key that fails is added: its
// error doesn't name the key, so the next would repeat it. Otherwise the
// rule that check(field+"."+k, value) returns checks the value, naming it
// such as "params.id". Either function may be nil. Once the limit is
// reached, neither is called for any further key.
func Properties[V any](field string, m map[string]V, b Bounds,
	key func(field, key string) error, check func(field string, val V) Rule,
) Rule {
	return func(c *collector) {
		if err := b.count(field, len(m)); err != nil {
			c.add(err)
			return
		}
		if key == nil && check == nil {
			return
		}
		keyFailed := false
		for _, k := range slices.Sorted(maps.Keys(m)) {
			if c.full() {
				return
			}
			if key != nil {
				if err := key(field, k); err != nil {
					if !keyFailed {
						c.add(err)
						keyFailed = true
					}
					continue
				}
			}
			if check != nil {
				check(field+"."+k, m[k])(c)
			}
		}
	}
}

// NilOrPointer returns a rule that checks the value v points to with the
// rule check returns for it, passing field through. It checks nothing, and
// doesn't call check, when v is nil, an absent optional object, or once the
// limit is reached.
func NilOrPointer[T any](field string, v *T, check func(field string, v T) Rule) Rule {
	return func(c *collector) {
		if v == nil || c.full() {
			return
		}
		check(field, *v)(c)
	}
}
