// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"os"
	"testing"

	"github.com/rm4n0s/tube/internal/core/nstest"
	"github.com/rm4n0s/tube/internal/core/sandbox"
)

// TestMain on Linux: run starts the keeper (sandbox.Check), which is the test binary.
func TestMain(m *testing.M) {
	if sandbox.IsKeeper() {
		os.Exit(sandbox.KeeperMain())
	}
	nstest.Main(m, nil)
}
