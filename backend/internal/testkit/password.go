package testkit

import (
	"runtime"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit/password"
)

// Hasher returns a password hasher with parameters cheap enough to keep tests
// fast, and a slot per CPU so a test never waits for one. It fails the test
// if the hasher can't be built.
func Hasher(t *testing.T) *password.Hasher {
	t.Helper()
	h, err := password.NewHasher(password.Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}, runtime.NumCPU())
	if err != nil {
		t.Fatal(err)
	}
	return h
}
