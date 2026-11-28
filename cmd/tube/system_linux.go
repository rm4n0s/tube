// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"os"

	"github.com/rm4n0s/tube/internal/core/sandbox"
	"golang.org/x/sys/unix"
)

// The requests that read and set a terminal's settings.
const (
	ioctlGetTermios = unix.TCGETS
	ioctlSetTermios = unix.TCSETS
)

// runKeeper runs the keeper, and ends the process, when this binary was started again inside
// the namespace (docs/SPEC.md §8.1).
func runKeeper() {
	if sandbox.IsKeeper() {
		os.Exit(sandbox.KeeperMain())
	}
}
