// Package password hashes and verifies passwords with argon2id, stored in the
// PHC string format:
//
//	$argon2id$v=19$m=19456,t=2,p=1$<salt>$<key>
//
// The salt and key are standard base64 without padding. A Hasher runs at most
// a fixed number of hashes and verifications at once, since each costs memory
// and CPU. It is the only package that uses golang.org/x/crypto.
package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Bounds for Params, which keep the configuration sane. Verify applies them to
// stored hashes too (see parse).
const (
	MinMemory     = 8       // KiB per lane, times Parallelism
	MaxMemory     = 1 << 22 // KiB, 4 GiB
	MaxIterations = 1 << 10
	MinSaltLength = 8
	MaxSaltLength = 64
	MinKeyLength  = 16
	MaxKeyLength  = 64
)

// ErrMalformedHash reports a stored hash that isn't an argon2id PHC string
// this package accepts.
var ErrMalformedHash = errors.New("malformed argon2id hash")

// Params are the argon2id cost parameters and the salt and key sizes.
type Params struct {
	Memory      uint32 // KiB
	Iterations  uint32
	Parallelism uint8
	SaltLength  uint32 // bytes
	KeyLength   uint32 // bytes
}

// Validate reports every parameter outside its bounds: memory from
// MinMemory per lane to MaxMemory KiB, 1 to MaxIterations iterations,
// parallelism of at least 1, and salt and key lengths within their bounds.
func (p Params) Validate() error {
	var errs []error
	if p.Parallelism < 1 {
		errs = append(errs, errors.New("parallelism must be at least 1"))
	}
	if minMemory := MinMemory * max(uint32(p.Parallelism), 1); p.Memory < minMemory || p.Memory > MaxMemory {
		errs = append(errs, fmt.Errorf("memory must be %d to %d KiB, got %d", minMemory, MaxMemory, p.Memory))
	}
	if p.Iterations < 1 || p.Iterations > MaxIterations {
		errs = append(errs, fmt.Errorf("iterations must be 1 to %d, got %d", MaxIterations, p.Iterations))
	}
	if p.SaltLength < MinSaltLength || p.SaltLength > MaxSaltLength {
		errs = append(errs, fmt.Errorf("salt length must be %d to %d bytes, got %d", MinSaltLength, MaxSaltLength, p.SaltLength))
	}
	if p.KeyLength < MinKeyLength || p.KeyLength > MaxKeyLength {
		errs = append(errs, fmt.Errorf("key length must be %d to %d bytes, got %d", MinKeyLength, MaxKeyLength, p.KeyLength))
	}
	return errors.Join(errs...)
}

// Hasher hashes passwords under configured parameters and verifies them
// against stored hashes, with at most a fixed number of either running at
// once. A caller past the cap waits for a slot or for its context to end. It
// also holds a dummy hash, which VerifyDummy verifies against for a caller
// with no stored hash. A Hasher is safe for concurrent use.
type Hasher struct {
	params Params
	slots  chan struct{}
	dummy  string
}

// NewHasher returns a Hasher for p that runs at most concurrency hashes at
// once. It reports the error of p.Validate and a concurrency below 1, joined
// when both fail. Once they pass, it makes the Hasher's dummy hash: the PHC
// string of a random password nobody knows, under p with a random salt.
func NewHasher(p Params, concurrency int) (*Hasher, error) {
	var errs []error
	if err := p.Validate(); err != nil {
		errs = append(errs, fmt.Errorf("validate argon2id params: %w", err))
	}
	if concurrency < 1 {
		errs = append(errs, fmt.Errorf("validate concurrency: must be at least 1, got %d", concurrency))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &Hasher{params: p, slots: make(chan struct{}, concurrency), dummy: compute(p, rand.Text())}, nil
}

// Hash returns the PHC string of password under the Hasher's parameters,
// with a new random salt. It waits for a free slot first, and returns an
// error wrapping ctx.Err() if ctx ends before one frees.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	if err := h.acquire(ctx); err != nil {
		return "", err
	}
	defer h.release()

	return compute(h.params, password), nil
}

// Verify reports whether password matches the PHC string encoded, under the
// parameters encoded records rather than the Hasher's, comparing the keys in
// constant time. Like Hash, it waits for a free slot first, and returns an
// error wrapping ctx.Err() if ctx ends before one frees. A hash this package
// doesn't accept returns an error wrapping ErrMalformedHash.
func (h *Hasher) Verify(ctx context.Context, password, encoded string) (bool, error) {
	if err := h.acquire(ctx); err != nil {
		return false, err
	}
	defer h.release()

	stored, err := parse(encoded)
	if err != nil {
		return false, err
	}
	p := stored.params
	key := argon2.IDKey([]byte(password), stored.salt, p.Iterations, p.Memory, p.Parallelism, p.KeyLength)
	return subtle.ConstantTimeCompare(key, stored.key) == 1, nil
}

// NeedsRehash reports whether encoded was made with parameters other than
// the Hasher's (memory, iterations, parallelism, salt or key length), so a
// caller that has just verified a password against it should store a new
// hash. A hash this package doesn't accept needs a rehash too. NeedsRehash
// only parses encoded, which is cheap, so it takes no slot.
func (h *Hasher) NeedsRehash(encoded string) bool {
	stored, err := parse(encoded)
	return err != nil || stored.params != h.params
}

// VerifyDummy verifies password against the Hasher's dummy hash, for a
// caller with no stored hash to check, such as a login for an unknown email,
// so that it takes as long as one with a stored hash. It goes through Verify,
// taking a slot and doing the same parsing and argon2id work, and returns
// only Verify's error: in practice, one wrapping ctx.Err() if ctx ends
// before a slot frees.
func (h *Hasher) VerifyDummy(ctx context.Context, password string) error {
	_, err := h.Verify(ctx, password, h.dummy)
	return err
}

// acquire takes a slot, or returns an error wrapping ctx.Err() if ctx ends
// first.
func (h *Hasher) acquire(ctx context.Context) error {
	select {
	case h.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for a hashing slot: %w", ctx.Err())
	}
}

// release frees the slot acquire took.
func (h *Hasher) release() {
	<-h.slots
}

// b64 is strict: it rejects nonzero trailing bits, so each salt and key has
// one encoding.
var b64 = base64.RawStdEncoding.Strict()

// parsedHash is a parsed PHC string.
type parsedHash struct {
	params Params
	salt   []byte
	key    []byte
}

// compute returns the PHC string of password under p, with a new random salt,
// without taking a slot.
func compute(p Params, password string) string {
	salt := make([]byte, p.SaltLength)
	_, _ = rand.Read(salt) // Never fails; see crypto/rand.Read.
	key := argon2.IDKey([]byte(password), salt, p.Iterations, p.Memory, p.Parallelism, p.KeyLength)
	return encode(p, salt, key)
}

func encode(p Params, salt, key []byte) string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.Memory, p.Iterations, p.Parallelism,
		b64.EncodeToString(salt), b64.EncodeToString(key))
}

// parse accepts only the canonical form encode writes: the five fields in
// order, decimal numbers without signs or leading zeros, and strict base64,
// so parsing then encoding a hash gives it back unchanged.
//
// Every parameter, the salt and key lengths included, must also be within the
// bounds of Params.Validate. They reject nonsense in a stored hash, such as a
// memory cost that would exhaust the server. They are not a policy for
// stored hashes: tightening them in code would make existing hashes
// unreadable, locking their owners out.
func parse(encoded string) (parsedHash, error) {
	fields := strings.Split(encoded, "$")
	if len(fields) != 6 || fields[0] != "" {
		return parsedHash{}, fmt.Errorf("%w: want 5 fields", ErrMalformedHash)
	}
	if fields[1] != "argon2id" {
		return parsedHash{}, fmt.Errorf("%w: algorithm %q", ErrMalformedHash, fields[1])
	}
	if fields[2] != "v="+strconv.Itoa(argon2.Version) {
		return parsedHash{}, fmt.Errorf("%w: version %q", ErrMalformedHash, fields[2])
	}
	params := strings.Split(fields[3], ",")
	if len(params) != 3 {
		return parsedHash{}, fmt.Errorf("%w: want parameters m, t and p", ErrMalformedHash)
	}
	m, errM := parseParam(params[0], "m=", 32)
	t, errT := parseParam(params[1], "t=", 32)
	p, errP := parseParam(params[2], "p=", 8)
	if err := errors.Join(errM, errT, errP); err != nil {
		return parsedHash{}, err
	}
	salt, errS := b64.DecodeString(fields[4])
	key, errK := b64.DecodeString(fields[5])
	// The decoder skips line breaks even when strict, so the decoded bytes
	// must encode back to exactly what was stored.
	if errS != nil || errK != nil ||
		b64.EncodeToString(salt) != fields[4] || b64.EncodeToString(key) != fields[5] {
		return parsedHash{}, fmt.Errorf("%w: salt or key is not canonical base64", ErrMalformedHash)
	}
	h := parsedHash{
		params: Params{
			Memory:      uint32(m),         // #nosec G115 -- Parsed with a 32-bit limit.
			Iterations:  uint32(t),         // #nosec G115 -- Parsed with a 32-bit limit.
			Parallelism: uint8(p),          // #nosec G115 -- Parsed with an 8-bit limit.
			SaltLength:  uint32(len(salt)), // #nosec G115 -- Decoded from a string shorter than a uint32 can count.
			KeyLength:   uint32(len(key)),  // #nosec G115 -- Decoded from a string shorter than a uint32 can count.
		},
		salt: salt,
		key:  key,
	}
	if err := h.params.Validate(); err != nil {
		return parsedHash{}, fmt.Errorf("%w: %w", ErrMalformedHash, err)
	}
	return h, nil
}

// parseParam parses "<prefix><n>", where n is a canonical decimal that fits
// in bits.
func parseParam(s, prefix string, bits int) (uint64, error) {
	digits, ok := strings.CutPrefix(s, prefix)
	if !ok {
		return 0, fmt.Errorf("%w: want parameter %q", ErrMalformedHash, prefix)
	}
	n, err := strconv.ParseUint(digits, 10, bits)
	if err != nil || strconv.FormatUint(n, 10) != digits {
		return 0, fmt.Errorf("%w: parameter %q is not a canonical number", ErrMalformedHash, prefix)
	}
	return n, nil
}
