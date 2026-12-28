package validator

import (
	"fmt"

	"github.com/apotourlyan/ludustudii/internal/kit/check"
)

// Sentinel errors wrapped by FieldError, one per check: kit/check's own.
var (
	ErrInvalidUUID7      = check.ErrInvalidUUID7
	ErrInvalidUUID       = check.ErrInvalidUUID
	ErrNotAllowed        = check.ErrNotAllowed
	ErrUntrimmed         = check.ErrUntrimmed
	ErrNormalized        = check.ErrNormalized
	ErrRequired          = check.ErrRequired
	ErrMaxLength         = check.ErrMaxLength
	ErrMinLength         = check.ErrMinLength
	ErrOutOfRange        = check.ErrOutOfRange
	ErrNotLowercase      = check.ErrNotLowercase
	ErrInvalidEmail      = check.ErrInvalidEmail
	ErrInvalidCharacters = check.ErrInvalidCharacters
)

// FieldError reports a failed check on one input field. Field and Code are
// sent to the client; Err is for logs and errors.Is.
type FieldError struct {
	Field string `json:"field"`
	Code  string `json:"code"`
	Err   error  `json:"-"`
}

// NewFieldError returns a FieldError for field with the given code and cause.
func NewFieldError(field, code string, err error) *FieldError {
	return &FieldError{
		Field: field,
		Code:  code,
		Err:   err,
	}
}

// toFieldError returns err, the result of a check of field's value, as a
// *FieldError with code that names the field, or nil when the check passed.
func toFieldError(field, code string, err error) error {
	if err == nil {
		return nil
	}
	return NewFieldError(field, code, fmt.Errorf("%q: %w", field, err))
}

// Error returns the message of the wrapped error.
func (fe *FieldError) Error() string {
	return fe.Err.Error()
}

// Unwrap exposes the underlying sentinel (ErrRequired, ErrMaxLength, ...) so
// errors.Is works on a *FieldError and on joined errors that contain one.
func (fe *FieldError) Unwrap() error { return fe.Err }

// FieldErrors returns every *FieldError in err's tree, in depth-first
// order. Errors of other types are skipped; a *FieldError's own cause isn't
// searched.
func FieldErrors(err error) []*FieldError {
	var errs []*FieldError
	var collect func(error)
	collect = func(err error) {
		if fe, ok := err.(*FieldError); ok { //nolint:errorlint // Match this node only; recursion visits every error-tree branch.
			errs = append(errs, fe)
			return
		}
		switch w := err.(type) { //nolint:errorlint // Inspect this node's unwrap method; errors.As would search descendants again.
		case interface{ Unwrap() []error }:
			for _, e := range w.Unwrap() {
				collect(e)
			}
		case interface{ Unwrap() error }:
			collect(w.Unwrap())
		}
	}
	collect(err)
	return errs
}
