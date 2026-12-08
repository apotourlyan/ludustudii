// Package leakcheck fails a test binary whose tests leave goroutines running.
// Every backend test package checks for them from its TestMain, through Run
// here or through testkit.Run, so a server, job runner or task that a test
// stops without waiting for fails the package. It imports nothing else from
// the module, so any test package can use it.
package leakcheck

import (
	"fmt"
	"io"
	"os"
	"testing"

	"go.uber.org/goleak"
)

// Run runs the tests, then checks for goroutines they left running (see
// Check), and returns the exit code. Call it from TestMain:
//
//	func TestMain(m *testing.M) {
//		os.Exit(leakcheck.Run(m))
//	}
func Run(m *testing.M) int {
	return Check(m.Run())
}

// Check returns code, the exit code of a test run, when it isn't 0. Otherwise
// it looks for goroutines other than the caller's that are still running,
// retrying briefly so that those already exiting can finish, and returns 1
// after printing their stacks to stderr, or 0 when there are none. Call it
// after the tests and everything shared between them have been shut down.
func Check(code int) int {
	return check(code, os.Stderr)
}

func check(code int, w io.Writer) int {
	if code != 0 {
		return code
	}
	if err := goleak.Find(); err != nil {
		_, _ = fmt.Fprintf(w, "leakcheck: tests passed but left goroutines running: %v\n", err)
		return 1
	}
	return 0
}
