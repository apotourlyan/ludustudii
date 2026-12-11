package validator

// MaxLengthText checks that val is trimmed, in NFC, not empty and at
// most max runes. It returns the first failed check as a *FieldError for field.
func MaxLengthText(field, val string, max int) error {
	return First(field, val, Trimmed, Normalized, Required, MaxLengthOf(max))
}
