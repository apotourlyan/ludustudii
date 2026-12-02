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
