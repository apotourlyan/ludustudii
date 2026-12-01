// Package sanitizer normalizes user input before it is validated.
package sanitizer

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// String returns val in Unicode NFC with leading and trailing white space
// removed, so the result passes validator.Normalized and validator.Trimmed.
func String(val string) string {
	return strings.TrimSpace(norm.NFC.String(val))
}

// Normalize returns val in Unicode NFC, white space included, so the result
// passes validator.Normalized. Use it for input kept as typed, such as a
// password.
func Normalize(val string) string {
	return norm.NFC.String(val)
}

// Email returns val in the form an email is stored and compared in: in NFC,
// trimmed and lowercased, so the result passes validator.Normalized,
// validator.Trimmed and validator.Lowercase.
func Email(val string) string {
	// Lowercasing can leave a string outside NFC, so it is normalized again.
	return norm.NFC.String(strings.ToLower(String(val)))
}
