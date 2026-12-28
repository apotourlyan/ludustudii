package check

import "fmt"

// Value runs checks on val in order, up to the first that fails, and
// returns that failure prefixed with name, which says which value it is, or
// nil when every check passes. A constructor joins the results for its
// parameters with errors.Join, to report every invalid one at once.
func Value[T any](name string, val T, checks ...func(T) error) error {
	for _, check := range checks {
		if err := check(val); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}
