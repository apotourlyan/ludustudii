//go:build unit

package check

import (
	"errors"
	"testing"
)

func TestMinCount(t *testing.T) {
	t.Parallel()

	assertCheck(t, MinCount(2)(1), "1/2: is below minimum length")
	assertCheck(t, MinCount(2)(2), "")
	assertCheck(t, MinCount(2)(3), "")
	if err := MinCount(2)(1); !errors.Is(err, ErrMinLength) {
		t.Errorf("got %v, want %v", err, ErrMinLength)
	}
}

func TestMaxCount(t *testing.T) {
	t.Parallel()

	assertCheck(t, MaxCount(2)(1), "")
	assertCheck(t, MaxCount(2)(2), "")
	assertCheck(t, MaxCount(2)(3), "3/2: exceeds maximum length")
	if err := MaxCount(2)(3); !errors.Is(err, ErrMaxLength) {
		t.Errorf("got %v, want %v", err, ErrMaxLength)
	}
}

// MinLength and MaxLength count characters, not bytes, and their messages
// give only the lengths.
func TestTextLengths(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name    string
		check   func(string) error
		val     string
		wantErr error
		want    string
	}{
		{name: "above min", check: MinLength(5), val: "secret"},
		{name: "at min", check: MinLength(6), val: "secret"},
		{name: "at min in runes", check: MinLength(3), val: "\u00E9\u00E9\u00E9"},
		{name: "below min", check: MinLength(7), val: "secret", wantErr: ErrMinLength, want: "6/7: is below minimum length"},
		{name: "below min in runes", check: MinLength(4), val: "\u00E9\u00E9\u00E9", wantErr: ErrMinLength, want: "3/4: is below minimum length"},
		{name: "empty", check: MaxLength(5), val: ""},
		{name: "at max", check: MaxLength(6), val: "secret"},
		{name: "at max in runes", check: MaxLength(3), val: "\u00E9\u00E9\u00E9"},
		{name: "over max", check: MaxLength(5), val: "secret", wantErr: ErrMaxLength, want: "6/5: exceeds maximum length"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.check(tt.val)
			assertCheck(t, err, tt.want)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("error: got %v, want %v", err, tt.wantErr)
			}
		})
	}
}
