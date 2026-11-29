// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"context"
	"os"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/tube/internal/core/sandbox"
	"golang.org/x/sys/unix"
)

// The requests that read and set a terminal's settings.
const (
	ioctlGetTermios = unix.TCGETS
	ioctlSetTermios = unix.TCSETS
)

// runLauncher does nothing: Linux has no launcher (docs/SPEC.md §19.8 is macOS's).
func runLauncher() {}

// runSocks does nothing: Linux has no tube-socks (docs/SPEC.md §19.9 is macOS's).
func runSocks() {}

// runKeeper runs the keeper, and ends the process, when this binary was started again inside
// the namespace (docs/SPEC.md §8.1).
func runKeeper() {
	if sandbox.IsKeeper() {
		os.Exit(sandbox.KeeperMain())
	}
}

// TagHelperNotHere is the error of the helper's options on Linux, which needs no helper.
const TagHelperNotHere = "TubeHelperNotHere"

// runHelper does nothing: Linux has no helper (docs/SPEC.md §19 is macOS's).
func runHelper() {}

// helperCommand refuses the helper's options: Linux needs no helper.
func (c cli) helperCommand(_ context.Context, option string) int {
	return c.fail(helperOption(option))
}

// helperOption is the refusal of a helper's option on Linux.
func helperOption(option string) error {
	return errors.New(TagHelperNotHere, "--"+option+" is for macOS; on Linux Tube needs no helper", "option", option)
}
