//go:build unit || integration

package logging

import (
	"os"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/testkit/leakcheck"
)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Run(m))
}
