//go:build unit

package password

import (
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
	if got := newHasher(t, cheap).Hash("correct horse battery staple"); !phc.MatchString(got) {
		t.Errorf("hash: got %q, want a PHC string under %+v", got, cheap)
	}
}

func TestHasher_Hash_NewSaltEachTime(t *testing.T) {
	t.Parallel()

	h := newHasher(t, cheap)
	if a, b := h.Hash("same password"), h.Hash("same password"); a == b {
		t.Errorf("two hashes of one password are equal: %q", a)
	}
}

func TestNewHasher_InvalidParams(t *testing.T) {
	t.Parallel()

	if _, err := NewHasher(Params{}); err == nil {
		t.Error("expected an error for zero parameters")
	}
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

func newHasher(t *testing.T, p Params) *Hasher {
	t.Helper()
	h, err := NewHasher(p)
	if err != nil {
		t.Fatal(err)
	}
	return h
}
