//go:build unit

package leakcheck

import (
	"bytes"
	"strings"
	"testing"
)

func TestCheck_ReturnsFailedCodeWithoutChecking(t *testing.T) {
	stop := leak()
	defer stop()

	var out bytes.Buffer
	if got := check(3, &out); got != 3 {
		t.Errorf("check(3) = %d, want 3", got)
	}
	if out.Len() != 0 {
		t.Errorf("output = %q, want none", out.String())
	}
}

func TestCheck_PassesWithoutLeaks(t *testing.T) {
	var out bytes.Buffer
	if got := check(0, &out); got != 0 {
		t.Errorf("check(0) = %d, want 0; output:\n%s", got, out.String())
	}
}

func TestCheck_FailsWithLeakedStack(t *testing.T) {
	stop := leak()
	defer stop()

	var out bytes.Buffer
	if got := check(0, &out); got != 1 {
		t.Fatalf("check(0) = %d, want 1", got)
	}
	if !strings.Contains(out.String(), "leakcheck.leak.func1") {
		t.Errorf("output doesn't show the leaked goroutine's stack:\n%s",
			out.String())
	}
}

// leak starts a goroutine that runs until the returned function is called,
// which waits for it to end.
func leak() (stop func()) {
	release := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-release
	}()
	return func() {
		close(release)
		<-done
	}
}
