//go:build unit

package validator

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestEmptyOrUUID7(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		val     string
		wantErr bool
	}{
		{name: "empty"},
		{name: "canonical UUID7", val: "01a1730e-199d-7f9f-b59d-3bcd6f84066c"},
		{name: "invalid", val: "bad", wantErr: true},
		{name: "whitespace", val: " ", wantErr: true},
		{name: "uppercase", val: "01A1730E-199D-7F9F-B59D-3BCD6F84066C", wantErr: true},
		{name: "wrong version", val: "01a1730e-199d-4f9f-b59d-3bcd6f84066c", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := EmptyOrUUID7("cursor", tt.val)
			if !tt.wantErr {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			fe, ok := errors.AsType[*FieldError](err)
			if !ok || fe.Field != "cursor" || fe.Code != CodeInvalidUUID7 || !errors.Is(err, ErrInvalidUUID7) {
				t.Fatalf("expected cursor invalid_uuid7 field error, got %v", err)
			}
		})
	}
}

func TestUUID7(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		val      string
		wantCode string
	}{
		{name: "lowercase", val: "0192f3a4-5b6c-7d8e-9f01-23456789abcd"},
		{name: "uppercase", val: "0192F3A4-5B6C-7D8E-9F01-23456789ABCD", wantCode: CodeInvalidUUID7},
		{name: "empty", val: "", wantCode: CodeInvalidUUID7},
		{name: "not a uuid", val: "not-a-uuid", wantCode: CodeInvalidUUID7},
		{name: "nil uuid", val: "00000000-0000-0000-0000-000000000000", wantCode: CodeInvalidUUID7},

		// version boundaries (first hex digit of the 3rd group)
		{name: "version 4", val: "9b2f6f4e-3c1a-4d2b-8e5f-7a6b5c4d3e2f", wantCode: CodeInvalidUUID7},
		{name: "version 6", val: "01a1730e-199d-6f9f-b59d-3bcd6f84066c", wantCode: CodeInvalidUUID7},
		{name: "version 7", val: "01a1730e-199d-7f9f-b59d-3bcd6f84066c"},
		{name: "version 8", val: "01a1730e-199d-8f9f-b59d-3bcd6f84066c", wantCode: CodeInvalidUUID7},

		// variant boundaries (first hex digit of the 4th group)
		{name: "variant 7 (NCS)", val: "01a1730e-199d-7f9f-759d-3bcd6f84066c", wantCode: CodeInvalidUUID7},
		{name: "variant 8 (lowest RFC)", val: "01a1730e-199d-7f9f-859d-3bcd6f84066c"},
		{name: "variant 9 (mid low RFC)", val: "01a1730e-199d-7f9f-959d-3bcd6f84066c"},
		{name: "variant a (mid high RFC)", val: "01a1730e-199d-7f9f-a59d-3bcd6f84066c"},
		{name: "variant b (highest RFC)", val: "01a1730e-199d-7f9f-b59d-3bcd6f84066c"},
		{name: "variant c (Microsoft)", val: "01a1730e-199d-7f9f-c59d-3bcd6f84066c", wantCode: CodeInvalidUUID7},
		{name: "variant d (Microsoft)", val: "01a1730e-199d-7f9f-d59d-3bcd6f84066c", wantCode: CodeInvalidUUID7},
		{name: "variant e (reserved)", val: "01a1730e-199d-7f9f-e59d-3bcd6f84066c", wantCode: CodeInvalidUUID7},
		{name: "variant f (reserved)", val: "01a1730e-199d-7f9f-f59d-3bcd6f84066c", wantCode: CodeInvalidUUID7},

		// parseable by uuid.Parse, but wrong database format
		{name: "braces", val: "{01a1730e-199d-7f9f-b59d-3bcd6f84066c}", wantCode: CodeInvalidUUID7},
		{name: "urn prefix", val: "urn:uuid:01a1730e-199d-7f9f-b59d-3bcd6f84066c", wantCode: CodeInvalidUUID7},
		{name: "no hyphens", val: "01a1730e199d7f9fb59d3bcd6f84066c", wantCode: CodeInvalidUUID7},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := UUID7("id", tt.val)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}

			fe, ok := errors.AsType[*FieldError](err)
			if !ok {
				t.Fatalf("error: got %v, want *FieldError", err)
			}
			if fe.Field != "id" || fe.Code != tt.wantCode {
				t.Errorf("field error: got %s/%s, want id/%s", fe.Field, fe.Code, tt.wantCode)
			}
			if !errors.Is(err, ErrInvalidUUID7) {
				t.Errorf("err: got %v, want %v", err, ErrInvalidUUID7)
			}
		})
	}
}

func TestTrimmed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		val      string
		wantCode string
	}{
		{name: "trimmed", val: "Value"},
		{name: "empty", val: ""},
		{name: "inner whitespace", val: "A \t\nValue"},
		{name: "leading space", val: " Value", wantCode: CodeUntrimmed},
		{name: "trailing space", val: "Value ", wantCode: CodeUntrimmed},
		{name: "leading tab", val: "\tValue", wantCode: CodeUntrimmed},
		{name: "trailing tab", val: "Value\t", wantCode: CodeUntrimmed},
		{name: "leading newline", val: "\nValue", wantCode: CodeUntrimmed},
		{name: "trailing newline", val: "Value\n", wantCode: CodeUntrimmed},
		{name: "leading carriage return", val: "\rValue", wantCode: CodeUntrimmed},
		{name: "trailing carriage return", val: "Value\r", wantCode: CodeUntrimmed},
		{name: "leading unicode whitespace", val: "\u00A0Value", wantCode: CodeUntrimmed},
		{name: "trailing unicode whitespace", val: "Value\u00A0", wantCode: CodeUntrimmed},
		{name: "whitespace only", val: " \t\r\n\u00A0\u2003", wantCode: CodeUntrimmed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := Trimmed("field", tt.val)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}

			fe, ok := errors.AsType[*FieldError](err)
			if !ok {
				t.Fatalf("error: got %v, want *FieldError", err)
			}
			if fe.Field != "field" || fe.Code != tt.wantCode {
				t.Errorf("field error: got %s/%s, want field/%s", fe.Field, fe.Code, tt.wantCode)
			}
			if !errors.Is(err, ErrUntrimmed) {
				t.Errorf("err: got %v, want %v", err, ErrUntrimmed)
			}
		})
	}
}

func TestNormalized(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		val      string
		wantCode string
	}{
		{name: "ascii", val: "Value"},
		{name: "empty", val: ""},
		{name: "precomposed", val: "Caf\u00E9"},
		{name: "decomposed", val: "Cafe\u0301", wantCode: CodeNormalized},
		{name: "partially decomposed", val: "\u00E9e\u0301", wantCode: CodeNormalized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := Normalized("field", tt.val)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}

			fe, ok := errors.AsType[*FieldError](err)
			if !ok {
				t.Fatalf("error: got %v, want *FieldError", err)
			}
			if fe.Field != "field" || fe.Code != tt.wantCode {
				t.Errorf("field error: got %s/%s, want field/%s", fe.Field, fe.Code, tt.wantCode)
			}
			if !errors.Is(err, ErrNormalized) {
				t.Errorf("err: got %v, want %v", err, ErrNormalized)
			}
		})
	}
}

func TestRequired(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		val      string
		wantCode string
	}{
		{name: "value", val: "Value"},
		{name: "whitespace", val: " "},
		{name: "empty", val: "", wantCode: CodeRequired},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := Required("field", tt.val)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}

			fe, ok := errors.AsType[*FieldError](err)
			if !ok {
				t.Fatalf("error: got %v, want *FieldError", err)
			}
			if fe.Field != "field" || fe.Code != tt.wantCode {
				t.Errorf("field error: got %s/%s, want field/%s", fe.Field, fe.Code, tt.wantCode)
			}
			if !errors.Is(err, ErrRequired) {
				t.Errorf("err: got %v, want %v", err, ErrRequired)
			}
		})
	}
}

func TestMinLength(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		val      string
		min      int
		wantCode string
	}{
		{name: "at min", val: "abcde", min: 5},
		{name: "over min", val: "abcdef", min: 5},
		{name: "at min multi-byte", val: strings.Repeat("\u00E9", 5), min: 5},
		{name: "empty", val: "", min: 5, wantCode: CodeMinLength},
		{name: "under min", val: "abcd", min: 5, wantCode: CodeMinLength},
		// Five bytes, but only three runes.
		{name: "under min multi-byte", val: "a\u00E9\u00E9", min: 5, wantCode: CodeMinLength},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := MinLength("field", tt.val, tt.min)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}

			fe, ok := errors.AsType[*FieldError](err)
			if !ok {
				t.Fatalf("error: got %v, want *FieldError", err)
			}
			if fe.Field != "field" || fe.Code != tt.wantCode {
				t.Errorf("field error: got %s/%s, want field/%s", fe.Field, fe.Code, tt.wantCode)
			}
			if !errors.Is(err, ErrMinLength) {
				t.Errorf("err: got %v, want %v", err, ErrMinLength)
			}
		})
	}
}

func TestMaxLength(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		val      string
		max      int
		wantCode string
	}{
		{name: "empty", val: "", max: 5},
		{name: "at max", val: "abcde", max: 5},
		{name: "at max multi-byte", val: strings.Repeat("\u00E9", 5), max: 5},
		{name: "over max", val: "abcdef", max: 5, wantCode: CodeMaxLength},
		{name: "over max multi-byte", val: strings.Repeat("\u00E9", 6), max: 5, wantCode: CodeMaxLength},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := MaxLength("field", tt.val, tt.max)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}

			fe, ok := errors.AsType[*FieldError](err)
			if !ok {
				t.Fatalf("error: got %v, want *FieldError", err)
			}
			if fe.Field != "field" || fe.Code != tt.wantCode {
				t.Errorf("field error: got %s/%s, want field/%s", fe.Field, fe.Code, tt.wantCode)
			}
			if !errors.Is(err, ErrMaxLength) {
				t.Errorf("err: got %v, want %v", err, ErrMaxLength)
			}
		})
	}
}

func TestIntRange(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		val      int
		min      int
		max      int
		wantCode string
	}{
		{name: "at min", val: 1, min: 1, max: 100},
		{name: "in range", val: 50, min: 1, max: 100},
		{name: "at max", val: 100, min: 1, max: 100},
		{name: "min equals max", val: 5, min: 5, max: 5},
		{name: "below min", val: 0, min: 1, max: 100, wantCode: CodeOutOfRange},
		{name: "negative", val: -1, min: 1, max: 100, wantCode: CodeOutOfRange},
		{name: "above max", val: 101, min: 1, max: 100, wantCode: CodeOutOfRange},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := IntRange("field", tt.val, tt.min, tt.max)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}

			fe, ok := errors.AsType[*FieldError](err)
			if !ok {
				t.Fatalf("error: got %v, want *FieldError", err)
			}
			if fe.Field != "field" || fe.Code != tt.wantCode {
				t.Errorf("field error: got %s/%s, want field/%s", fe.Field, fe.Code, tt.wantCode)
			}
			if !errors.Is(err, ErrOutOfRange) {
				t.Errorf("err: got %v, want %v", err, ErrOutOfRange)
			}
		})
	}
}

func TestNilOrIntRange(t *testing.T) {
	t.Parallel()

	t.Run("nil passes without checking", func(t *testing.T) {
		t.Parallel()
		// No value is in 1..0, so only a check that never ran passes.
		assertCheck(t, NilOrIntRange("field", nil, 1, 0), "", ErrOutOfRange)
	})

	tests := []struct {
		name     string
		val      int
		wantCode string
	}{
		{name: "at min", val: 1},
		{name: "at max", val: 100},
		{name: "below min", val: 0, wantCode: CodeOutOfRange},
		{name: "above max", val: 101, wantCode: CodeOutOfRange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			val := tt.val
			assertCheck(t, NilOrIntRange("field", &val, 1, 100), tt.wantCode, ErrOutOfRange)
		})
	}
}

func TestLowercase(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		val      string
		wantCode string
	}{
		{name: "lowercase", val: "user@example.com"},
		{name: "empty", val: ""},
		{name: "no letters", val: "123 !?"},
		{name: "non-ASCII lowercase", val: "ren\u00E9"},
		{name: "uncased letters", val: "\u6F22\u5B57"},
		{name: "uppercase ASCII", val: "User", wantCode: CodeNormalized},
		{name: "uppercase non-ASCII", val: "ren\u00C9", wantCode: CodeNormalized},
		{name: "title case", val: "\u01C5", wantCode: CodeNormalized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := Lowercase("field", tt.val)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}

			fe, ok := errors.AsType[*FieldError](err)
			if !ok {
				t.Fatalf("error: got %v, want *FieldError", err)
			}
			if fe.Field != "field" || fe.Code != tt.wantCode {
				t.Errorf("field error: got %s/%s, want field/%s", fe.Field, fe.Code, tt.wantCode)
			}
			if !errors.Is(err, ErrNotLowercase) {
				t.Errorf("err: got %v, want %v", err, ErrNotLowercase)
			}
		})
	}
}

func TestEmail(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		val      string
		wantCode string
	}{
		{name: "simple", val: "user@example.com"},
		{name: "dots and plus", val: "first.last+tag@example.co.uk"},
		{name: "non-ASCII", val: "\u00FCser@ex\u00E4mple.com"},
		{name: "no dot in domain", val: "user@localhost"},
		{name: "shortest", val: "a@b"},
		// Syntax only: domains that aren't host names pass (ADR 0049).
		{name: "underscore in domain", val: "user@example_com"},
		{name: "domain literal", val: "user@[192.0.2.1]"},

		// Dropped by the parser, so the address differs from the input.
		{name: "display name", val: "Name <user@example.com>", wantCode: CodeInvalidFormat},
		{name: "angle brackets", val: "<user@example.com>", wantCode: CodeInvalidFormat},
		{name: "comment", val: "user@example.com (comment)", wantCode: CodeInvalidFormat},
		{name: "quoted local part", val: `"john doe"@example.com`, wantCode: CodeInvalidFormat},
		{name: "needlessly quoted local part", val: `"user"@example.com`, wantCode: CodeInvalidFormat},

		// Rejected by the parser.
		{name: "space", val: "user @example.com", wantCode: CodeInvalidFormat},
		{name: "spaces inside", val: "a b@c d", wantCode: CodeInvalidFormat},
		{name: "consecutive dots in local part", val: "user..x@example.com", wantCode: CodeInvalidFormat},
		{name: "leading dot", val: ".user@example.com", wantCode: CodeInvalidFormat},
		{name: "trailing dot in local part", val: "user.@example.com", wantCode: CodeInvalidFormat},
		{name: "consecutive dots in domain", val: "user@example..com", wantCode: CodeInvalidFormat},
		{name: "trailing dot in domain", val: "user@example.com.", wantCode: CodeInvalidFormat},
		{name: "two @", val: "a@b@c", wantCode: CodeInvalidFormat},
		{name: "nothing after @", val: "user@", wantCode: CodeInvalidFormat},
		{name: "nothing before @", val: "@example.com", wantCode: CodeInvalidFormat},
		{name: "no @", val: "user.example.com", wantCode: CodeInvalidFormat},
		{name: "only @", val: "@", wantCode: CodeInvalidFormat},
		{name: "empty", val: "", wantCode: CodeInvalidFormat},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := Email("field", tt.val)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}

			fe, ok := errors.AsType[*FieldError](err)
			if !ok {
				t.Fatalf("error: got %v, want *FieldError", err)
			}
			if fe.Field != "field" || fe.Code != tt.wantCode {
				t.Errorf("field error: got %s/%s, want field/%s", fe.Field, fe.Code, tt.wantCode)
			}
			if !errors.Is(err, ErrInvalidEmail) {
				t.Errorf("err: got %v, want %v", err, ErrInvalidEmail)
			}
		})
	}
}

func TestNoControlCharacters(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		val      string
		wantCode string
	}{
		{name: "printable ASCII", val: `!"#$%&'()*+,-./:;<=>?@[\]^_{|}~ aZ09`},
		{name: "empty", val: ""},
		{name: "spaces", val: "  spaces at the ends  "},
		{name: "non-breaking and other spaces", val: "a\u00A0b\u2003c"},
		{name: "emoji", val: "\U0001F600"},
		{name: "NUL", val: "a\x00b", wantCode: CodeInvalidCharacters},
		{name: "tab", val: "a\tb", wantCode: CodeInvalidCharacters},
		{name: "newline", val: "a\nb", wantCode: CodeInvalidCharacters},
		{name: "DEL", val: "a\x7fb", wantCode: CodeInvalidCharacters},
		{name: "C1 control", val: "a\u0085b", wantCode: CodeInvalidCharacters},
		{name: "replacement character", val: "a\uFFFDb", wantCode: CodeInvalidCharacters},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := NoControlCharacters("field", tt.val)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}

			fe, ok := errors.AsType[*FieldError](err)
			if !ok {
				t.Fatalf("error: got %v, want *FieldError", err)
			}
			if fe.Field != "field" || fe.Code != tt.wantCode {
				t.Errorf("field error: got %s/%s, want field/%s", fe.Field, fe.Code, tt.wantCode)
			}
			if !errors.Is(err, ErrInvalidCharacters) {
				t.Errorf("err: got %v, want %v", err, ErrInvalidCharacters)
			}
		})
	}
}

// assertCheck fails the test unless err is nil when code is empty, or a
// *FieldError for "field" with code that wraps sentinel and reads
// "\"field\"" first, like the other checks' errors.
func assertCheck(t *testing.T, err error, code string, sentinel error) {
	t.Helper()
	if code == "" {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return
	}
	fe, ok := errors.AsType[*FieldError](err)
	if !ok {
		t.Fatalf("error: got %v, want *FieldError", err)
	}
	if fe.Field != "field" || fe.Code != code {
		t.Errorf("field error: got %s/%s, want field/%s", fe.Field, fe.Code, code)
	}
	if !errors.Is(err, sentinel) {
		t.Errorf("err: got %v, want %v", err, sentinel)
	}
	if !strings.HasPrefix(err.Error(), `"field"`) {
		t.Errorf("message: got %q, want it to start with the quoted field", err)
	}
}

func TestUUID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		val      string
		wantCode string
	}{
		{name: "version 4", val: "3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f"},
		{name: "version 7", val: "0192f3a4-5b6c-7d8e-9f01-23456789abcd"},
		{name: "nil uuid", val: "00000000-0000-0000-0000-000000000000"},
		{name: "uppercase", val: "3F2C8A4E-1B7D-4C2E-9A6F-0D5E7B8C9A1F", wantCode: CodeInvalidFormat},
		{name: "braces", val: "{3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f}", wantCode: CodeInvalidFormat},
		{name: "urn prefix", val: "urn:uuid:3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f", wantCode: CodeInvalidFormat},
		{name: "without hyphens", val: "3f2c8a4e1b7d4c2e9a6f0d5e7b8c9a1f", wantCode: CodeInvalidFormat},
		{name: "too short", val: "3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1", wantCode: CodeInvalidFormat},
		{name: "empty", val: "", wantCode: CodeInvalidFormat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertCheck(t, UUID("field", tt.val), tt.wantCode, ErrInvalidUUID)
		})
	}
}

func TestOneOf(t *testing.T) {
	t.Parallel()

	allowed := []string{"ended", "changed"}
	tests := []struct {
		name     string
		val      string
		wantCode string
	}{
		{name: "first", val: "ended"},
		{name: "last", val: "changed"},
		{name: "empty", val: "", wantCode: CodeInvalidFormat},
		{name: "other case", val: "Ended", wantCode: CodeInvalidFormat},
		{name: "untrimmed", val: "ended ", wantCode: CodeInvalidFormat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertCheck(t, OneOf("field", tt.val, allowed), tt.wantCode, ErrNotAllowed)
		})
	}

	t.Run("other types", func(t *testing.T) {
		t.Parallel()
		assertCheck(t, OneOf("field", 2, []int{1, 2}), "", ErrNotAllowed)
		assertCheck(t, OneOf("field", 3, []int{1, 2}), CodeInvalidFormat, ErrNotAllowed)
	})

	t.Run("nothing allowed", func(t *testing.T) {
		t.Parallel()
		assertCheck(t, OneOf("field", "ended", nil), CodeInvalidFormat, ErrNotAllowed)
	})
}

func TestNilOrOneOf(t *testing.T) {
	t.Parallel()

	t.Run("nil passes without checking", func(t *testing.T) {
		t.Parallel()
		// Nothing is allowed, so only a check that never ran passes.
		assertCheck(t, NilOrOneOf[string]("field", nil, nil), "", ErrNotAllowed)
	})

	allowed := []string{"ended", "changed"}
	tests := []struct {
		name     string
		val      string
		wantCode string
	}{
		{name: "first", val: "ended"},
		{name: "last", val: "changed"},
		{name: "empty", val: "", wantCode: CodeInvalidFormat},
		{name: "other case", val: "Ended", wantCode: CodeInvalidFormat},
		{name: "untrimmed", val: "ended ", wantCode: CodeInvalidFormat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			val := tt.val
			assertCheck(t, NilOrOneOf("field", &val, allowed), tt.wantCode, ErrNotAllowed)
		})
	}
}

func TestSatisfies(t *testing.T) {
	t.Parallel()

	errOdd := errors.New("is odd")
	even := func(n int) bool { return n%2 == 0 }
	tests := []struct {
		name     string
		val      int
		wantCode string
	}{
		{name: "satisfied", val: 4},
		{name: "zero satisfied", val: 0},
		{name: "not satisfied", val: 3, wantCode: "odd"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertCheck(t, Satisfies("field", tt.val, even, "odd", errOdd), tt.wantCode, errOdd)
		})
	}
}

func TestRequiredTime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		val      time.Time
		wantCode string
	}{
		{name: "set", val: time.Date(2026, 12, 9, 9, 30, 0, 0, time.UTC)},
		{name: "unix epoch", val: time.Unix(0, 0)},
		{name: "zero", val: time.Time{}, wantCode: CodeRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertCheck(t, RequiredTime("field", tt.val), tt.wantCode, ErrRequired)
		})
	}
}

func TestEmptyOrSatisfies(t *testing.T) {
	t.Parallel()

	errBad := errors.New("is bad")
	t.Run("empty passes without calling valid", func(t *testing.T) {
		t.Parallel()
		called := false
		valid := func(string) bool { called = true; return false }
		assertCheck(t, EmptyOrSatisfies("field", "", valid, "bad", errBad), "", errBad)
		if called {
			t.Error("valid was called for an empty value")
		}
	})
	t.Run("satisfied", func(t *testing.T) {
		t.Parallel()
		valid := func(v string) bool { return v == "good" }
		assertCheck(t, EmptyOrSatisfies("field", "good", valid, "bad", errBad), "", errBad)
	})
	t.Run("not satisfied", func(t *testing.T) {
		t.Parallel()
		valid := func(v string) bool { return v == "good" }
		assertCheck(t, EmptyOrSatisfies("field", "other", valid, "bad", errBad), "bad", errBad)
	})
}

func TestFirst(t *testing.T) {
	t.Parallel()

	errA, errB := errors.New("a"), errors.New("b")
	tests := []struct {
		name string
		errs []error
		want error
	}{
		{name: "nothing", errs: nil, want: nil},
		{name: "all pass", errs: []error{nil, nil}, want: nil},
		{name: "only failure", errs: []error{nil, errB}, want: errB},
		{name: "first of several", errs: []error{nil, errA, nil, errB}, want: errA},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			checks := make([]func(field string, val int) error, len(tt.errs))
			for i, err := range tt.errs {
				checks[i] = func(string, int) error { return err }
			}
			if got := First("field", 1, checks...); got != tt.want { //nolint:errorlint // First returns a check's error as is.
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFirst_StopsAtFailure(t *testing.T) {
	t.Parallel()

	errA := errors.New("a")
	var ran []string
	check := func(name string, err error) func(field string, val int) error {
		return func(field string, val int) error {
			if field != "field" || val != 7 {
				t.Errorf("%s got %s=%d, want field=7", name, field, val)
			}
			ran = append(ran, name)
			return err
		}
	}

	err := First("field", 7, check("pass", nil), check("fail", errA), check("after", nil))
	if err != errA { //nolint:errorlint // First returns a check's error as is.
		t.Errorf("got %v, want %v", err, errA)
	}
	if got, want := strings.Join(ran, ","), "pass,fail"; got != want {
		t.Errorf("checks run: got %s, want %s", got, want)
	}
}

func TestMaxLengthOf(t *testing.T) {
	t.Parallel()

	check := MaxLengthOf(5)
	assertCheck(t, check("field", "abcde"), "", nil)
	assertCheck(t, check("field", "abcdef"), CodeMaxLength, ErrMaxLength)
}

func TestMinLengthOf(t *testing.T) {
	t.Parallel()

	check := MinLengthOf(5)
	assertCheck(t, check("field", "abcde"), "", nil)
	assertCheck(t, check("field", "abcd"), CodeMinLength, ErrMinLength)
}
