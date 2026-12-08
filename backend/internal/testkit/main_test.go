//go:build unit || integration

package testkit

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	os.Exit(Run(m))
}
