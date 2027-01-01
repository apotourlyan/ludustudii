package validator

import (
	"fmt"
	"maps"
	"slices"

	"github.com/apotourlyan/ludustudii/internal/kit/check"
)

// Bounds limit how many entries a list or a map has. A zero field means no
// limit: Min 0 accepts an empty collection, a nil one too, and Max 0 any
// number of entries.
type Bounds struct {
	Min, Max int
}

// count checks that n entries are within b. It reports CodeMinLength below
// Min and CodeMaxLength above Max, as for a string too short or too long.
func (b Bounds) count(field string, n int) error {
	if err := check.MinCount(b.Min)(n); err != nil {
		return toFieldError(field, CodeMinLength, err)
	}
	if b.Max > 0 {
		return toFieldError(field, CodeMaxLength, check.MaxCount(b.Max)(n))
	}
	return nil
}

// Slice returns a rule that checks that s has as many entries as b allows,
// and then each item with the rule check returns for it, in index order,
// naming item i field[i], such as "reports[2]". A nil check checks the
// count only.
//
// The count comes first, and when it is out of range it is the only error:
// check isn't called, so a long list can't cause a check per item. check is
// called for an item only when the rule reaches it, after every result of
// the item before, and never once the consumer stops.
func Slice[T any](field string, s []T, b Bounds, check func(field string, item T) Rule) Rule {
	return func(yield func(error) bool) {
		if err := b.count(field, len(s)); err != nil || check == nil {
			yield(err)
			return
		}
		if !yield(nil) {
			return
		}
		for i, item := range s {
			for err := range check(fmt.Sprintf("%s[%d]", field, i), item) {
				if !yield(err) {
					return
				}
			}
		}
	}
}

// Map returns a rule that checks m as Slice checks a list, like the spec's
// minProperties and maxProperties for the count, and its keys in sorted
// order, so the errors come in the same order every time. For each key k,
// key(field, k), a plain check, comes first; a key that fails is reported
// on field itself and its value isn't checked, so a failing key never
// appears in a field's path. Only the first key that fails is reported:
// its error doesn't name the key, so the next would repeat it. Otherwise
// the rule that check(field+"."+k, value) returns checks the value, naming
// it such as "params.id". Either function may be nil.
//
// Neither function is called when the count is out of range. Each is
// called for a key only when the rule reaches it, after every result of
// the key before, and never once the consumer stops.
func Map[V any](field string, m map[string]V, b Bounds,
	key func(field, key string) error, check func(field string, val V) Rule,
) Rule {
	return func(yield func(error) bool) {
		if err := b.count(field, len(m)); err != nil || (key == nil && check == nil) {
			yield(err)
			return
		}
		if !yield(nil) {
			return
		}
		keyFailed := false
		for _, k := range slices.Sorted(maps.Keys(m)) {
			if key != nil {
				if err := key(field, k); err != nil {
					if !keyFailed {
						keyFailed = true
						if !yield(err) {
							return
						}
					}
					continue
				}
				if !yield(nil) {
					return
				}
			}
			if check == nil {
				continue
			}
			for err := range check(field+"."+k, m[k]) {
				if !yield(err) {
					return
				}
			}
		}
	}
}

// Pointer returns a rule that checks the value p points to, as PointerOrNil
// does, and reports CodeRequired when p is nil, an absent required value. For a
// plain value, check is FieldOf of the value's check.
func Pointer[T any](field string, p *T, check func(field string, v T) Rule) Rule {
	return func(yield func(error) bool) {
		if err := requiredPointer(field, p); err != nil {
			yield(err)
			return
		}
		PointerOrNil(field, p, check)(yield)
	}
}

// requiredPointer checks that p is not nil.
func requiredPointer[T any](field string, p *T) error {
	return toFieldError(field, CodeRequired, check.RequiredPointer(p))
}

// PointerOrNil returns a rule that checks the object p points to with the
// rule check returns for it, passing field through, and nothing when p is
// nil, an absent optional object. check is called only when the rule's
// first result is pulled and p isn't nil.
func PointerOrNil[T any](field string, p *T, check func(field string, v T) Rule) Rule {
	return func(yield func(error) bool) {
		if p == nil {
			return
		}
		for err := range check(field, *p) {
			if !yield(err) {
				return
			}
		}
	}
}
