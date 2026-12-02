//go:build unit

package password

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
)

// cheap keeps the tests fast; production parameters are tested only for
// being the default (internal/infra/env).
var cheap = Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}

func TestEncode(t *testing.T) {
	t.Parallel()

	got := encode(cheap, []byte("somesaltsomesalt"), []byte("0123456789abcdef0123456789abcdef"))
	const want = "$argon2id$v=19$m=64,t=1,p=1$c29tZXNhbHRzb21lc2FsdA$MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY"
	if got != want {
		t.Errorf("encode: got %q, want %q", got, want)
	}
}

func TestHasher_Hash(t *testing.T) {
	t.Parallel()

	// The Hasher's parameters, a 16-byte salt and a 32-byte key.
	phc := regexp.MustCompile(`^\$argon2id\$v=19\$m=64,t=1,p=1\$[A-Za-z0-9+/]{22}\$[A-Za-z0-9+/]{43}$`)
	if got := hash(t, newHasher(t, cheap, 1), "correct horse battery staple"); !phc.MatchString(got) {
		t.Errorf("hash: got %q, want a PHC string under %+v", got, cheap)
	}
}

func TestHasher_Hash_NewSaltEachTime(t *testing.T) {
	t.Parallel()

	h := newHasher(t, cheap, 1)
	if a, b := hash(t, h, "same password"), hash(t, h, "same password"); a == b {
		t.Errorf("two hashes of one password are equal: %q", a)
	}
}

func TestNewHasher_Invalid(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name        string
		params      Params
		concurrency int
		want        []string
	}{
		{name: "params", params: Params{}, concurrency: 1, want: []string{"validate argon2id params: "}},
		{name: "concurrency", params: cheap, concurrency: 0, want: []string{"validate concurrency: must be at least 1, got 0"}},
		{name: "both", params: Params{}, concurrency: 0, want: []string{"validate argon2id params: ", "validate concurrency: "}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h, err := NewHasher(tt.params, tt.concurrency)
			if err == nil {
				t.Fatalf("new hasher: got %v, want an error", h)
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("new hasher: got %q, want it to mention %q", err, want)
				}
			}
		})
	}
}

// With every slot taken, a caller whose context ends gets its error without
// hashing, and a caller succeeds once a slot frees. The slots are filled
// directly, so nothing depends on timing.
func TestHasher_Hash_WaitsForASlot(t *testing.T) {
	t.Parallel()

	const concurrency = 2
	h := newHasher(t, cheap, concurrency)
	for range concurrency {
		h.slots <- struct{}{}
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got, err := h.Hash(ctx, "correct horse battery staple")
	if !errors.Is(err, context.Canceled) || got != "" {
		t.Errorf("hash with every slot taken: got %q, %v, want no hash and context.Canceled", got, err)
	}
	if n := len(h.slots); n != concurrency {
		t.Errorf("slots taken after a cancelled hash: got %d, want %d", n, concurrency)
	}

	<-h.slots
	if _, err := h.Hash(t.Context(), "correct horse battery staple"); err != nil {
		t.Errorf("hash after a slot freed: %v", err)
	}
}

// Each hash releases its slot, so hashes in a row never wait, however many
// there are.
func TestHasher_Hash_ReleasesTheSlot(t *testing.T) {
	t.Parallel()

	const concurrency = 2
	h := newHasher(t, cheap, concurrency)
	for i := range concurrency + 1 {
		hash(t, h, "correct horse battery staple")
		if n := len(h.slots); n != 0 {
			t.Fatalf("slots taken after hash %d: got %d, want 0", i+1, n)
		}
	}
}

// A known vector pins the format Verify reads: the same password, salt and
// parameters always give this key.
const (
	knownSalt = "c29tZXNhbHRzb21lc2FsdA"                      // "somesaltsomesalt"
	knownKey  = "55PWTvddWPUD1GMbKxSff4ASfF85k9ibHJt4HlHQtBM" // 32 bytes
	known     = "$argon2id$v=19$m=64,t=1,p=1$" + knownSalt + "$" + knownKey
)

func TestHasher_Verify(t *testing.T) {
	t.Parallel()

	h := newHasher(t, cheap, 1)
	for _, pw := range []string{"correct horse battery staple", "  spaces around  ", "Café \U0001F600", ""} {
		encoded := hash(t, h, pw)
		if ok := verify(t, h, pw, encoded); !ok {
			t.Errorf("verify %q against its own hash: got false, want true", pw)
		}
	}

	encoded := hash(t, h, "the right password")
	for _, pw := range []string{"the wrong password", "the right password ", "The right password", ""} {
		if ok := verify(t, h, pw, encoded); ok {
			t.Errorf("verify %q against another password's hash: got true, want false", pw)
		}
	}
}

// Verify reads the parameters from the stored hash, not the Hasher's, so
// hashes made under earlier parameters keep working.
func TestHasher_Verify_StoredParameters(t *testing.T) {
	t.Parallel()

	stronger := cheap
	stronger.Iterations, stronger.KeyLength = 2, 64
	h := newHasher(t, stronger, 1)
	if ok := verify(t, h, "password", known); !ok {
		t.Errorf("verify the known vector: got false, want true")
	}
	if ok := verify(t, h, "Password", known); ok {
		t.Errorf("verify a wrong password against the known vector: got true, want false")
	}
}

func TestHasher_Verify_Malformed(t *testing.T) {
	t.Parallel()

	const salt, key = knownSalt, knownKey
	for _, tt := range []struct{ name, encoded string }{
		{"empty", ""},
		{"no leading dollar", "argon2id$v=19$m=64,t=1,p=1$" + salt + "$" + key},
		{"too few fields", "$argon2id$v=19$m=64,t=1,p=1$" + salt},
		{"too many fields", known + "$extra"},
		{"trailing dollar", known + "$"},
		{"argon2i", "$argon2i$v=19$m=64,t=1,p=1$" + salt + "$" + key},
		{"argon2d", "$argon2d$v=19$m=64,t=1,p=1$" + salt + "$" + key},
		{"bcrypt", "$2b$10$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234"},
		{"version 16", "$argon2id$v=16$m=64,t=1,p=1$" + salt + "$" + key},
		{"no version", "$argon2id$m=64,t=1,p=1$" + salt + "$" + key + "$x"},
		{"parameters out of order", "$argon2id$v=19$t=1,m=64,p=1$" + salt + "$" + key},
		{"missing parameter", "$argon2id$v=19$m=64,t=1$" + salt + "$" + key},
		{"extra parameter", "$argon2id$v=19$m=64,t=1,p=1,k=1$" + salt + "$" + key},
		{"spaces in parameters", "$argon2id$v=19$m=64, t=1, p=1$" + salt + "$" + key},
		{"leading zero", "$argon2id$v=19$m=064,t=1,p=1$" + salt + "$" + key},
		{"plus sign", "$argon2id$v=19$m=+64,t=1,p=1$" + salt + "$" + key},
		{"negative", "$argon2id$v=19$m=64,t=-1,p=1$" + salt + "$" + key},
		{"empty value", "$argon2id$v=19$m=,t=1,p=1$" + salt + "$" + key},
		{"not a number", "$argon2id$v=19$m=lots,t=1,p=1$" + salt + "$" + key},
		{"memory overflows uint32", "$argon2id$v=19$m=4294967296,t=1,p=1$" + salt + "$" + key},
		{"parallelism overflows uint8", "$argon2id$v=19$m=4096,t=1,p=256$" + salt + "$" + key},
		{"zero iterations", "$argon2id$v=19$m=64,t=0,p=1$" + salt + "$" + key},
		{"zero parallelism", "$argon2id$v=19$m=64,t=1,p=0$" + salt + "$" + key},
		{"memory below the minimum per lane", "$argon2id$v=19$m=15,t=1,p=2$" + salt + "$" + key},
		{"memory over the maximum", "$argon2id$v=19$m=4194305,t=1,p=1$" + salt + "$" + key},
		{"iterations over the maximum", "$argon2id$v=19$m=64,t=1025,p=1$" + salt + "$" + key},
		{"salt with padding", "$argon2id$v=19$m=64,t=1,p=1$" + salt + "==$" + key},
		{"key in base64url", "$argon2id$v=19$m=64,t=1,p=1$" + salt + "$-_" + key[2:]},
		{"salt not base64", "$argon2id$v=19$m=64,t=1,p=1$not*base64$" + key},
		{"salt too short", "$argon2id$v=19$m=64,t=1,p=1$c2FsdA$" + key},
		{"empty salt", "$argon2id$v=19$m=64,t=1,p=1$$" + key},
		{"key too short", "$argon2id$v=19$m=64,t=1,p=1$" + salt + "$a2V5"},
		{"empty key", "$argon2id$v=19$m=64,t=1,p=1$" + salt + "$"},
		{"line break in key", "$argon2id$v=19$m=64,t=1,p=1$" + salt + "$" + key[:20] + "\n" + key[20:]},
		{"line break in salt", "$argon2id$v=19$m=64,t=1,p=1$" + salt[:10] + "\r\n" + salt[10:] + "$" + key},
		{"nonzero trailing bits", "$argon2id$v=19$m=64,t=1,p=1$c29tZXNhbHRzb21lc2FsdB$" + key},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ok, err := newHasher(t, cheap, 1).Verify(t.Context(), "password", tt.encoded)
			if ok || !errors.Is(err, ErrMalformedHash) {
				t.Errorf("verify %q: got %v, %v; want false, ErrMalformedHash", tt.encoded, ok, err)
			}
		})
	}
}

// Verify takes a slot like Hash: with every slot taken, a caller whose
// context ends gets its error without verifying, and a caller succeeds once
// a slot frees.
func TestHasher_Verify_WaitsForASlot(t *testing.T) {
	t.Parallel()

	h := newHasher(t, cheap, 1)
	h.slots <- struct{}{}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if ok, err := h.Verify(ctx, "password", known); ok || !errors.Is(err, context.Canceled) {
		t.Errorf("verify with every slot taken: got %v, %v; want false, context.Canceled", ok, err)
	}
	if n := len(h.slots); n != 1 {
		t.Errorf("slots taken after a cancelled verify: got %d, want 1", n)
	}

	<-h.slots
	if ok := verify(t, h, "password", known); !ok {
		t.Error("verify after a slot freed: got false, want true")
	}
	if n := len(h.slots); n != 0 {
		t.Errorf("slots taken after verify: got %d, want 0", n)
	}
}

// NewHasher makes a dummy hash that parses with the Hasher's parameters, from
// a random password and salt, so each Hasher's differs.
func TestNewHasher_DummyHash(t *testing.T) {
	t.Parallel()

	h := newHasher(t, cheap, 1)
	got, err := parse(h.dummy)
	if err != nil {
		t.Fatalf("parse the dummy hash %q: %v", h.dummy, err)
	}
	if got.params != cheap {
		t.Errorf("params: got %+v, want %+v", got.params, cheap)
	}
	if other := newHasher(t, cheap, 1).dummy; other == h.dummy {
		t.Errorf("two Hashers made the same dummy hash %q", other)
	}
}

// VerifyDummy succeeds for any password and releases its slot.
func TestHasher_VerifyDummy(t *testing.T) {
	t.Parallel()

	h := newHasher(t, cheap, 1)
	for _, pw := range []string{"correct horse battery staple", "  spaces around  ", "Café \U0001F600", ""} {
		if err := h.VerifyDummy(t.Context(), pw); err != nil {
			t.Errorf("verify %q against the dummy hash: %v", pw, err)
		}
		if n := len(h.slots); n != 0 {
			t.Errorf("slots taken after verifying %q: got %d, want 0", pw, n)
		}
	}
}

// VerifyDummy takes a slot like Verify: with every slot taken, a caller
// whose context ends gets its error, and a caller succeeds once a slot
// frees.
func TestHasher_VerifyDummy_WaitsForASlot(t *testing.T) {
	t.Parallel()

	h := newHasher(t, cheap, 1)
	h.slots <- struct{}{}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := h.VerifyDummy(ctx, "password"); !errors.Is(err, context.Canceled) {
		t.Errorf("verify the dummy hash with every slot taken: got %v, want context.Canceled", err)
	}
	if n := len(h.slots); n != 1 {
		t.Errorf("slots taken after a cancelled verify: got %d, want 1", n)
	}

	<-h.slots
	if err := h.VerifyDummy(t.Context(), "password"); err != nil {
		t.Errorf("verify the dummy hash after a slot freed: %v", err)
	}
}

// NeedsRehash is false for a hash the Hasher made and true when any one
// parameter differs.
func TestHasher_NeedsRehash(t *testing.T) {
	t.Parallel()

	h := newHasher(t, cheap, 1)
	if h.NeedsRehash(hash(t, h, "correct horse battery staple")) {
		t.Error("needs rehash of the Hasher's own hash: got true, want false")
	}

	for _, tt := range []struct {
		name   string
		change func(*Params)
	}{
		{"memory", func(p *Params) { p.Memory = 128 }},
		{"iterations", func(p *Params) { p.Iterations = 2 }},
		{"parallelism", func(p *Params) { p.Parallelism, p.Memory = 2, 64 }},
		{"salt length", func(p *Params) { p.SaltLength = 32 }},
		{"key length", func(p *Params) { p.KeyLength = 64 }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			other := cheap
			tt.change(&other)
			encoded := hash(t, newHasher(t, other, 1), "correct horse battery staple")
			if !h.NeedsRehash(encoded) {
				t.Errorf("needs rehash of a hash under %+v by a Hasher under %+v: got false, want true", other, cheap)
			}
		})
	}
}

// A hash this package doesn't accept needs a rehash, so the answer is safe
// even for a hash Verify would have rejected.
func TestHasher_NeedsRehash_Malformed(t *testing.T) {
	t.Parallel()

	h := newHasher(t, cheap, 1)
	for _, encoded := range []string{"", "$argon2id$v=19$m=064,t=1,p=1$" + knownSalt + "$" + knownKey, "$argon2i$v=19$m=64,t=1,p=1$" + knownSalt + "$" + knownKey} {
		if !h.NeedsRehash(encoded) {
			t.Errorf("needs rehash of %q: got false, want true", encoded)
		}
	}
}

// NeedsRehash only parses, so it answers with every slot taken.
func TestHasher_NeedsRehash_TakesNoSlot(t *testing.T) {
	t.Parallel()

	h := newHasher(t, cheap, 1)
	h.slots <- struct{}{}
	if h.NeedsRehash(known) {
		t.Error("needs rehash of the known vector under its own parameters: got true, want false")
	}
}

// Changing the parameters keeps old hashes working: a hash made under older,
// still valid parameters verifies with a Hasher configured differently, and
// that Hasher reports it needs a rehash.
func TestHasher_ChangedParameters(t *testing.T) {
	t.Parallel()

	older := newHasher(t, cheap, 1)
	newer := cheap
	newer.Memory, newer.Iterations, newer.SaltLength, newer.KeyLength = 128, 2, 32, 64
	h := newHasher(t, newer, 1)

	encoded := hash(t, older, "correct horse battery staple")
	if !verify(t, h, "correct horse battery staple", encoded) {
		t.Error("verify an older hash with the newer Hasher: got false, want true")
	}
	if !h.NeedsRehash(encoded) {
		t.Error("needs rehash of an older hash by the newer Hasher: got false, want true")
	}
	if rehashed := hash(t, h, "correct horse battery staple"); h.NeedsRehash(rehashed) {
		t.Errorf("needs rehash of the newer Hasher's own hash %q: got true, want false", rehashed)
	}
}

// What Hash writes, parse reads back with the Hasher's parameters, and
// encoding the parsed hash gives the same string.
func TestParse_RoundTrip(t *testing.T) {
	t.Parallel()

	encoded := hash(t, newHasher(t, cheap, 1), "correct horse battery staple")
	got, err := parse(encoded)
	if err != nil {
		t.Fatalf("parse %q: %v", encoded, err)
	}
	if got.params != cheap {
		t.Errorf("params: got %+v, want %+v", got.params, cheap)
	}
	if again := encode(got.params, got.salt, got.key); again != encoded {
		t.Errorf("encode the parsed hash: got %q, want %q", again, encoded)
	}
}

// FuzzParse checks that parse never panics, that every error wraps
// ErrMalformedHash, and that whatever it accepts is within bounds and
// canonical: encoding the parsed hash gives back the input.
func FuzzParse(f *testing.F) {
	f.Add(known)
	f.Add("$argon2id$v=19$m=19456,t=2,p=1$" + knownSalt + "$" + knownKey)
	f.Add("$argon2id$v=19$m=064,t=1,p=1$" + knownSalt + "$" + knownKey)
	f.Add("$argon2i$v=19$m=64,t=1,p=1$$")
	f.Add("$$$$$")
	f.Add("")
	f.Fuzz(func(t *testing.T, encoded string) {
		h, err := parse(encoded)
		if err != nil {
			if !errors.Is(err, ErrMalformedHash) {
				t.Fatalf("parse %q: error does not wrap ErrMalformedHash: %v", encoded, err)
			}
			return
		}
		if err := h.params.Validate(); err != nil {
			t.Fatalf("parse %q: accepted parameters out of bounds %+v: %v", encoded, h.params, err)
		}
		if got := encode(h.params, h.salt, h.key); got != encoded {
			t.Fatalf("parse %q: not canonical, encodes back as %q", encoded, got)
		}
	})
}

func TestParams_Validate(t *testing.T) {
	t.Parallel()

	with := func(change func(*Params)) Params {
		p := cheap
		change(&p)
		return p
	}
	for _, tt := range []struct {
		name    string
		params  Params
		wantErr string
	}{
		{name: "smallest", params: Params{Memory: MinMemory, Iterations: 1, Parallelism: 1, SaltLength: MinSaltLength, KeyLength: MinKeyLength}},
		{name: "largest", params: Params{Memory: MaxMemory, Iterations: MaxIterations, Parallelism: 255, SaltLength: MaxSaltLength, KeyLength: MaxKeyLength}},
		{name: "no lanes", params: with(func(p *Params) { p.Parallelism = 0 }), wantErr: "parallelism"},
		{name: "memory below the minimum per lane", params: with(func(p *Params) { p.Parallelism, p.Memory = 4, 4*MinMemory-1 }), wantErr: "memory"},
		{name: "memory over the maximum", params: with(func(p *Params) { p.Memory = MaxMemory + 1 }), wantErr: "memory"},
		{name: "no iterations", params: with(func(p *Params) { p.Iterations = 0 }), wantErr: "iterations"},
		{name: "iterations over the maximum", params: with(func(p *Params) { p.Iterations = MaxIterations + 1 }), wantErr: "iterations"},
		{name: "salt too short", params: with(func(p *Params) { p.SaltLength = MinSaltLength - 1 }), wantErr: "salt length"},
		{name: "salt too long", params: with(func(p *Params) { p.SaltLength = MaxSaltLength + 1 }), wantErr: "salt length"},
		{name: "key too short", params: with(func(p *Params) { p.KeyLength = MinKeyLength - 1 }), wantErr: "key length"},
		{name: "key too long", params: with(func(p *Params) { p.KeyLength = MaxKeyLength + 1 }), wantErr: "key length"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.params.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("validate %+v: %v", tt.params, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("validate %+v: got %v, want an error about %s", tt.params, err, tt.wantErr)
			}
		})
	}
}

// Validate reports every parameter outside its bounds, not only the first.
func TestParams_Validate_ReportsEvery(t *testing.T) {
	t.Parallel()

	err := Params{}.Validate()
	for _, want := range []string{"parallelism", "memory", "iterations", "salt length", "key length"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("validate zero params: got %v, want an error about %s", err, want)
		}
	}
}

func newHasher(t *testing.T, p Params, concurrency int) *Hasher {
	t.Helper()
	h, err := NewHasher(p, concurrency)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// verify reports whether password matches encoded under h, failing the test
// on an error.
func verify(t *testing.T, h *Hasher, password, encoded string) bool {
	t.Helper()
	ok, err := h.Verify(t.Context(), password, encoded)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// hash returns h's hash of password, failing the test on an error.
func hash(t *testing.T, h *Hasher, password string) string {
	t.Helper()
	got, err := h.Hash(t.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
