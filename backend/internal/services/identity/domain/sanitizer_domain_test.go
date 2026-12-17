//go:build unit

package domain_test

// These fuzz contracts check that the identity sanitizers and validators
// agree: whatever the sanitizers produce fails validation only for the
// reasons the client can fix, never for not being canonical, and a login
// fails only for a missing or overlong field.

import (
	"errors"
	"net/mail"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/apotourlyan/ludustudii/internal/kit/sanitizer"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

func FuzzValidateSanitizedEmail(f *testing.F) {
	f.Add("")
	f.Add("   ")
	f.Add("user@example.com")
	f.Add("  User@Example.COM ")
	f.Add("RENE\u0301@EXAMPLE.COM")
	f.Add("J\u030C@example.com") // lowercases to j + U+030C, which NFC composes
	f.Add("K@example.com")       // Kelvin sign lowercases to k
	f.Add("a@b@c")
	f.Add("@")
	f.Add("Name <User@Example.com>")
	f.Add("user..x@example.com")
	f.Add(strings.Repeat("A", 252) + "@b")
	f.Add(strings.Repeat("A", 253) + "@b")
	f.Fuzz(func(t *testing.T, in string) {
		// encoding/json never produces invalid UTF-8
		in = strings.ToValidUTF8(in, "\uFFFD")
		out := sanitizer.Email(in)
		if again := sanitizer.Email(out); again != out {
			t.Fatalf("not idempotent: %q -> %q -> %q", in, out, again)
		}

		var wantCode string
		addr, err := mail.ParseAddress(out)
		switch {
		case out == "":
			wantCode = validator.CodeRequired
		case utf8.RuneCountInString(out) > domain.EmailMaxLength:
			wantCode = validator.CodeMaxLength
		case err != nil || addr.Address != out: // ADR 0049
			wantCode = validator.CodeInvalidFormat
		}
		checkCode(t, "email", domain.ValidateEmail("email", out), wantCode, in, out)
		checkCode(t, "email", domain.ValidateLoginEmail("email", out), loginCode(out, domain.EmailMaxLength), in, out)
	})
}

func FuzzValidateSanitizedPassword(f *testing.F) {
	f.Add("")
	f.Add("correct horse battery staple")
	f.Add("  spaces at both ends  ")
	f.Add("Cafe\u0301 Cafe\u0301 Cafe\u0301 Cafe\u0301")
	f.Add("tab\there and long enough")
	f.Add("invalid \xff UTF-8, long enough")
	f.Add(strings.Repeat("é", 128))
	f.Add(strings.Repeat("e\u0301", 128)) // 256 code points before NFC, 128 after
	f.Add(strings.Repeat("a", 129))
	f.Fuzz(func(t *testing.T, in string) {
		in = strings.ToValidUTF8(in, "\uFFFD")
		out := sanitizer.Normalize(in)
		if again := sanitizer.Normalize(out); again != out {
			t.Fatalf("not idempotent: %q -> %q -> %q", in, out, again)
		}

		var wantCode string
		n := utf8.RuneCountInString(out)
		switch {
		case out == "":
			wantCode = validator.CodeRequired
		case strings.ContainsFunc(out, func(r rune) bool { return unicode.Is(unicode.Cc, r) || r == utf8.RuneError }):
			wantCode = validator.CodeInvalidCharacters
		case n < domain.PasswordMinLength:
			wantCode = validator.CodeMinLength
		case n > domain.PasswordMaxLength:
			wantCode = validator.CodeMaxLength
		}
		checkCode(t, "password", domain.ValidatePassword("password", out), wantCode, in, out)
		checkCode(t, "password", domain.ValidateLoginPassword("password", out), loginCode(out, domain.PasswordMaxLength), in, out)
	})
}

// loginCode is the code a login reports for a sanitized field: only a
// missing or overlong value fails, whatever else registration rejects.
func loginCode(out string, maxLength int) string {
	switch {
	case out == "":
		return validator.CodeRequired
	case utf8.RuneCountInString(out) > maxLength:
		return validator.CodeMaxLength
	}
	return ""
}

func checkCode(t *testing.T, field string, err error, wantCode, in, out string) {
	t.Helper()
	if wantCode == "" {
		if err != nil {
			t.Errorf("%s: input %q sanitized %q: got %v, want nil", field, in, out, err)
		}
		return
	}
	fe, ok := errors.AsType[*validator.FieldError](err)
	if !ok {
		t.Errorf("%s: input %q sanitized %q: got %v, want *validator.FieldError", field, in, out, err)
		return
	}
	if fe.Field != field || fe.Code != wantCode {
		t.Errorf("%s: input %q sanitized %q: got %s/%s, want %s/%s", field, in, out, fe.Field, fe.Code, field, wantCode)
	}
}
