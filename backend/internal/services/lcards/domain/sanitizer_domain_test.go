//go:build unit

package domain_test

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/apotourlyan/ludustudii/internal/kit/sanitizer"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
)

var sanitizedFields = []struct {
	field    string
	validate func(field, val string) error
	max      int
}{
	{"title", domain.ValidateTitle, domain.TitleMaxLength},
	{"description", domain.ValidateDescription, domain.DescriptionMaxLength},
}

func FuzzValidateSanitized(f *testing.F) {
	f.Add("")
	f.Add("   ")
	f.Add("\u00A0x\u00A0")
	f.Add("  Cafe\u0301 ")
	f.Add(strings.Repeat("\u00E9", 200))
	f.Add(strings.Repeat("\u00E9", 201))
	// 400 runes before NFC, 200 after
	f.Add(strings.Repeat("e\u0301", 200))
	f.Add(strings.Repeat("a", 2000))
	f.Add(strings.Repeat("a", 2001))
	f.Fuzz(func(t *testing.T, in string) {
		// encoding/json never produces invalid UTF-8
		in = strings.ToValidUTF8(in, "\uFFFD")
		out := sanitizer.String(in)
		for _, tc := range sanitizedFields {
			checkSanitized(t, tc.field, tc.validate, tc.max, in, out)
		}
	})
}

func checkSanitized(
	t *testing.T,
	field string,
	validate func(field, val string) error,
	max int,
	in, out string,
) {
	t.Helper()

	var wantCode string
	switch {
	case out == "":
		wantCode = validator.CodeRequired
	case utf8.RuneCountInString(out) > max:
		wantCode = validator.CodeMaxLength
	}

	err := validate(field, out)
	if wantCode == "" {
		if err != nil {
			t.Errorf("%s: input %q sanitized %q: got %v, want nil",
				field, in, out, err)
		}
		return
	}

	fe, ok := errors.AsType[*validator.FieldError](err)
	if !ok {
		t.Errorf("%s: input %q sanitized %q: got %v, want *validator.FieldError",
			field, in, out, err)
		return
	}
	if fe.Field != field {
		t.Errorf("%s: input %q sanitized %q: field got %q, want %q",
			field, in, out, fe.Field, field)
	}
	if fe.Code != wantCode {
		t.Errorf("%s: input %q sanitized %q: code got %q, want %q",
			field, in, out, fe.Code, wantCode)
	}
}

func FuzzValidateCursor(f *testing.F) {
	f.Add("")
	f.Add("01a1730e-199d-7f9f-b59d-3bcd6f84066c")
	f.Add("01A1730E-199D-7F9F-B59D-3BCD6F84066C")
	f.Add("01a1730e-199d-4f9f-b59d-3bcd6f84066c")
	f.Add("opaque:invalid")
	f.Add(" cursor ")
	f.Fuzz(func(t *testing.T, in string) {
		out := strings.ToLower(in)
		err := domain.ValidateCursor("cursor", out)
		if validator.OrEmpty(validator.UUID7)("cursor", out) == nil {
			if err != nil {
				t.Fatalf("canonical internal token rejected: %v", err)
			}
			return
		}
		fe, ok := errors.AsType[*validator.FieldError](err)
		if !ok || fe.Field != "cursor" || fe.Code != domain.CodeInvalidCursor {
			t.Fatalf("invalid token: got %v, want cursor/invalid_cursor", err)
		}
	})
}
