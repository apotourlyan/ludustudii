package domain

import (
	"math"

	"github.com/apotourlyan/ludustudii/internal/kit/validator"
)

// Maximum lengths of card fields, in runes.
const (
	TitleMaxLength       = 200
	DescriptionMaxLength = 2000
)

// ValidateTitle checks that a card title is trimmed, in NFC, not empty and at
// most TitleMaxLength runes. It returns the first failed check as a
// *validator.FieldError for field.
func ValidateTitle(field, val string) error {
	return validator.First(field, val,
		validator.Trimmed,
		validator.Normalized,
		validator.Required,
		validator.MaxLengthOf(TitleMaxLength),
	)
}

// ValidateDescription checks that a card description is trimmed, in NFC, not
// empty and at most DescriptionMaxLength runes. It returns the first failed
// check as a *validator.FieldError for field.
func ValidateDescription(field, val string) error {
	return validator.First(field, val,
		validator.Trimmed,
		validator.Normalized,
		validator.Required,
		validator.MaxLengthOf(DescriptionMaxLength),
	)
}

// ValidateListLimit checks that a page size is from ListMinLimit to
// ListMaxLimit, reporting validator.CodeOutOfRange for field otherwise.
func ValidateListLimit(field string, val int) error {
	return validator.IntRange(field, val, ListMinLimit, ListMaxLimit)
}

// ValidateSince checks that val, the latest change a client knows, is a
// change's number, or 0 for none, reporting validator.CodeOutOfRange for field
// otherwise.
func ValidateSince(field string, val int) error {
	return validator.IntRange(field, val, 0, math.MaxInt)
}

// CodeInvalidCursor identifies an invalid opaque pagination token.
const CodeInvalidCursor = "invalid_cursor"

// ValidateCursor checks an optional pagination token in its canonical internal
// form. UUIDv7 is the current implementation; clients receive a cursor-specific
// error code for field so the public contract does not depend on that format.
func ValidateCursor(field, val string) error {
	if err := validator.OrEmpty(validator.UUID7)(field, val); err != nil {
		return validator.NewFieldError(field, CodeInvalidCursor, err)
	}
	return nil
}
