// Package validator provides field-level checks for request input. Each check
// returns nil or a *FieldError that names the field, carries a Code for the
// client and wraps one of the Err sentinels.
package validator

import (
	"errors"
	"fmt"
	"maps"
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

// NilOrPointer accepts a nil v without calling check, and otherwise checks
// the value v points to with check, passing field through.
func NilOrPointer[T any](field string, v *T, check func(field string, v T) error) error {
	if v == nil {
		return nil
	}
	return check(field, *v)
}

// Each checks every item with check, naming item i field[i], such as
// "reports[2]". It returns the failures joined, nil when all pass.
func Each[T any](field string, items []T, check func(field string, item T) error) error {
	errs := make([]error, 0, len(items))
	for i, item := range items {
		errs = append(errs, check(fmt.Sprintf("%s[%d]", field, i), item))
	}
	return errors.Join(errs...)
}

// EachValue checks every value of m with check, naming the value of key
// field.key, such as "params.id". It checks the keys in sorted order, so the
// failures, joined, come in the same order every time; nil when all pass.
func EachValue[V any](field string, m map[string]V, check func(field string, val V) error) error {
	errs := make([]error, 0, len(m))
	for _, key := range slices.Sorted(maps.Keys(m)) {
		errs = append(errs, check(field+"."+key, m[key]))
	}
	return errors.Join(errs...)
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

// MinItems checks that items has at least min. It reports CodeMinLength, as
// for a string too short.
func MinItems[T any](field string, items []T, min int) error {
	if n := len(items); n < min {
		return NewFieldError(field, CodeMinLength,
			fmt.Errorf("%q %d/%d: %w", field, n, min, ErrMinLength))
	}
	return nil
}

// MaxItems checks that items has at most max. It reports CodeMaxLength, as
// for a string too long.
func MaxItems[T any](field string, items []T, max int) error {
	return maxCount(field, len(items), max)
}

// MaxProperties checks that m has at most max keys, like the spec's
// maxProperties. It reports CodeMaxLength, as MaxItems does.
func MaxProperties[V any](field string, m map[string]V, max int) error {
	return maxCount(field, len(m), max)
}

// maxCount reports CodeMaxLength for field when n is more than max.
func maxCount(field string, n, max int) error {
	if n > max {
		return NewFieldError(field, CodeMaxLength,
			fmt.Errorf("%q %d/%d: %w", field, n, max, ErrMaxLength))
	}
	return nil
}

// First returns the first of errs that isn't nil, and nil when there is
// none. Its arguments, the checks, are all evaluated before it runs, so it
// suits pure, cheap checks on one field where only the first failure
// should be reported, such as a required value that is also too long.
func First(errs ...error) error {
	for _, err := range errs {
		if err != nil {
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

// MinLength checks that val has at least min characters, counted in runes.
func MinLength(field, val string, min int) error {
	curr := utf8.RuneCountInString(val)
	if curr < min {
		return NewFieldError(field, CodeMinLength,
			fmt.Errorf("%q %d/%d: %w", field, curr, min, ErrMinLength))
	}
	return nil
}

// IntRange checks that min <= val <= max.
func IntRange(field string, val, min, max int) error {
	if val < min || val > max {
		return NewFieldError(field, CodeOutOfRange,
			fmt.Errorf("%q %d not in %d..%d: %w", field, val, min, max, ErrOutOfRange))
	}
	return nil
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
