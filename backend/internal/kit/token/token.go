// Package token makes opaque bearer tokens: random values given to the
// client, while the server stores only their hash, so a leaked table grants
// no access. Sessions use them now; email verification and password reset
// will too.
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// size is the number of random bytes in a token, before encoding.
const size = 32

// New returns a new token, 32 random bytes as base64url without padding, and
// hash, the SHA-256 of those bytes, which is what the server stores.
func New() (token string, hash []byte) {
	b := make([]byte, size)
	_, _ = rand.Read(b) // Never fails; see crypto/rand.Read.
	sum := sha256.Sum256(b)
	return base64.RawURLEncoding.EncodeToString(b), sum[:]
}
