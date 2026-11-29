// SPDX-License-Identifier: GPL-2.0-only

package sandbox

import (
	"encoding/binary"
	"net/netip"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/clock"
	"golang.org/x/sys/unix"
)

// TagDeviceFailed is the Tag of a device that the helper gave and that cannot be used.
const TagDeviceFailed = "MacDeviceFailed"

// The address families in the 4 bytes in front of each packet of a utun device.
const (
	familyIPv4 = unix.AF_INET
	familyIPv6 = unix.AF_INET6
	familyLen  = 4
)

// Utun is Tube's side of the macOS device (docs/SPEC.md §19.7): one plain IP packet for each
// Read and each Write, as Linux's TUN device gives them to the pump. It takes the 4 bytes of the
// address family away on reading and puts them in front on writing, rewrites the addresses with
// its Rewriter, and drops the probe of a launcher, telling Run that it came (§19.8).
type Utun struct {
	file *os.File
	rw   *Rewriter

	// readBuf and writeBuf are the buffers of the one Read and the one Write that run at a
	// time: the pump has one goroutine for each way.
	readBuf, writeBuf []byte

	mu sync.Mutex
	// nonce and seen are the probe that is awaited: seen gets the probe's source once.
	nonce   [NonceSize]byte
	seen    chan netip.Addr
	probing bool
}

// newUtun takes the descriptor of a device. The descriptor is made non-blocking, so that a read
// deadline can end a Read.
func newUtun(fd int, name string, clk clock.Clock) (*Utun, error) {
	if err := unix.SetNonblock(fd, true); err != nil {
		// The descriptor is not wanted when it cannot be used.
		_ = unix.Close(fd)
		return nil, errors.NewErr(TagDeviceFailed, err).SetMetadata("device", name)
	}
	unix.CloseOnExec(fd)
	return &Utun{
		file: os.NewFile(uintptr(fd), name), rw: NewRewriter(clk, netip.Addr{}, netip.Addr{}),
		readBuf: make([]byte, familyLen+maxPacket), writeBuf: make([]byte, familyLen+maxPacket),
	}, nil
}

// maxPacket is the largest IP packet.
const maxPacket = 65535

// expect makes the device watch for the probe with the nonce; the channel gets the probe's
// source once, when it came.
func (u *Utun) expect(nonce [NonceSize]byte) <-chan netip.Addr {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.nonce, u.seen, u.probing = nonce, make(chan netip.Addr, 1), true
	return u.seen
}

// stopExpecting ends the watch for a probe.
func (u *Utun) stopExpecting() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.probing = false
}

// isProbe says whether the packet is the awaited probe, and tells the watcher when it is. A
// probe that was not awaited (a second one, or a late one) is dropped too.
func (u *Utun) isProbe(b []byte) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.seen == nil {
		return false
	}
	src, ok := IsProbe(b, u.nonce)
	if ok && u.probing {
		u.seen <- src
		u.probing = false
	}
	return ok
}

// Read reads the next packet that the application sent, rewritten, into packet. What the
// Rewriter drops, what is not a packet of IPv4 or IPv6, and the probe are skipped.
func (u *Utun) Read(packet []byte) (int, error) {
	for {
		n, err := u.file.Read(u.readBuf)
		if err != nil {
			return 0, err
		}
		if n <= familyLen {
			continue
		}
		b := u.readBuf[familyLen:n]
		if !u.rw.Out(b) || u.isProbe(b) {
			continue
		}
		if len(b) > len(packet) {
			// The pump's buffer is the tunnel's MTU and some; the device has the same MTU.
			continue
		}
		return copy(packet, b), nil
	}
}

// Write writes a packet that came from the tunnel, rewritten. A packet that the Rewriter drops,
// or that is not IPv4 or IPv6, is refused with EINVAL: the pump counts it and goes on.
func (u *Utun) Write(packet []byte) (int, error) {
	if len(packet) == 0 || len(packet) > maxPacket {
		return 0, syscall.EINVAL
	}
	var family uint32
	switch packet[0] >> 4 {
	case 4:
		family = familyIPv4
	case 6:
		family = familyIPv6
	default:
		return 0, syscall.EINVAL
	}
	b := u.writeBuf[:familyLen+len(packet)]
	binary.BigEndian.PutUint32(b, family)
	copy(b[familyLen:], packet)
	if !u.rw.In(b[familyLen:]) {
		return 0, syscall.EINVAL
	}
	if _, err := u.file.Write(b); err != nil {
		return 0, err
	}
	return len(packet), nil
}

// SetReadDeadline sets the deadline of Read; the pump ends its reading with one in the past.
func (u *Utun) SetReadDeadline(t time.Time) error {
	return u.file.SetReadDeadline(t)
}

// Counters are what the Rewriter passed and dropped.
func (u *Utun) Counters() RewriterCounters { return u.rw.Counters() }

// setAddrs gives the Rewriter the tunnel's addresses.
func (u *Utun) setAddrs(prefixes []netip.Prefix) {
	var v4, v6 netip.Addr
	for _, p := range prefixes {
		if a := p.Addr(); a.Is4() && !v4.IsValid() {
			v4 = a
		} else if a.Is6() && !a.Is4In6() && !v6.IsValid() {
			v6 = a
		}
	}
	u.rw.SetAddrs(v4, v6)
}

// close closes the descriptor.
func (u *Utun) close() error {
	return u.file.Close()
}
