// Package token makes opaque bearer tokens: random values given to the
// client, while the server stores only their hash, so a leaked table grants
// no access. Sessions use them now; email verification and password reset
// will too. A token a client sends back is checked with Parse, which finds
// its Hash. A Token never prints its value.
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
)

// size is the number of random bytes in a token, before encoding.
const size = 32

// encoding is a token's encoding: base64url without padding, rejecting
// nonzero trailing bits.
var encoding = base64.RawURLEncoding.Strict()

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
	return Token{Value: encoding.EncodeToString(b), Hash: sum[:]}
}

// Parse returns the Token for value, with its Hash, and false when value
// isn't one New could have made: base64url without padding of exactly 32
// bytes. The decoder skips line breaks, so value must also encode back to
// itself.
func Parse(value string) (Token, bool) {
	b, err := encoding.DecodeString(value)
	if err != nil || len(b) != size || encoding.EncodeToString(b) != value {
		return Token{}, false
	}
	sum := sha256.Sum256(b)
	return Token{Value: value, Hash: sum[:]}, true
}

// LogValue keeps slog from printing the token, which the JSON handler would
// otherwise do field by field.
func (Token) LogValue() slog.Value { return slog.StringValue(redacted) }

// String keeps %v, %+v and %s from printing the token.
func (Token) String() string { return redacted }

// GoString keeps %#v from printing the token.
func (Token) GoString() string { return redacted }
