// SPDX-License-Identifier: GPL-2.0-only

package sandbox

import (
	"io"
	"net"
	"os"
	"syscall"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/helperwire"
	"golang.org/x/sys/unix"
)

// The Tags of the launcher (docs/SPEC.md §19.8).
const (
	TagLauncherBadStart    = "MacLauncherBadStart"
	TagLauncherNoHeader    = "MacLauncherNoHeader"
	TagLauncherNoHelper    = "MacLauncherNoHelper"
	TagLauncherNoDeadline  = "MacLauncherNoDeadline"
	TagLauncherNotAdmitted = "MacLauncherNotAdmitted"
	TagLauncherGroupFailed = "MacLauncherGroupFailed"
	TagLauncherProbeFailed = "MacLauncherProbeFailed"
	TagLauncherNoGo        = "MacLauncherNoGo"
	TagLauncherExecFailed  = "MacLauncherExecFailed"
)

// launcherFD is the descriptor of the pipe from Tube.
const launcherFD = 3

// launcherTimeout is how long the launcher waits for the helper's answer.
const launcherTimeout = 10 * time.Second

// IsLauncher says whether this process is a launcher: a tube whose effective group is not its
// real group, which only the setgid launchers of the helper are (§19.8).
func IsLauncher() bool {
	return unix.Getegid() != unix.Getgid()
}

// LauncherMain is the launcher: it is admitted into its slot, takes the slot's group as its
// real and saved group, sends the probe, and when Tube says "go" it exec's the application,
// os.Args[1] with the argv os.Args[2:]. It returns only when something failed: the exit status
// then, after a line on standard error, which is the application's.
func LauncherMain() int {
	err := launch(realLaunch{start: os.NewFile(launcherFD, "tube-start"), socket: helperwire.Socket}, os.Args)
	appErr, _ := errors.FromError(err)
	text := err.Error()
	if appErr != nil {
		text = appErr.Message + " (" + appErr.Tag + ")"
	}
	// Standard error is the application's; when even that fails there is nowhere to tell.
	_, _ = io.WriteString(os.Stderr, "tube: "+text+"\n")
	return launcherStatus(err)
}

// launcherStatus is the exit status of a launcher that failed: as a shell's for an application
// that cannot be exec'd (§10), else 125.
func launcherStatus(err error) int {
	appErr, ok := errors.FromError(err)
	switch {
	case !ok || appErr.Tag != TagLauncherExecFailed:
		return StatusTubeFailed
	case errors.Is(err, syscall.ENOENT):
		return StatusNotFound
	case errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.ENOEXEC) || errors.Is(err, syscall.EISDIR):
		return StatusNotExecutable
	}
	return StatusTubeFailed
}

// launchOS is what the launcher does to the machine, which the tests replace.
type launchOS interface {
	// startPipe is the pipe from Tube.
	startPipe() io.ReadCloser
	// dial connects to the helper.
	dial() (*net.UnixConn, error)
	// setGroup makes the effective group the real and saved group too.
	setGroup() error
	// probe sends the probe with the nonce.
	probe(nonce [NonceSize]byte) error
	// exec replaces the process with the application; it returns only when it failed.
	exec(path string, argv []string) error
}

// launch is the launcher with what it does to the machine given.
func launch(o launchOS, args []string) error {
	start := o.startPipe()
	// The pipe is closed before the exec, or when the launcher ends.
	defer func() { _ = start.Close() }()
	if len(args) < 3 {
		return errors.New(TagLauncherBadStart, "the launcher was started without an application", "args", len(args))
	}
	var header [headerLen]byte
	if _, err := io.ReadFull(start, header[:]); err != nil {
		return errors.NewErr(TagLauncherNoHeader, err).SetMetadata("reason", "the start's header did not come")
	}
	slot := int(header[0])
	token := header[1 : 1+helperwire.TokenSize]
	var nonce [NonceSize]byte
	copy(nonce[:], header[1+helperwire.TokenSize:])
	if err := admit(o, slot, token); err != nil {
		return err
	}
	if err := o.setGroup(); err != nil {
		return err
	}
	if err := o.probe(nonce); err != nil {
		return err
	}
	var g [1]byte
	if _, err := io.ReadFull(start, g[:]); err != nil || g[0] != goByte {
		return errors.New(TagLauncherNoGo, "Tube did not let the application start", "got", int(g[0]))
	}
	// The pipe must not reach the application.
	_ = start.Close()
	return o.exec(args[1], args[2:])
}

// admit asks the helper to let the launcher into the slot.
func admit(o launchOS, slot int, token []byte) error {
	c, err := o.dial()
	if err != nil {
		return err
	}
	// The answer is all that is needed of the connection.
	defer func() { _ = c.Close() }()
	if err := c.SetDeadline(time.Now().Add(launcherTimeout)); err != nil {
		return errors.NewErr(TagLauncherNoDeadline, err)
	}
	if err := helperwire.Write(c, helperwire.Message{Type: helperwire.TypeAdmit, Seq: 1, Slot: slot, Token: token}, -1); err != nil {
		return err
	}
	m, fd, err := helperwire.Read(c)
	if fd >= 0 {
		_ = unix.Close(fd) // the helper sends the launcher no descriptor
	}
	if err != nil {
		return err
	}
	if m.Type != helperwire.TypeAdmitted {
		return errors.New(TagLauncherNotAdmitted, "the helper did not let the launcher into its slot", helperMeta(m)...)
	}
	return nil
}

// realLaunch is what the launcher does to the machine.
type realLaunch struct {
	start *os.File
	// socket is the helper's: helperwire.Socket, which the launcher knows only as that
	// constant (it reads no environment variable and no file).
	socket string
}

func (r realLaunch) startPipe() io.ReadCloser { return r.start }

func (r realLaunch) dial() (*net.UnixConn, error) {
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: r.socket, Net: "unix"})
	if err != nil {
		return nil, errors.NewErr(TagLauncherNoHelper, err).SetMetadata("socket", r.socket)
	}
	return c, nil
}

func (realLaunch) setGroup() error {
	g := unix.Getegid()
	if err := unix.Setregid(g, g); err != nil {
		return errors.NewErr(TagLauncherGroupFailed, err).SetMetadata("gid", g)
	}
	return nil
}

func (realLaunch) probe(nonce [NonceSize]byte) error {
	c, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(ProbeDestination()))
	if err == nil {
		_, err = c.Write(nonce[:])
		// The datagram was sent or not; the close changes nothing.
		_ = c.Close()
	}
	if err != nil {
		return errors.NewErr(TagLauncherProbeFailed, err)
	}
	return nil
}

func (realLaunch) exec(path string, argv []string) error {
	err := syscall.Exec(path, argv, os.Environ())
	return errors.NewErr(TagLauncherExecFailed, err)
}
