package check

import "errors"

// Sentinel errors, one per kind of failure, which a check's error is or
// wraps.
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

// rangeError is a range check's error. It says which values are in range
// rather than ErrOutOfRange's text, and still is ErrOutOfRange to errors.Is.
type rangeError struct {
	msg string
}

func (e *rangeError) Error() string { return e.msg }

func (e *rangeError) Unwrap() error { return ErrOutOfRange }
