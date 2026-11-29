// SPDX-License-Identifier: GPL-2.0-only

package desk

import (
	"context"
	"os/exec"
)

type options struct{ Gtube string }

type Desk struct{ opts options }

// open starts its own gtube, which rule 5 allows, and three other programs, which it does not.
func (d *Desk) open(ctx context.Context) {
	_ = exec.Command(d.opts.Gtube, "--", "/usr/bin/firefox")
	_ = exec.Command("/bin/sh", "-c", "true")
	_ = exec.CommandContext(ctx, d.opts.Gtube)
	_ = &exec.Cmd{Path: "/bin/sh"}
}
