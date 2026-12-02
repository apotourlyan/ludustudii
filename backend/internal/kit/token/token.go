// Package token makes opaque bearer tokens: random values given to the
// client, while the server stores only their hash, so a leaked table grants
// no access. Sessions use them now; email verification and password reset
// will too. A Token never prints its value.
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
)

// size is the number of random bytes in a token, before encoding.
const size = 32

// redacted is what a Token prints in place of its contents.
const redacted = "[REDACTED]"

// Token is an opaque bearer token: Value goes to the client, and only Hash,
// the SHA-256 of its random bytes, is stored.
//
// A Token is a secret, so it logs and formats as [REDACTED]: logging or
// printing one whole by accident never leaks it. Its value is read only
// through the Value field, on purpose.
type Token struct {
	Value string // base64url without padding of 32 random bytes
	Hash  []byte // SHA-256 of the 32 bytes
}

// New returns a new Token from 32 random bytes.
func New() Token {
	b := make([]byte, size)
	_, _ = rand.Read(b) // Never fails; see crypto/rand.Read.
	sum := sha256.Sum256(b)
	return Token{Value: base64.RawURLEncoding.EncodeToString(b), Hash: sum[:]}
}

// LogValue keeps slog from printing the token, which the JSON handler would
// otherwise do field by field.
func (Token) LogValue() slog.Value { return slog.StringValue(redacted) }

// String keeps %v, %+v and %s from printing the token.
func (Token) String() string { return redacted }

// GoString keeps %#v from printing the token.
func (Token) GoString() string { return redacted }
