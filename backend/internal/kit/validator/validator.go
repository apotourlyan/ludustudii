// Package validator provides field-level checks for request input. A plain
// check returns nil or a *FieldError that names the field, carries a Code
// for the client and wraps one of the Err sentinels.
//
// A request's validation is a list of rules that Validate runs, keeping at
// most a limit of field errors (ADR 0058). Checks turns plain checks'
// results into a rule, All runs rules in order, and Items, Properties and
// NilOrPointer check lists, maps and optional objects with the rules their
// check functions return. Once the limit is reached, no further rule runs
// and no check function is called.
package validator

import (
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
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

// EmptyOrUUID7 accepts an empty string or a UUID7 in canonical form.
func EmptyOrUUID7(field, val string) error {
	if val == "" {
		return nil
	}
	return UUID7(field, val)
}

// UUID7 checks that val is a UUID version 7 (RFC 9562 variant) in canonical
// form, as UUID checks it.
func UUID7(field, val string) error {
	id, ok := canonicalUUID(val)
	if !ok || id.Version() != 7 || id.Variant() != uuid.RFC4122 {
		return NewFieldError(field, CodeInvalidUUID7,
			fmt.Errorf("%q: %w", field, ErrInvalidUUID7))
	}
	return nil
}

// UUID checks that val is a UUID of any version in canonical form:
// lowercase and hyphenated, without braces or a urn:uuid: prefix.
func UUID(field, val string) error {
	if _, ok := canonicalUUID(val); !ok {
		return NewFieldError(field, CodeInvalidFormat,
			fmt.Errorf("%q: %w", field, ErrInvalidUUID))
	}
	return nil
}

// canonicalUUID parses val and reports whether it is a UUID in canonical
// form, which is how the parsed UUID prints.
func canonicalUUID(val string) (uuid.UUID, bool) {
	id, err := uuid.Parse(val)
	return id, err == nil && id.String() == val
}

// OneOf checks that val is one of allowed.
func OneOf[T comparable](field string, val T, allowed []T) error {
	if !slices.Contains(allowed, val) {
		return NewFieldError(field, CodeInvalidFormat,
			fmt.Errorf("%q: %w", field, ErrNotAllowed))
	}
	return nil
}

// NilOrOneOf accepts a nil val, an absent optional value, and checks the
// value any other val points to as OneOf does, so an empty string, which
// binding can't tell from an absent one, is told apart.
func NilOrOneOf[T comparable](field string, val *T, allowed []T) error {
	if val == nil {
		return nil
	}
	return OneOf(field, *val, allowed)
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
	if val != strings.TrimSpace(val) {
		return NewFieldError(field, CodeUntrimmed,
			fmt.Errorf("%q: %w", field, ErrUntrimmed))
	}
	return nil
}

// Normalized checks that val is in Unicode NFC.
func Normalized(field, val string) error {
	if val != norm.NFC.String(val) {
		return NewFieldError(field, CodeNormalized,
			fmt.Errorf("%q: %w", field, ErrNormalized))
	}
	return nil
}

// Lowercase checks that val has no uppercase letters, as strings.ToLower
// leaves it. It reports CodeNormalized: like Normalized, it fails only for
// input the sanitizer would have changed.
func Lowercase(field, val string) error {
	if val != strings.ToLower(val) {
		return NewFieldError(field, CodeNormalized,
			fmt.Errorf("%q: %w", field, ErrNotLowercase))
	}
	return nil
}

// Required checks that val is not empty.
func Required(field, val string) error {
	if val == "" {
		return NewFieldError(field, CodeRequired,
			fmt.Errorf("%q: %w", field, ErrRequired))
	}
	return nil
}

// EmptyOrSatisfies accepts an empty val without calling valid, and checks
// any other val as Satisfies does.
func EmptyOrSatisfies(field, val string, valid func(string) bool, code string, err error) error {
	if val == "" {
		return nil
	}
	return Satisfies(field, val, valid, code, err)
}

// RequiredTime checks that t is not the zero time, which is how an absent
// or null timestamp binds.
func RequiredTime(field string, t time.Time) error {
	if t.IsZero() {
		return NewFieldError(field, CodeRequired,
			fmt.Errorf("%q: %w", field, ErrRequired))
	}
	return nil
}

// First runs checks on val, the value of field, in order, and returns the
// first failure, or nil when every check passes. It suits a field that
// reports only its first failure, such as a value that must be present and
// short. A check runs only when every check before it passed, so a costly
// one, such as Email, can follow the cheap ones that rule out input it
// shouldn't see. A check that takes a parameter passes as its factory, such
// as MaxLengthOf.
func First[T any](field string, val T, checks ...func(field string, val T) error) error {
	for _, check := range checks {
		if err := check(field, val); err != nil {
			return err
		}
	}
	return nil
}

// MaxLength checks that val has at most max characters, counted in runes.
func MaxLength(field, val string, max int) error {
	curr := utf8.RuneCountInString(val)
	if curr > max {
		return NewFieldError(field, CodeMaxLength,
			fmt.Errorf("%q %d/%d: %w", field, curr, max, ErrMaxLength))
	}
	return nil
}

// MaxLengthOf returns MaxLength with max fixed, a check First can run.
func MaxLengthOf(max int) func(field, val string) error {
	return func(field, val string) error {
		return MaxLength(field, val, max)
	}
}

// MinLength checks that val has at least min characters, counted in runes.
func MinLength(field, val string, min int) error {
	curr := utf8.RuneCountInString(val)
	if curr < min {
		return NewFieldError(field, CodeMinLength,
			fmt.Errorf("%q %d/%d: %w", field, curr, min, ErrMinLength))
	}
	return nil
}

// MinLengthOf returns MinLength with min fixed, a check First can run.
func MinLengthOf(min int) func(field, val string) error {
	return func(field, val string) error {
		return MinLength(field, val, min)
	}
}

// IntRange checks that min <= val <= max.
func IntRange(field string, val, min, max int) error {
	if val < min || val > max {
		return NewFieldError(field, CodeOutOfRange,
			fmt.Errorf("%q %d not in %d..%d: %w", field, val, min, max, ErrOutOfRange))
	}
	return nil
}

// NilOrIntRange accepts a nil val, an absent optional value, and checks the
// value any other val points to as IntRange does.
func NilOrIntRange(field string, val *int, min, max int) error {
	if val == nil {
		return nil
	}
	return IntRange(field, *val, min, max)
}

// Email checks that val is an email address in the syntax of RFC 5322, as
// net/mail parses it, and nothing else: a display name, angle brackets, a
// comment or quotes that the parser drops make it invalid. It checks syntax
// only, not that the domain is a host name or receives mail.
func Email(field, val string) error {
	addr, err := mail.ParseAddress(val)
	if err != nil || addr.Address != val {
		return NewFieldError(field, CodeInvalidFormat,
			fmt.Errorf("%q: %w", field, ErrInvalidEmail))
	}
	return nil
}

// NoControlCharacters checks that val has no control characters (Unicode
// category Cc) and no U+FFFD, which stands in for invalid UTF-8.
func NoControlCharacters(field, val string) error {
	if strings.ContainsFunc(val, isControlOrReplacement) {
		return NewFieldError(field, CodeInvalidCharacters,
			fmt.Errorf("%q: %w", field, ErrInvalidCharacters))
	}
	return nil
}

func isControlOrReplacement(r rune) bool {
	return unicode.Is(unicode.Cc, r) || r == unicode.ReplacementChar
}
