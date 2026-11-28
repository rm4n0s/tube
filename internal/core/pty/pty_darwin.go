// SPDX-License-Identifier: GPL-2.0-only

package pty

import (
	"bytes"
	"os"
	"syscall"
	"unsafe"

	"github.com/rm4n0s/errors"
	"golang.org/x/sys/unix"
)

// ptmx is the multiplexer of pseudo-terminals; ptyNameLen is the room that TIOCPTYGNAME
// fills with the path of the slave side.
const (
	ptmx       = "/dev/ptmx"
	ptyNameLen = 128
)

// Open makes a pseudo-terminal as posix_openpt, grantpt, unlockpt and ptsname do on macOS:
// /dev/ptmx, TIOCPTYGRANT, TIOCPTYUNLK, and the slave side found by its name (TIOCPTYGNAME).
// What it gives is said in pty.go.
func Open() (master, slave *os.File, err error) {
	fd, err := unix.Open(ptmx, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, errors.NewErr(TagOpenFailed, err).SetMetadata("path", ptmx)
	}
	closeFD := func() {
		// The error that is returned is the one that matters.
		_ = unix.Close(fd)
	}
	if err := unix.IoctlSetInt(fd, unix.TIOCPTYGRANT, 0); err != nil {
		closeFD()
		return nil, nil, errors.NewErr(TagGrantFailed, err)
	}
	if err := unix.IoctlSetInt(fd, unix.TIOCPTYUNLK, 0); err != nil {
		closeFD()
		return nil, nil, errors.NewErr(TagUnlockFailed, err)
	}
	// x/sys/unix has no call for TIOCPTYGNAME, whose argument is a buffer.
	var name [ptyNameLen]byte
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uintptr(unix.TIOCPTYGNAME), uintptr(unsafe.Pointer(&name[0]))); errno != 0 {
		closeFD()
		return nil, nil, errors.NewErr(TagNumberFailed, errno)
	}
	path := string(name[:bytes.IndexByte(name[:], 0)])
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
