// SPDX-License-Identifier: GPL-2.0-only

package app

import (
	"os"
	"testing"

	"github.com/rm4n0s/tube/internal/core/nstest"
	"github.com/rm4n0s/tube/internal/core/sandbox"
	"github.com/rm4n0s/tube/internal/core/sandbox/sandboxtest"
)

// TestMain on Linux: the test binary is also the keeper and the application of the tests.
func TestMain(m *testing.M) {
	if sandbox.IsKeeper() {
		os.Exit(sandbox.KeeperMain())
	}
	sandboxtest.HandleProbe()
	nstest.Main(m, nil)
}
