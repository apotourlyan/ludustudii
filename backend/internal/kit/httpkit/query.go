package httpkit

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/apotourlyan/ludustudii/internal/kit/validator"
)

// BindQueryInt parses the named query parameter as a canonical base-10 int.
// Missing or empty values use defaultValue. Malformed or overflowing values
// return a 400 validation_error with an invalid_integer field error, retaining
// the cause. Range validation is left to callers.
func BindQueryInt(r *http.Request, name string, defaultValue int) (int, error) {
	n, err := BindQueryIntOptional(r, name)
	if err != nil {
		return 0, err
	}
	if n == nil {
		return defaultValue, nil
	}
	return *n, nil
}

// BindQueryIntOptional parses the named query parameter as BindQueryInt does,
// but returns nil for a missing or empty value, so that the caller's validation
// can tell it from one that was given, and decide whether it's required.
func BindQueryIntOptional(r *http.Request, name string) (*int, error) {
	val := r.URL.Query().Get(name)
	if val == "" {
		return nil, nil //nolint:nilnil // Nil means the request has no value.
	}
	n, err := strconv.Atoi(val)
	if err == nil && strconv.Itoa(n) != val {
		err = fmt.Errorf("not canonical: %q", val)
	}
	if err != nil {
		return nil, Validation(validator.NewFieldError(name, validator.CodeInvalidInteger,
			fmt.Errorf("query parameter %q: %w", name, err)))
	}
	return &n, nil
}
