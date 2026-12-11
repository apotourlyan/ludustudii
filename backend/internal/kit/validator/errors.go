package validator

import "errors"

// Sentinel errors wrapped by FieldError, one per check.
var (
	ErrInvalidUUID7      = errors.New("is invalid uuid v7")
	ErrInvalidUUID       = errors.New("is not a canonical uuid")
	ErrNotAllowed        = errors.New("is not an allowed value")
	ErrUntrimmed         = errors.New("contains leading or trailing whitespace")
	ErrNormalized        = errors.New("is not normalized")
	ErrRequired          = errors.New("is required")
	ErrMaxLength         = errors.New("exceeds maximum length")
	ErrMinLength         = errors.New("is below minimum length")
	ErrOutOfRange        = errors.New("is out of range")
	ErrNotLowercase      = errors.New("is not lowercase")
	ErrInvalidEmail      = errors.New("is not a valid email address")
	ErrInvalidCharacters = errors.New("contains characters that are not allowed")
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
