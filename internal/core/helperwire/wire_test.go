// SPDX-License-Identifier: GPL-2.0-only

package helperwire

import (
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/rm4n0s/tube/internal/core/errtest"
	"golang.org/x/sys/unix"
)

// pair is a connected pair of stream sockets, closed at the end of the test.
func pair(t *testing.T) (a, b *net.UnixConn) {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	conn := func(fd int) *net.UnixConn {
		f := os.NewFile(uintptr(fd), "socket")
		c, err := net.FileConn(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			// The test may have closed it already.
			_ = c.Close()
		})
		return c.(*net.UnixConn)
	}
	return conn(fds[0]), conn(fds[1])
}

// pipe is a pipe whose ends are closed at the end of the test.
func pipe(t *testing.T) (r, w *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// The test may have closed them already.
		_ = r.Close()
		_ = w.Close()
	})
	return r, w
}

// readEOF says whether a read of r ends with io.EOF within a second: every write end of its
// pipe is closed.
func readEOF(t *testing.T, r *os.File) bool {
	t.Helper()
	if err := r.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	_, err := r.Read(make([]byte, 1))
	return err == io.EOF
}

func TestMessagesGoThrough(t *testing.T) {
	network := Network{Addrs: []netip.Prefix{netip.MustParsePrefix("10.8.0.2/24"), netip.MustParsePrefix("fd00::2/64")}, MTU: 1500}
	token := make([]byte, TokenSize)
	for i := range token {
		token[i] = byte(i)
	}
	tests := []struct {
		name string
		m    Message
	}{
		{"hello", Message{Type: TypeHello, Seq: 1, Version: "0.9.0"}},
		{"welcome", Message{Type: TypeWelcome, Seq: 1, Version: "0.9.0"}},
		{"open", Message{Type: TypeOpen, Seq: 2}},
		{"opened", Message{Type: TypeOpened, Seq: 2, Slot: 3, GID: 472, Launcher: "/Library/PrivilegedHelperTools/io.github.rm4n0s.tube/launch-3", Device: "utun7", Token: token}},
		{"configure", Message{Type: TypeConfigure, Seq: 3, Network: &network}},
		{"configure with the port", Message{Type: TypeConfigure, Seq: 4, Network: &network, SocksPort: 50123}},
		{"configured", Message{Type: TypeConfigured, Seq: 4}},
		{"admit", Message{Type: TypeAdmit, Slot: 3, Token: token}},
		{"admitted", Message{Type: TypeAdmitted}},
		{"token", Message{Type: TypeToken, Seq: 5, Token: token}},
		{"broken", Message{Type: TypeBroken, Reason: "pf is off"}},
		{"close", Message{Type: TypeClose, Seq: 6}},
		{"failed", Message{Type: TypeFailed, Seq: 7, Tag: "HelperAdmitRefused", Route: "a->b.HelperAdmitRefused", Text: "refused", Meta: map[string]string{"slot": "3"}}},
		{"status", Message{Type: TypeStatus, Seq: 8, Version: "0.9.0", Uses: []SlotUse{{Slot: 1, UID: 501}, {Slot: 3, UID: 502, Ended: true}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, b := pair(t)
			if err := Write(a, tt.m, -1); err != nil {
				t.Fatal(err)
			}
			got, fd, err := Read(b)
			if err != nil {
				t.Fatal(err)
			}
			if fd != -1 {
				t.Errorf("a descriptor came: %d", fd)
			}
			if !reflect.DeepEqual(got, tt.m) {
				t.Errorf("got %+v, want %+v", got, tt.m)
			}
		})
	}
}

// TestADescriptorGoesWithItsMessage: of two messages written at once, each is read alone, and the
// descriptor comes with the second, the one it was sent with.
func TestADescriptorGoesWithItsMessage(t *testing.T) {
	a, b := pair(t)
	r, w := pipe(t)
	if err := Write(a, Message{Type: TypeConfigured, Seq: 1}, -1); err != nil {
		t.Fatal(err)
	}
	if err := Write(a, Message{Type: TypeOpened, Seq: 2, Device: "utun4"}, int(w.Fd())); err != nil {
		t.Fatal(err)
	}
	first, fd, err := Read(b)
	if err != nil {
		t.Fatal(err)
	}
	if first.Type != TypeConfigured || fd != -1 {
		t.Fatalf("the first message is %+v with the descriptor %d", first, fd)
	}
	second, fd, err := Read(b)
	if err != nil {
		t.Fatal(err)
	}
	if second.Type != TypeOpened || second.Device != "utun4" || fd < 0 {
		t.Fatalf("the second message is %+v with the descriptor %d", second, fd)
	}
	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
	if err != nil {
		t.Fatal(err)
	}
	if flags&unix.FD_CLOEXEC == 0 {
		t.Error("the descriptor is not close-on-exec")
	}
	// The descriptor that came is the pipe's write end.
	got := os.NewFile(uintptr(fd), "received")
	if _, err := got.WriteString("x"); err != nil {
		t.Fatal(err)
	}
	if err := got.Close(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 1)
	if _, err := io.ReadFull(r, buf); err != nil || buf[0] != 'x' {
		t.Fatalf("the pipe read %q, %v", buf, err)
	}
}

// writeRaw writes bytes on the connection as they are, with the descriptors.
func writeRaw(t *testing.T, conn *net.UnixConn, b []byte, fds ...int) {
	t.Helper()
	var oob []byte
	if len(fds) > 0 {
		oob = unix.UnixRights(fds...)
	}
	if _, _, err := conn.WriteMsgUnix(b, oob, nil); err != nil {
		t.Fatal(err)
	}
}

// framed is data with its 4-byte length.
func framed(data string) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	return append(b, data...)
}

func TestReadRefuses(t *testing.T) {
	tests := []struct {
		name  string
		raw   []byte
		close bool
		route string
	}{
		{"nothing before the end", nil, true, "Read->readFull.HelperSocketClosed"},
		{"a length cut short", []byte{0, 0}, true, "Read->readFull.HelperMessageCut"},
		{"a message cut short", framed(`{"type":"open"}`)[:10], true, "Read->readFull.HelperMessageCut"},
		{"too large", binary.BigEndian.AppendUint32(nil, MaxMessage+1), false, "Read.HelperMessageTooLarge"},
		{"not JSON", framed("hello"), false, "Read.HelperMessageInvalid"},
		{"no type", framed(`{"seq":1}`), false, "Read.HelperMessageInvalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, b := pair(t)
			if len(tt.raw) > 0 {
				writeRaw(t, a, tt.raw)
			}
			if tt.close {
				if err := a.Close(); err != nil {
					t.Fatal(err)
				}
			}
			_, fd, err := Read(b)
			if fd != -1 {
				t.Errorf("a descriptor came: %d", fd)
			}
			errtest.Route(t, err, tt.route)
		})
	}
}

// TestARefusedMessageClosesItsDescriptors: the descriptors of a message that is refused are
// closed, so a pipe whose write end went with it ends when the sender closes its own.
func TestARefusedMessageClosesItsDescriptors(t *testing.T) {
	tests := []struct {
		name  string
		raw   []byte
		close bool
		route string
	}{
		{"not JSON", framed("hello"), false, "Read.HelperMessageInvalid"},
		{"too large", binary.BigEndian.AppendUint32(nil, MaxMessage+1), false, "Read.HelperMessageTooLarge"},
		{"cut short", framed(`{"type":"open"}`)[:8], true, "Read->readFull.HelperMessageCut"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, b := pair(t)
			r, w := pipe(t)
			writeRaw(t, a, tt.raw, int(w.Fd()))
			if tt.close {
				if err := a.Close(); err != nil {
					t.Fatal(err)
				}
			}
			_, _, err := Read(b)
			errtest.Route(t, err, tt.route)
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if !readEOF(t, r) {
				t.Error("the descriptor that came with the message is still open")
			}
		})
	}
}

// TestMoreDescriptorsThanOne: of the descriptors that came with a message, the first is given
// and the others are closed, also when there are as many as one send can carry.
func TestMoreDescriptorsThanOne(t *testing.T) {
	for _, n := range []int{2, 6, 253} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			a, b := pair(t)
			r, w := pipe(t)
			list := make([]int, n)
			for i := range list {
				list[i] = int(w.Fd())
			}
			writeRaw(t, a, framed(`{"type":"open"}`), list...)
			m, fd, err := Read(b)
			if err != nil {
				t.Fatal(err)
			}
			if m.Type != TypeOpen || fd < 0 {
				t.Fatalf("got %+v with the descriptor %d", m, fd)
			}
			if err := unix.Close(fd); err != nil {
				t.Fatal(err)
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if !readEOF(t, r) {
				t.Error("a descriptor that came with the message is still open")
			}
		})
	}
}

func TestReadFails(t *testing.T) {
	_, b := pair(t)
	if err := b.SetReadDeadline(time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	_, _, err := Read(b)
	errtest.Route(t, err, "Read->readFull.HelperReceiveFailed")
}

func TestWriteRefuses(t *testing.T) {
	t.Run("too large", func(t *testing.T) {
		a, _ := pair(t)
		big := make([]byte, MaxMessage)
		err := Write(a, Message{Type: TypeToken, Token: big}, -1)
		errtest.Route(t, err, "Write.HelperSendTooLarge")
	})
	t.Run("a closed connection", func(t *testing.T) {
		a, _ := pair(t)
		if err := a.Close(); err != nil {
			t.Fatal(err)
		}
		err := Write(a, Message{Type: TypeOpen}, -1)
		errtest.Route(t, err, "Write.HelperSendFailed")
	})
}

func TestCheckNetwork(t *testing.T) {
	p := netip.MustParsePrefix
	tests := []struct {
		name  string
		n     Network
		route string // "" when the network is accepted
	}{
		{"IPv4", Network{Addrs: []netip.Prefix{p("10.8.0.2/24")}, MTU: 1500}, ""},
		{"IPv6", Network{Addrs: []netip.Prefix{p("fd00::2/64")}, MTU: 1280}, ""},
		{"both, at the limits of the MTU", Network{Addrs: []netip.Prefix{p("10.8.0.2/24"), p("2001:db8::2/64")}, MTU: MinMTU}, ""},
		{"the largest MTU", Network{Addrs: []netip.Prefix{p("10.8.0.2/32")}, MTU: MaxMTU}, ""},
		{"no address", Network{MTU: 1500}, "CheckNetwork.HelperNetworkNoAddress"},
		{"a zero prefix", Network{Addrs: []netip.Prefix{{}}, MTU: 1500}, "CheckNetwork.HelperNetworkInvalidAddress"},
		{"two IPv4", Network{Addrs: []netip.Prefix{p("10.8.0.2/24"), p("10.9.0.2/24")}, MTU: 1500}, "CheckNetwork.HelperNetworkTooManyAddresses"},
		{"two IPv6", Network{Addrs: []netip.Prefix{p("fd00::2/64"), p("fd01::2/64")}, MTU: 1500}, "CheckNetwork.HelperNetworkTooManyAddresses"},
		{"unspecified", Network{Addrs: []netip.Prefix{p("0.0.0.0/0")}, MTU: 1500}, "CheckNetwork.HelperNetworkBadAddress"},
		{"IPv6 unspecified", Network{Addrs: []netip.Prefix{p("::/0")}, MTU: 1500}, "CheckNetwork.HelperNetworkBadAddress"},
		{"loopback", Network{Addrs: []netip.Prefix{p("127.0.0.2/8")}, MTU: 1500}, "CheckNetwork.HelperNetworkBadAddress"},
		{"IPv6 loopback", Network{Addrs: []netip.Prefix{p("::1/128")}, MTU: 1500}, "CheckNetwork.HelperNetworkBadAddress"},
		{"multicast", Network{Addrs: []netip.Prefix{p("224.0.0.1/32")}, MTU: 1500}, "CheckNetwork.HelperNetworkBadAddress"},
		{"link-local", Network{Addrs: []netip.Prefix{p("169.254.1.1/16")}, MTU: 1500}, "CheckNetwork.HelperNetworkBadAddress"},
		{"IPv6 link-local", Network{Addrs: []netip.Prefix{p("fe80::1/64")}, MTU: 1500}, "CheckNetwork.HelperNetworkBadAddress"},
		{"IPv4 as IPv6", Network{Addrs: []netip.Prefix{p("::ffff:10.8.0.2/120")}, MTU: 1500}, "CheckNetwork.HelperNetworkMappedAddress"},
		{"an MTU too small", Network{Addrs: []netip.Prefix{p("10.8.0.2/24")}, MTU: MinMTU - 1}, "CheckNetwork.HelperNetworkBadMTU"},
		{"an MTU too large", Network{Addrs: []netip.Prefix{p("10.8.0.2/24")}, MTU: MaxMTU + 1}, "CheckNetwork.HelperNetworkBadMTU"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckNetwork(tt.n)
			if tt.route == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			errtest.Route(t, err, tt.route)
		})
	}
}

// TestANetworkIsReadFromText: a configure message whose address is not an address is refused
// when it is read, before CheckNetwork.
func TestANetworkIsReadFromText(t *testing.T) {
	a, b := pair(t)
	writeRaw(t, a, framed(`{"type":"configure","network":{"addrs":["10.8.0.2/24\npass all"],"mtu":1500}}`))
	_, _, err := Read(b)
	errtest.Route(t, err, "Read.HelperMessageInvalid")
}
