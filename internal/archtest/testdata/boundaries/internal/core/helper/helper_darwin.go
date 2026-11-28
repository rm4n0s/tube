// SPDX-License-Identifier: GPL-2.0-only

// Package helper starts its four programs, and some it may not.
package helper

import (
	"context"
	"os/exec"
)

func programs(ctx context.Context, name string) {
	_ = exec.Command("/sbin/pfctl", "-s", "info")
	_ = exec.CommandContext(ctx, "/sbin/ifconfig", "utun9")
	_ = exec.Command("/usr/bin/dscl", ".", "-list", "/Groups")
	_ = exec.Command("/bin/launchctl", "print", "system")
	_ = exec.Command("/bin/sh", "-c", "true")
	_ = exec.Command(name)
	_ = exec.Command("pfctl", "-s", "info")
	_ = &exec.Cmd{Path: "/bin/sh"}
}
