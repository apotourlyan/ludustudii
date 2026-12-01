//go:build unit

package contract

import (
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/sanitizer"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
)

func FuzzString(f *testing.F) {
	f.Add("  Cafe\u0301 ")
	f.Fuzz(func(t *testing.T, s string) {
		// encoding/json never produces invalid UTF-8
		s = strings.ToValidUTF8(s, "\uFFFD")
		out := sanitizer.String(s)
		if err := validator.Trimmed("f", out); err != nil {
			t.Errorf("%q: %v", out, err)
		}
		if err := validator.Normalized("f", out); err != nil {
			t.Errorf("%q: %v", out, err)
		}
		if sanitizer.String(out) != out {
			t.Errorf("not idempotent: %q", out)
		}
	})
}

func FuzzEmail(f *testing.F) {
	f.Add("  User@Example.COM ")
	f.Add("RENE\u0301@EXAMPLE.COM")
	f.Add("J\u030C@example.com") // lowercases to j + U+030C, which NFC composes
	f.Add("\u212A@example.com")  // Kelvin sign lowercases to k
	f.Fuzz(func(t *testing.T, s string) {
		// encoding/json never produces invalid UTF-8
		s = strings.ToValidUTF8(s, "\uFFFD")
		out := sanitizer.Email(s)
		if err := validator.Trimmed("f", out); err != nil {
			t.Errorf("%q: %v", out, err)
		}
		if err := validator.Normalized("f", out); err != nil {
			t.Errorf("%q: %v", out, err)
		}
		if err := validator.Lowercase("f", out); err != nil {
			t.Errorf("%q: %v", out, err)
		}
		if sanitizer.Email(out) != out {
			t.Errorf("not idempotent: %q", out)
		}
	})
}

func FuzzNormalize(f *testing.F) {
	f.Add("  Cafe\u0301 ")
	f.Fuzz(func(t *testing.T, s string) {
		s = strings.ToValidUTF8(s, "\uFFFD")
		out := sanitizer.Normalize(s)
		if err := validator.Normalized("f", out); err != nil {
			t.Errorf("%q: %v", out, err)
		}
		if sanitizer.Normalize(out) != out {
			t.Errorf("not idempotent: %q", out)
		}
	})
}
