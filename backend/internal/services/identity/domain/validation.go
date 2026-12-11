package domain

import (
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
)

// Length limits in code points. EmailMaxLength is the longest address SMTP
// carries; the password limits bound what a new password may be.
const (
	EmailMaxLength    = 254
	PasswordMinLength = 15
	PasswordMaxLength = 128
)

// CodeTaken identifies an email that already has an account.
const CodeTaken = "taken"

// ValidateEmail checks an email for a new account: in the form
// sanitizer.Email leaves it (trimmed, in NFC, lowercase), not empty, at most
// EmailMaxLength code points, and an email address (validator.Email). It
// returns the first failed check as a *validator.FieldError for the "email"
// field.
func ValidateEmail(val string) error {
	return validator.First("email", val,
		validator.Trimmed,
		validator.Normalized,
		validator.Lowercase,
		validator.Required,
		validator.MaxLengthOf(EmailMaxLength),
		validator.Email,
	)
}

// ValidatePassword checks a new password: in NFC, not empty, without
// control characters (validator.NoControlCharacters), and from
// PasswordMinLength to PasswordMaxLength code points. Spaces, at the ends
// too, are allowed. It returns the first failed check as a
// *validator.FieldError for the "password" field.
func ValidatePassword(val string) error {
	return validator.First("password", val,
		validator.Normalized,
		validator.Required,
		validator.NoControlCharacters,
		validator.MinLengthOf(PasswordMinLength),
		validator.MaxLengthOf(PasswordMaxLength),
	)
}

// ValidateLoginEmail checks the email of a login only for being present and
// at most EmailMaxLength code points. An email that couldn't belong to an
// account fails as invalid credentials instead. It returns the first failed
// check as a *validator.FieldError for the "email" field.
func ValidateLoginEmail(val string) error {
	return validator.First("email", val,
		validator.Required, validator.MaxLengthOf(EmailMaxLength))
}

// ValidateLoginPassword checks the password of a login only for being present
// and at most PasswordMaxLength code points, so rules tightened later never
// lock out an account with an older password (ADR 0046). It returns the
// first failed check as a *validator.FieldError for the "password" field.
func ValidateLoginPassword(val string) error {
	return validator.First("password", val,
		validator.Required, validator.MaxLengthOf(PasswordMaxLength))
}
