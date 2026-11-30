//go:build unit

package password

import (
	"regexp"
	"testing"
)

// cheap keeps the tests fast.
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
	if got := NewHasher(cheap).Hash("correct horse battery staple"); !phc.MatchString(got) {
		t.Errorf("hash: got %q, want a PHC string under %+v", got, cheap)
	}
}

func TestHasher_Hash_NewSaltEachTime(t *testing.T) {
	t.Parallel()

	h := NewHasher(cheap)
	if a, b := h.Hash("same password"), h.Hash("same password"); a == b {
		t.Errorf("two hashes of one password are equal: %q", a)
	}
}
