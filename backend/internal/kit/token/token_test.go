//go:build unit

package token

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"testing"
)

// A token is 32 bytes as base64url without padding, its hash is the SHA-256
// of those bytes, and no two tokens are the same.
func TestNew(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}
	for range 100 {
		tok, hash := New()
		if seen[tok] {
			t.Fatalf("token repeated: %q", tok)
		}
		seen[tok] = true

		raw, err := base64.RawURLEncoding.Strict().DecodeString(tok)
		if err != nil || len(raw) != 32 || len(tok) != 43 {
			t.Fatalf("token %q: %d bytes, %v; want 32 bytes as 43 base64url characters", tok, len(raw), err)
		}
		if sum := sha256.Sum256(raw); !bytes.Equal(hash, sum[:]) {
			t.Fatalf("hash of %q: got %x, want %x", tok, hash, sum)
		}
	}
}
