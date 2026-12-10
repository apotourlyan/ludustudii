package validator

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

// Bounds limit a list or a map and the checking of its entries. A zero
// field means no limit: Min 0 accepts an empty collection, Max 0 any number
// of entries, and MaxErrors 0 checks every entry and returns every failure.
type Bounds struct {
	// Min and Max are the fewest and the most entries.
	Min, Max int
	// MaxErrors is the most field errors, as FieldErrors counts them, found
	// before checking stops.
	MaxErrors int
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

// full reports whether errs has reached MaxErrors.
func (b Bounds) full(errs []*FieldError) bool {
	return b.MaxErrors > 0 && len(errs) >= b.MaxErrors
}

// join returns at most MaxErrors of errs, the first ones, joined; nil when
// there are none.
func (b Bounds) join(errs []*FieldError) error {
	if b.MaxErrors > 0 && len(errs) > b.MaxErrors {
		errs = errs[:b.MaxErrors]
	}
	joined := make([]error, len(errs))
	for i, fe := range errs {
		joined[i] = fe
	}
	return errors.Join(joined...)
}

// Items checks that items has as many entries as b allows, and then checks
// each with check, in index order, naming item i field[i], such as
// "reports[2]". A nil check checks the count only.
//
// The count comes first, and when it is out of range it is the only
// failure: no item is checked. Checking then stops after the item whose
// failures reach b.MaxErrors, and at most that many are returned. Both keep
// a small request from causing unbounded checking or a huge response, such
// as a body of thousands of empty items each failing several checks.
//
// It returns the *FieldErrors that check returned, as FieldErrors finds
// them, joined; nil when there are none. Errors of other types are dropped,
// so check should return only field errors, as every check here does.
func Items[T any](field string, items []T, b Bounds, check func(field string, item T) error) error {
	if err := b.count(field, len(items)); err != nil {
		return err
	}
	if check == nil {
		return nil
	}
	var errs []*FieldError
	for i, item := range items {
		errs = append(errs, FieldErrors(check(fmt.Sprintf("%s[%d]", field, i), item))...)
		if b.full(errs) {
			break
		}
	}
	return b.join(errs)
}

// Properties checks m as Items checks a list, its keys in sorted order so
// the failures come in the same order every time, like the spec's
// minProperties and maxProperties for the count. For each key k, key(field,
// k) checks the key first; a key that fails is reported on field itself and
// its value isn't checked, so a failing key never appears in a field name.
// Otherwise check(field+"."+k, value) checks the value, naming it such as
// "params.id". Either function may be nil.
//
// The count comes first and stops checking when out of range, and checking
// stops after the key whose failures reach b.MaxErrors, for the reasons
// Items gives.
func Properties[V any](field string, m map[string]V, b Bounds,
	key func(field, key string) error, check func(field string, val V) error,
) error {
	if err := b.count(field, len(m)); err != nil {
		return err
	}
	if key == nil && check == nil {
		return nil
	}
	var errs []*FieldError
	for _, k := range slices.Sorted(maps.Keys(m)) {
		var found []*FieldError
		if key != nil {
			found = FieldErrors(key(field, k))
		}
		if len(found) == 0 && check != nil {
			found = FieldErrors(check(field+"."+k, m[k]))
		}
		errs = append(errs, found...)
		if b.full(errs) {
			break
		}
	}
	return b.join(errs)
}
