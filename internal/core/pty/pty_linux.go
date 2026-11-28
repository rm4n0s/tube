// SPDX-License-Identifier: GPL-2.0-only

package pty

import (
	"os"
	"strconv"
	"syscall"

	"github.com/rm4n0s/errors"
	"golang.org/x/sys/unix"
)

// ptmx is the multiplexer of pseudo-terminals; ptsDir holds their slave sides.
const (
	ptmx   = "/dev/ptmx"
	ptsDir = "/dev/pts/"
)

// Open makes a pseudo-terminal: /dev/ptmx, unlocked (TIOCSPTLCK), and the slave side found
// by its number (TIOCGPTN). What it gives is said in pty.go.
func Open() (master, slave *os.File, err error) {
	fd, err := unix.Open(ptmx, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, errors.NewErr(TagOpenFailed, err).SetMetadata("path", ptmx)
	}
	closeFD := func() {
		// The error that is returned is the one that matters.
		_ = unix.Close(fd)
	}
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		closeFD()
		return nil, nil, errors.NewErr(TagUnlockFailed, err)
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		closeFD()
		return nil, nil, errors.NewErr(TagNumberFailed, err)
	}
	path := ptsDir + strconv.Itoa(n)
	slave, err = os.OpenFile(path, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		closeFD()
		return nil, nil, errors.NewErr(TagSlaveOpenFailed, err).SetMetadata("path", path)
	}
	if err := unix.SetNonblock(fd, true); err != nil {
		closeFD()
		// The error of the master side is the one that matters.
		_ = slave.Close()
		return nil, nil, errors.NewErr(TagNonblockFailed, err)
	}
	return os.NewFile(uintptr(fd), ptmx), slave, nil
}
