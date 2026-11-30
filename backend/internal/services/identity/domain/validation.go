package domain

import (
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
)

// Field error codes of the identity endpoints.
const (
	CodeTaken = "taken"
)

// ValidateEmail checks an email for a new account: sanitized (see
// sanitizer.String) and not empty. It returns the first failed check as a
// *validator.FieldError for the "email" field.
func ValidateEmail(val string) error {
	const field = "email"
	if err := validator.Trimmed(field, val); err != nil {
		return err
	}
	if err := validator.Normalized(field, val); err != nil {
		return err
	}
	return validator.Required(field, val)
}

// ValidatePassword checks a new password, which is kept exactly as sent: it
// must not be empty. It returns the failed check as a *validator.FieldError
// for the "password" field.
func ValidatePassword(val string) error {
	return validator.Required("password", val)
}
