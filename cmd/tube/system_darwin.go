// SPDX-License-Identifier: GPL-2.0-only

package main

import "golang.org/x/sys/unix"

// The requests that read and set a terminal's settings.
const (
	ioctlGetTermios = unix.TIOCGETA
	ioctlSetTermios = unix.TIOCSETA
)

// runKeeper does nothing: macOS has no keeper (docs/SPEC.md §19).
func runKeeper() {}
