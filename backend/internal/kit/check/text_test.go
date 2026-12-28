//go:build unit

package check

import (
	"errors"
	"strings"
	"testing"
)

// Each text check accepts the texts in pass and refuses those in fail. The
// whole message of a refusal is fixed, but for the lengths MinLength and
// MaxLength give (see TestTextLengths), so it can't hold the text.
func TestTextChecks(t *testing.T) {
	t.Parallel()

	const id7 = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
	const id4 = "9b2f6f4e-3c1a-4d2b-8e5f-7a6b5c4d3e2f"
	for _, tt := range []struct {
		name    string
		check   func(string) error
		wantErr error
		pass    []string
		fail    []string
	}{
		{
			name: "Required", check: Required, wantErr: ErrRequired,
			pass: []string{"a", " "},
			fail: []string{""},
		},
		{
			name: "Trimmed", check: Trimmed, wantErr: ErrUntrimmed,
			pass: []string{"", "a", "a \t\nb"},
			fail: []string{" secret", "secret ", "\tsecret", "secret\n", "\u00A0secret", " \u2003"},
		},
		{
			name: "Normalized", check: Normalized, wantErr: ErrNormalized,
			pass: []string{"", "a", "Caf\u00E9"},
			fail: []string{"secret Cafe\u0301", "\u00E9e\u0301"},
		},
		{
			name: "Lowercase", check: Lowercase, wantErr: ErrNotLowercase,
			pass: []string{"", "a", "123 !?", "ren\u00E9", "\u6F22\u5B57"},
			fail: []string{"Secret", "secret\u00C9", "\u01C5"},
		},
		{
			name: "OneOf", check: OneOf([]string{"ended", "changed"}), wantErr: ErrNotAllowed,
			pass: []string{"ended", "changed"},
			fail: []string{"", "Ended", "ended ", "secret"},
		},
		{
			name: "UUID", check: UUID, wantErr: ErrInvalidUUID,
			pass: []string{id4, id7, "00000000-0000-0000-0000-000000000000"},
			fail: []string{
				"", "secret", strings.ToUpper(id4), "{" + id4 + "}", "urn:uuid:" + id4,
				strings.ReplaceAll(id4, "-", ""), id4[:35], "urn:uuix:" + id4,
			},
		},
		{
			name: "UUID7", check: UUID7, wantErr: ErrInvalidUUID7,
			pass: []string{id7, "01a1730e-199d-7f9f-859d-3bcd6f84066c"},
			fail: []string{
				"", "secret", id4, strings.ToUpper(id7), "{" + id7 + "}",
				strings.ReplaceAll(id7, "-", ""), "urn:uuix:" + id7,
				// The versions beside 7, and the variants beside RFC 9562's.
				"01a1730e-199d-6f9f-b59d-3bcd6f84066c",
				"01a1730e-199d-8f9f-b59d-3bcd6f84066c",
				"01a1730e-199d-7f9f-759d-3bcd6f84066c",
				"01a1730e-199d-7f9f-c59d-3bcd6f84066c",
			},
		},
		{
			name: "Email", check: Email, wantErr: ErrInvalidEmail,
			pass: []string{
				"user@example.com", "first.last+tag@example.co.uk", "a@b",
				"\u00FCser@ex\u00E4mple.com", "user@[192.0.2.1]",
			},
			fail: []string{
				"", "secret", "user@", "@example.com", "a@b@c", "user..x@example.com",
				"user@example.com.", "Name <user@example.com>", "<user@example.com>",
				"user@example.com (comment)", `"john doe"@example.com`,
				// net/mail's error quotes the character set.
				"=?secret?q?name?= <user@example.com>",
			},
		},
		{
			name: "NoControlCharacters", check: NoControlCharacters, wantErr: ErrInvalidCharacters,
			pass: []string{"", "a b", "a\u00A0b", "\U0001F600"},
			fail: []string{"secret\x00", "secret\t", "secret\n", "secret\x7f", "secret\u0085", "secret\uFFFD"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for _, val := range tt.pass {
				if err := tt.check(val); err != nil {
					t.Errorf("%q: unexpected error: %v", val, err)
				}
			}
			for _, val := range tt.fail {
				err := tt.check(val)
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("%q: got %v, want %v", val, err, tt.wantErr)
					continue
				}
				assertCheck(t, err, tt.wantErr.Error())
			}
		})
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
