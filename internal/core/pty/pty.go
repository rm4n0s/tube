// SPDX-License-Identifier: GPL-2.0-only

// Package pty makes pseudo-terminals: the application of the TUI runs on one, and Tube holds its
// other side (docs/SPEC.md §8.5).
package pty

import (
	"os"

	"github.com/rm4n0s/errors"
	"golang.org/x/sys/unix"
)

// The Tags of the pseudo-terminal's errors.
const (
	TagOpenFailed      = "PtyOpenFailed"
	TagUnlockFailed    = "PtyUnlockFailed"
	TagNumberFailed    = "PtyNumberFailed"
	TagSlaveOpenFailed = "PtySlaveOpenFailed"
	TagNonblockFailed  = "PtyNonblockFailed"
	TagSizeFailed      = "PtySizeFailed"
	TagGrantFailed     = "PtyGrantFailed"
)

// Open (pty_linux.go, pty_darwin.go) makes a pseudo-terminal and returns its two sides: what
// is written to one is read from the other, through the terminal's line discipline. The master
// side is non-blocking, so it has deadlines; a read of it fails once every program that had the
// slave side open is gone: with EIO on Linux, with io.EOF on macOS. Neither side is passed on to a program that is started,
// unless it is given to it.

// SetSize tells the terminal its size, in columns and rows, through either side. It keeps the
// side non-blocking (File.Fd would not).
func SetSize(f *os.File, cols, rows int) error {
	ws := &unix.Winsize{Col: uint16(cols), Row: uint16(rows)}
	rc, err := f.SyscallConn()
	if err == nil {
		controlErr := rc.Control(func(fd uintptr) { err = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, ws) })
		if controlErr != nil {
			err = controlErr
		}
	}
	if err != nil {
		return errors.NewErr(TagSizeFailed, err).SetMetadata("cols", cols, "rows", rows)
	}
	return nil
}
