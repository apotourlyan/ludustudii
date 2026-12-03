//go:build unit

package token

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

// A token's Value is 32 bytes as base64url without padding, its Hash is the
// SHA-256 of those bytes, and no two tokens are the same.
func TestNew(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}
	for range 100 {
		tok := New()
		if seen[tok.Value] {
			t.Fatalf("token repeated: %q", tok.Value)
		}
		seen[tok.Value] = true

		raw, err := base64.RawURLEncoding.Strict().DecodeString(tok.Value)
		if err != nil || len(raw) != 32 || len(tok.Value) != 43 {
			t.Fatalf("token %q: %d bytes, %v; want 32 bytes as 43 base64url characters", tok.Value, len(raw), err)
		}
		if sum := sha256.Sum256(raw); !bytes.Equal(tok.Hash, sum[:]) {
			t.Fatalf("hash of %q: got %x, want %x", tok.Value, tok.Hash, sum)
		}
	}
}

// Formatting or logging a Token whole shows [REDACTED], never its value.
func TestToken_Redacted(t *testing.T) {
	t.Parallel()

	tok := New()
	logged := func(newHandler func(*bytes.Buffer) slog.Handler) string {
		var buf bytes.Buffer
		slog.New(newHandler(&buf)).Info("issued", "token", tok)
		return buf.String()
	}
	for _, tt := range []struct{ name, got string }{
		{"%v", fmt.Sprintf("%v", tok)},
		{"%+v", fmt.Sprintf("%+v", tok)},
		{"%#v", fmt.Sprintf("%#v", tok)},
		{"%s", fmt.Sprintf("%s", tok)}, //nolint:staticcheck // The case checks the %s verb, not String.
		{"slog text", logged(func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) })},
		{"slog JSON", logged(func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) })},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if !strings.Contains(tt.got, "[REDACTED]") {
				t.Errorf("got %q, want [REDACTED]", tt.got)
			}
			if strings.Contains(tt.got, tok.Value) {
				t.Errorf("got %q, which contains the token's value", tt.got)
			}
		})
	}
}

// Parse accepts a value New made and finds the same Hash.
func TestParse(t *testing.T) {
	t.Parallel()

	for range 100 {
		want := New()
		got, ok := Parse(want.Value)
		if !ok {
			t.Fatalf("Parse(%q): rejected a value from New", want.Value)
		}
		if got.Value != want.Value || !bytes.Equal(got.Hash, want.Hash) {
			t.Fatalf("Parse(%q): got hash %x, want %x", want.Value, got.Hash, want.Hash)
		}
	}
}

// Parse rejects any value New couldn't have made.
func TestParse_Malformed(t *testing.T) {
	t.Parallel()

	value := New().Value
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	// The last of 43 characters carries 4 of the 256 bits and 2 unused ones:
	// flipping an unused bit decodes to the same bytes, but doesn't encode
	// back to the value.
	last := alphabet[strings.IndexByte(alphabet, value[42])^1]
	for _, tt := range []struct{ name, value string }{
		{"empty", ""},
		{"too short", value[:42]},
		{"too long", value + "A"},
		{"padding", value + "="},
		{"padding in place of the last character", value[:42] + "="},
		{"standard base64 +", "+" + value[1:]},
		{"standard base64 /", "/" + value[1:]},
		{"line break inside", value[:20] + "\n" + value[20:]},
		{"carriage return inside", value[:20] + "\r" + value[20:]},
		{"non-canonical last character", value[:42] + string(last)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got, ok := Parse(tt.value); ok || got.Value != "" || got.Hash != nil {
				t.Errorf("Parse(%q): got %v, %x; want rejected", tt.value, ok, got.Hash)
			}
		})
	}
}
