// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/core/helper"
	"github.com/rm4n0s/tube/internal/core/helperwire"
	"github.com/rm4n0s/tube/internal/core/sandbox"
	"github.com/rm4n0s/tube/internal/core/socks"
	"golang.org/x/sys/unix"
)

// The requests that read and set a terminal's settings.
const (
	ioctlGetTermios = unix.TIOCGETA
	ioctlSetTermios = unix.TIOCSETA
)

// runLauncher runs the launcher, and ends the process, when this binary is a launcher of the
// helper: its effective group is not its real group (docs/SPEC.md §19.8).
func runLauncher() {
	if sandbox.IsLauncher() {
		os.Exit(sandbox.LauncherMain())
	}
}

// runSocks runs tube-socks, the proxy of a run's names, and ends the process, when a launcher
// started this binary as tube-socks (docs/SPEC.md §19.9). The launcher gave it the slot's group
// as its real group, so it is no launcher itself.
func runSocks() {
	if len(os.Args) > 0 && os.Args[0] == socks.Argv0 {
		os.Exit(socks.Main())
	}
}

// runKeeper does nothing: macOS has no keeper (docs/SPEC.md §19).
func runKeeper() {}

// runHelper runs the helper, and ends the process, when launchd started this binary as
// tube-helper (docs/SPEC.md §19.3).
func runHelper() {
	if helper.IsHelper(os.Args) {
		os.Exit(helper.Run(context.Background(), os.Args[1:], app.Version(), os.Stderr))
	}
}

// helperCommand runs --install-helper, --uninstall-helper or --helper-status (docs/SPEC.md
// §19.3). What the install does is told line by line on standard error; the status is written
// on standard output.
func (c cli) helperCommand(ctx context.Context, option string) int {
	p := helper.DefaultPaths()
	var err error
	switch option {
	case "install-helper":
		err = helper.Install(ctx, p, app.Version(), c.say)
	case "uninstall-helper":
		err = helper.Uninstall(ctx, p, c.say)
	default:
		var st helperwire.Message
		st, err = helper.Status(ctx, p.Socket)
		if errors.Is(err, &errors.Error{Tag: helper.TagNotInstalled}) {
			c.say("the helper does not answer; install it once with: sudo tube --install-helper")
			return statusFailed
		}
		if err == nil {
			return c.printStatus(st, p.Slots)
		}
	}
	if err != nil {
		return c.fail(err)
	}
	return statusOK
}

// printStatus writes the helper's status.
func (c cli) printStatus(st helperwire.Message, slots int) int {
	text := "the helper answers, version " + st.Version + "; " + strconv.Itoa(len(st.Uses)) + " of " + strconv.Itoa(slots) + " slots in use\n"
	for _, u := range st.Uses {
		state := "running"
		if u.Ended {
			state = "ended, its processes ending"
		}
		text += "  slot " + strconv.Itoa(u.Slot) + ": uid " + strconv.FormatUint(uint64(u.UID), 10) + ", " + state + "\n"
	}
	if _, err := fmt.Fprint(c.stdout, text); err != nil {
		return statusFailed // standard output is closed: there is nowhere to tell
	}
	return statusOK
}
