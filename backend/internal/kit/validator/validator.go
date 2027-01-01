// Package validator provides field-level checks for request input and the
// combinators that build a request's validation from them. A plain check
// runs one of kit/check's on the field's value, and returns nil or a
// *FieldError that names the field, carries a Code for the client and wraps
// one of the Err sentinels. Satisfies is the exception: it runs a rule of
// the caller's and wraps the caller's error.
//
// A request's validation is a list of rules that Validate runs, keeping at
// most a limit of field errors (ADR 0058). A Rule is a sequence of checks
// that run only when Validate pulls them, so none runs past the limit
// (ADR 0059). Field binds a check to a value. Slice, Map, Pointer and
// PointerOrNil check lists, maps, and required and optional values behind a
// pointer, with the rules their check functions return. FieldOf makes such a
// function of a check for plain values, and All runs rules in order. OrNil
// and OrEmpty make a check accept an absent value. A service's rule for each
// kind of value lives in its domain, built from these checks.
package validator

import (
	"fmt"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/check"
)

// Machine-readable codes sent in FieldError.Code.
const (
	CodeInvalidUUID7      = "invalid_uuid7"
	CodeRequired          = "required"
	CodeMaxLength         = "max_length"
	CodeMinLength         = "min_length"
	CodeUntrimmed         = "untrimmed"
	CodeNormalized        = "not_normalized"
	CodeOutOfRange        = "out_of_range"
	CodeInvalidInteger    = "invalid_integer"
	CodeInvalidFormat     = "invalid_format"
	CodeInvalidCharacters = "invalid_characters"
)

// UUID7 checks that val is a UUID version 7 (RFC 9562 variant) in canonical
// form, as UUID checks it.
func UUID7(field, val string) error {
	return toFieldError(field, CodeInvalidUUID7, check.UUID7(val))
}

// UUID checks that val is a UUID of any version in canonical form:
// lowercase and hyphenated, without braces or a urn:uuid: prefix.
func UUID(field, val string) error {
	return toFieldError(field, CodeInvalidFormat, check.UUID(val))
}

// OneOf checks that val is one of allowed.
func OneOf[T comparable](field string, val T, allowed []T) error {
	return toFieldError(field, CodeInvalidFormat, check.OneOf(allowed)(val))
}

// Satisfies checks val with valid, a rule of the caller's, and reports code
// for field, wrapping err, when valid(val) is false.
func Satisfies[T any](field string, val T, valid func(T) bool, code string, err error) error {
	if !valid(val) {
		return NewFieldError(field, code, fmt.Errorf("%q: %w", field, err))
	}
	return nil
}

// Trimmed checks that val has no leading or trailing white space.
func Trimmed(field, val string) error {
	return toFieldError(field, CodeUntrimmed, check.Trimmed(val))
}

// Normalized checks that val is in Unicode NFC.
func Normalized(field, val string) error {
	return toFieldError(field, CodeNormalized, check.Normalized(val))
}

// Lowercase checks that val has no uppercase letters, as strings.ToLower
// leaves it. It reports CodeNormalized: like Normalized, it fails only for
// input the sanitizer would have changed.
func Lowercase(field, val string) error {
	return toFieldError(field, CodeNormalized, check.Lowercase(val))
}

// Required checks that val is not empty.
func Required(field, val string) error {
	return toFieldError(field, CodeRequired, check.Required(val))
}

// RequiredTime checks that t is not the zero time, which is how an absent
// or null timestamp binds.
func RequiredTime(field string, t time.Time) error {
	return toFieldError(field, CodeRequired, check.RequiredTime(t))
}

// First runs checks on val, the value of field, in order, and returns the
// first failure, or nil when every check passes. It suits a field that
// reports only its first failure, such as a value that must be present and
// short. A check runs only when every check before it passed, so a costly
// one, such as Email, can follow the cheap ones that rule out input it
// shouldn't see. A check that takes a parameter passes as its factory, such
// as MaxLengthOf.
func First[T any](field string, val T, checks ...func(field string, val T) error) error {
	for _, checkFn := range checks {
		if err := checkFn(field, val); err != nil {
			return err
		}
	}
	return nil
}

// MaxLength checks that val has at most max characters, counted in runes.
func MaxLength(field, val string, max int) error {
	return toFieldError(field, CodeMaxLength, check.MaxLength(max)(val))
}

// MaxLengthOf returns MaxLength with max fixed, a check First and Field
// can run.
func MaxLengthOf(max int) func(field, val string) error {
	return func(field, val string) error {
		return MaxLength(field, val, max)
	}
}

// SatisfiesOf returns Satisfies with valid, code and err fixed, a check
// First and Field can run.
func SatisfiesOf[T any](valid func(T) bool, code string, err error) func(field string, val T) error {
	return func(field string, val T) error {
		return Satisfies(field, val, valid, code, err)
	}
}

// MinLength checks that val has at least min characters, counted in runes.
func MinLength(field, val string, min int) error {
	return toFieldError(field, CodeMinLength, check.MinLength(min)(val))
}

// MinLengthOf returns MinLength with min fixed, a check First and Field
// can run.
func MinLengthOf(min int) func(field, val string) error {
	return func(field, val string) error {
		return MinLength(field, val, min)
	}
}

// IntRange checks that min <= val <= max.
func IntRange(field string, val, min, max int) error {
	return toFieldError(field, CodeOutOfRange, check.Between(min, max)(val))
}

// Email checks that val is an email address in the syntax of RFC 5322, as
// net/mail parses it, and nothing else: a display name, angle brackets, a
// comment or quotes that the parser drops make it invalid. It checks syntax
// only, not that the domain is a host name or receives mail.
func Email(field, val string) error {
	return toFieldError(field, CodeInvalidFormat, check.Email(val))
}

// NoControlCharacters checks that val has no control characters (Unicode
// category Cc) and no U+FFFD, which stands in for invalid UTF-8.
func NoControlCharacters(field, val string) error {
	return toFieldError(field, CodeInvalidCharacters, check.NoControlCharacters(val))
}
