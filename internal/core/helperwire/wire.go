// SPDX-License-Identifier: GPL-2.0-only

// Package helperwire is what Tube, the launcher and the helper of macOS say to each other
// (docs/SPEC.md §19.5), and the text of the rules of pf that the helper makes from it (§19.6).
// It is plain Go, with no OS tag, so that it is tested on any system; only the helper and Tube
// on macOS use it.
//
// A message is a 4-byte length in network order, at most MaxMessage, and that many bytes of
// JSON, on a stream socket. A file descriptor goes with its message (SCM_RIGHTS), attached to
// its first bytes. The deadlines of §19.5 are the caller's: Read and Write wait as long as the
// connection lets them.
package helperwire

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"syscall"
	"unsafe"

	"github.com/rm4n0s/errors"
	"golang.org/x/sys/unix"
)

// MaxMessage is the largest message, in bytes, without its length.
const MaxMessage = 64 << 10

// headerLen is the size of a message's length.
const headerLen = 4

// maxDescriptors is more than the descriptors that one send can carry on macOS or Linux.
const maxDescriptors = 256

// The sizes that the helper checks (§19.5).
const (
	// Slots is how many slots the helper has; a slot is 1 to Slots.
	Slots = 8
	// TokenSize is the size of a token, in bytes.
	TokenSize = 32
)

// The limits of a Network (§7).
const (
	// MinMTU is the smallest MTU of a tunnel.
	MinMTU = 576
	// MaxMTU is the largest MTU of a tunnel.
	MaxMTU = 65535
)

// The types of the messages (§19.5).
const (
	// TypeHello is Tube's first message, with its Version.
	TypeHello = "hello"
	// TypeWelcome answers hello, with the helper's Version.
	TypeWelcome = "welcome"
	// TypeOpen asks for a free slot.
	TypeOpen = "open"
	// TypeOpened answers open: Slot, GID, Launcher, Device and Token, with a descriptor of the
	// device.
	TypeOpened = "opened"
	// TypeConfigure gives the slot a Network, and SocksPort once tube-socks listens.
	TypeConfigure = "configure"
	// TypeConfigured answers configure.
	TypeConfigured = "configured"
	// TypeAdmit is the launcher's message: Slot and Token.
	TypeAdmit = "admit"
	// TypeAdmitted answers admit.
	TypeAdmitted = "admitted"
	// TypeToken asks for a new token, and is the answer, with the Token.
	TypeToken = "token"
	// TypeBroken tells Tube that the rules stopped working (Reason).
	TypeBroken = "broken"
	// TypeClose ends the run.
	TypeClose = "close"
	// TypeStatus asks the helper how it is, and is the answer, with its Version and the Uses
	// of its slots (`tube --helper-status`, and the refusal of an install while a run is
	// active, §19.3). It needs no hello.
	TypeStatus = "status"
	// TypeFailed answers any request with the error that the helper met: Tag, Route, Text and
	// Meta.
	TypeFailed = "failed"
)

// The Tags of the errors of the messages.
const (
	TagSocketClosed     = "HelperSocketClosed"
	TagMessageInvalid   = "HelperMessageInvalid"
	TagMessageTooLarge  = "HelperMessageTooLarge"
	TagMessageCut       = "HelperMessageCut"
	TagMessageEncode    = "HelperMessageEncodeFailed"
	TagSendFailed       = "HelperSendFailed"
	TagReceiveFailed    = "HelperReceiveFailed"
	TagDescriptorFailed = "HelperDescriptorFailed"
	TagSendTooLarge     = "HelperSendTooLarge"
	TagDescriptorsCut   = "HelperDescriptorsCut"
)

// The Tags of the helper's refusals that Tube tells apart in a failed message (§19.11).
const (
	TagOtherVersion = "HelperOtherVersion"
	TagNoFreeSlot   = "HelperNoFreeSlot"
)

// The Tags of CheckNetwork's errors.
const (
	TagNetworkNoAddress   = "HelperNetworkNoAddress"
	TagNetworkTwoAddrs    = "HelperNetworkTooManyAddresses"
	TagNetworkBadAddress  = "HelperNetworkBadAddress"
	TagNetworkBadMTU      = "HelperNetworkBadMTU"
	TagNetworkMappedAddr  = "HelperNetworkMappedAddress"
	TagNetworkInvalidAddr = "HelperNetworkInvalidAddress"
)

// Network is what the helper needs of a tunnel: its addresses and its MTU. The names of the VPN
// are tube-socks' (§19.9), not the helper's.
type Network struct {
	// Addrs are the tunnel's addresses: at least one, at most one IPv4 and one IPv6.
	Addrs []netip.Prefix `json:"addrs"`
	// MTU is the tunnel's MTU, MinMTU to MaxMTU.
	MTU int `json:"mtu"`
}

// Message is one message between Tube, the launcher and the helper. Which fields it has
// depends on its Type. The helper answers a request with the request's Seq.
type Message struct {
	Type      string            `json:"type"`
	Seq       int               `json:"seq,omitempty"`
	Version   string            `json:"version,omitempty"`    // hello, welcome
	Slot      int               `json:"slot,omitempty"`       // opened, admit
	GID       uint32            `json:"gid,omitempty"`        // opened
	Launcher  string            `json:"launcher,omitempty"`   // opened
	Device    string            `json:"device,omitempty"`     // opened
	Token     []byte            `json:"token,omitempty"`      // opened, admit, token
	Network   *Network          `json:"network,omitempty"`    // configure
	SocksPort uint16            `json:"socks_port,omitempty"` // configure, once tube-socks listens
	Reason    string            `json:"reason,omitempty"`     // broken
	Tag       string            `json:"tag,omitempty"`        // failed
	Route     string            `json:"route,omitempty"`      // failed
	Text      string            `json:"text,omitempty"`       // failed
	Meta      map[string]string `json:"meta,omitempty"`       // failed
	Uses      []SlotUse         `json:"uses,omitempty"`       // status
}

// SlotUse is a slot that is not free, as status tells of it.
type SlotUse struct {
	// Slot is the slot's number.
	Slot int `json:"slot"`
	// UID is the user whose run it is.
	UID uint32 `json:"uid"`
	// Ended says that the run is over and the slot waits for the processes of its group to
	// end.
	Ended bool `json:"ended,omitempty"`
}

// Write sends the message on conn, and with it the file descriptor fd when it is not negative.
func Write(conn *net.UnixConn, m Message, fd int) error {
	data, err := json.Marshal(m)
	if err != nil {
		return errors.NewErr(TagMessageEncode, err).SetMetadata("type", m.Type)
	}
	if len(data) > MaxMessage {
		return errors.New(TagSendTooLarge, "the message is too large to send", "type", m.Type, "size", len(data), "max", MaxMessage)
	}
	buf := make([]byte, headerLen, headerLen+len(data))
	binary.BigEndian.PutUint32(buf, uint32(len(data)))
	buf = append(buf, data...)
	var oob []byte
	if fd >= 0 {
		oob = unix.UnixRights(fd)
	}
	// The descriptor goes with the first bytes; a stream socket may take fewer than all of
	// them at once, and the rest follows.
	n, _, err := conn.WriteMsgUnix(buf, oob, nil)
	if err == nil && n < len(buf) {
		_, err = conn.Write(buf[n:])
	}
	if err != nil {
		return errors.NewErr(TagSendFailed, err).SetMetadata("type", m.Type)
	}
	return nil
}

// Read waits for the next message on conn. It returns the file descriptor that came with it, or
// -1; a descriptor that came is close-on-exec. A message that cannot be read closes every
// descriptor that came with it. Closing conn, or its deadline, ends the wait.
func Read(conn *net.UnixConn) (Message, int, error) {
	var fds []int
	closeAll := func() {
		for _, fd := range fds {
			// A descriptor of a message that is refused is not wanted; its close does not
			// matter.
			_ = unix.Close(fd)
		}
	}
	header := make([]byte, headerLen)
	if err := readFull(conn, header, &fds, true); err != nil {
		closeAll()
		return Message{}, -1, err
	}
	size := binary.BigEndian.Uint32(header)
	if size > MaxMessage {
		closeAll()
		return Message{}, -1, errors.New(TagMessageTooLarge, "the message is too large", "size", size, "max", MaxMessage)
	}
	data := make([]byte, size)
	if err := readFull(conn, data, &fds, false); err != nil {
		closeAll()
		return Message{}, -1, err
	}
	var m Message
	if err := json.Unmarshal(data, &m); err != nil || m.Type == "" {
		closeAll()
		return Message{}, -1, errors.New(TagMessageInvalid, "the message is not JSON with a type", "size", size)
	}
	fd := -1
	if len(fds) > 0 {
		fd = fds[0]
		for _, extra := range fds[1:] {
			// Only one descriptor is ever sent; more are not wanted.
			_ = unix.Close(extra)
		}
		unix.CloseOnExec(fd)
	}
	return m, fd, nil
}

// readFull fills b from conn, and adds the descriptors that come with its bytes to fds. An end
// of the connection before the first byte of a message (first) is a closed socket; one in the
// middle is a message cut short.
func readFull(conn *net.UnixConn, b []byte, fds *[]int, first bool) error {
	// Room for every descriptor that one send may carry (macOS takes at most 254, Linux 253):
	// macOS puts all of them into this process but tells only of those that fit, and the
	// others would stay open (seen on macOS 27.2).
	oob := make([]byte, unix.CmsgSpace(4*maxDescriptors))
	for have := 0; have < len(b); {
		n, oobn, flags, _, err := conn.ReadMsgUnix(b[have:], oob)
		if oobn > 0 {
			got, perr := rights(oob[:oobn])
			*fds = append(*fds, got...)
			if perr != nil {
				return errors.NewErr(TagDescriptorFailed, perr)
			}
		}
		if flags&unix.MSG_CTRUNC != 0 {
			return errors.New(TagDescriptorsCut, "more descriptors came with the message than there is room for", "flags", flags)
		}
		have += n
		if have == len(b) {
			return nil
		}
		closed := (err == nil && n == 0) || errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, net.ErrClosed)
		switch {
		case closed && first && have == 0:
			return errors.New(TagSocketClosed, "the other end of the socket is closed")
		case closed:
			return errors.New(TagMessageCut, "the connection ended in the middle of a message", "have", have, "want", len(b))
		case err != nil:
			return errors.NewErr(TagReceiveFailed, err)
		}
	}
	return nil
}

// rights reads the descriptors of a control message. One that was cut short (more descriptors
// came than oob holds; the kernel closed the others) still gives the ones that came, so that
// they are closed and none is left open in the helper.
func rights(oob []byte) ([]int, error) {
	if len(oob) >= unix.CmsgLen(0) {
		h := (*unix.Cmsghdr)(unsafe.Pointer(&oob[0]))
		if int(h.Len) > len(oob) {
			h.SetLen(len(oob))
		}
	}
	cmsgs, err := unix.ParseSocketControlMessage(oob)
	if err != nil {
		return nil, err
	}
	var fds []int
	for i := range cmsgs {
		if got, err := unix.ParseUnixRights(&cmsgs[i]); err == nil {
			fds = append(fds, got...)
		}
	}
	return fds, nil
}

// CheckNetwork checks a Network as the helper must before it uses it (§19.5): at least one
// address, at most one IPv4 and one IPv6, none of them unspecified, loopback, multicast,
// link-local or an IPv4 address written as IPv6, and an MTU of MinMTU to MaxMTU.
func CheckNetwork(n Network) error {
	if len(n.Addrs) == 0 {
		return errors.New(TagNetworkNoAddress, "the network has no address")
	}
	var v4, v6 int
	for _, p := range n.Addrs {
		a := p.Addr()
		switch {
		case !p.IsValid():
			return errors.New(TagNetworkInvalidAddr, "an address of the network is not valid")
		case a.Is4In6():
			return errors.New(TagNetworkMappedAddr, "an IPv4 address of the network is written as IPv6", "addr", a.String())
		case a.IsUnspecified() || a.IsLoopback() || a.IsMulticast() || a.IsLinkLocalUnicast() || a.IsInterfaceLocalMulticast():
			return errors.New(TagNetworkBadAddress, "an address of the network is not one that a tunnel may have", "addr", a.String())
		case a.Is4():
			v4++
		default:
			v6++
		}
	}
	if v4 > 1 || v6 > 1 {
		return errors.New(TagNetworkTwoAddrs, "the network has two addresses of one family", "ipv4", v4, "ipv6", v6)
	}
	if n.MTU < MinMTU || n.MTU > MaxMTU {
		return errors.New(TagNetworkBadMTU, "the MTU of the network is not one that Tube can use", "mtu", n.MTU)
	}
	return nil
}

// Addr4 is the network's IPv4 address, or the zero Addr.
func (n Network) Addr4() netip.Addr {
	for _, p := range n.Addrs {
		if p.Addr().Is4() {
			return p.Addr()
		}
	}
	return netip.Addr{}
}

// Addr6 is the network's IPv6 address, or the zero Addr.
func (n Network) Addr6() netip.Addr {
	for _, p := range n.Addrs {
		if p.Addr().Is6() && !p.Addr().Is4In6() {
			return p.Addr()
		}
	}
	return netip.Addr{}
}
