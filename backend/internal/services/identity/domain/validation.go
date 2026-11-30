package domain

import (
	"errors"
	"fmt"
	"strings"

	"github.com/apotourlyan/ludustudii/internal/kit/sanitizer"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"golang.org/x/text/unicode/norm"
)

// EmailMaxLength is the longest address SMTP carries, in code points.
const EmailMaxLength = 254

// Field error codes of the identity endpoints.
const (
	CodeInvalidFormat = "invalid_format"
	CodeTaken         = "taken"
)

// Errors wrapped by the identity field errors.
var (
	ErrInvalidFormat = errors.New("is not in a valid format")
	ErrNotLowercase  = errors.New("is not lowercase")
)

// CanonicalEmail returns the form an email is stored and compared in: NFC,
// trimmed and lowercased.
func CanonicalEmail(val string) string {
	// Lowercasing can leave a string outside NFC, so it is normalized again.
	return norm.NFC.String(strings.ToLower(sanitizer.String(val)))
}

// ValidateEmail checks an email for a new account: canonical (see
// CanonicalEmail), not empty, at most EmailMaxLength code points, and one @
// with text on both sides. It returns the first failed check as a
// *validator.FieldError for the "email" field.
func ValidateEmail(val string) error {
	const field = "email"
	if err := validator.Trimmed(field, val); err != nil {
		return err
	}
	if err := validator.Normalized(field, val); err != nil {
		return err
	}
	if val != strings.ToLower(val) {
		return validator.NewFieldError(field, validator.CodeNormalized,
			fmt.Errorf("%q: %w", field, ErrNotLowercase))
	}
	if err := validator.Required(field, val); err != nil {
		return err
	}
	if err := validator.MaxLength(field, val, EmailMaxLength); err != nil {
		return err
	}
	local, domain, ok := strings.Cut(val, "@")
	if !ok || local == "" || domain == "" || strings.Contains(domain, "@") {
		return validator.NewFieldError(field, CodeInvalidFormat,
			fmt.Errorf("%q: %w", field, ErrInvalidFormat))
	}
	return nil
}

// ValidatePassword checks a new password, which is kept exactly as sent: it
// must not be empty. It returns the failed check as a *validator.FieldError
// for the "password" field.
func ValidatePassword(val string) error {
	return validator.Required("password", val)
}
