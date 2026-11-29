// SPDX-License-Identifier: GPL-2.0-only

package socks

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"strconv"
	"syscall"
	"time"

	"github.com/rm4n0s/errors"
)

// The parts of SOCKS5 (RFC 1928) that the server uses.
const (
	socksVersion = 5

	methodNoAuth       = 0x00
	methodNoAcceptable = 0xff

	cmdConnect = 1

	atypIPv4   = 1
	atypDomain = 3
	atypIPv6   = 4

	repSucceeded           = 0
	repGeneralFailure      = 1
	repNotAllowed          = 2
	repNetworkUnreachable  = 3
	repHostUnreachable     = 4
	repConnectionRefused   = 5
	repCommandNotSupported = 7
	repAddressNotSupported = 8
)

// The limits of the server.
const (
	// MaxConns is how many connections the server keeps at once; one more is closed at once.
	MaxConns = 512
	// handshakeTimeout is how long a client has from its connection to the server's reply,
	// the lookup and the connection to the destination included.
	handshakeTimeout = 30 * time.Second
	// dialTimeout is how long one address of the destination may take to connect.
	dialTimeout = 10 * time.Second
)

// Server is the SOCKS5 server of tube-socks: no authentication, CONNECT only, to an IPv4 or
// IPv6 address or to a name, which its Resolver looks up. A destination on the loopback, or
// the unspecified address, is refused: the run's group has no loopback but tube-socks
// (docs/SPEC.md §19.6), and its connections would not leave the machine.
type Server struct {
	resolver *Resolver
	// dial connects to the destination; the tests replace it.
	dial func(ctx context.Context, network, address string) (net.Conn, error)
	// refused says whether a destination is refused; the tests replace it.
	refused func(netip.Addr) bool
	slots   chan struct{}
}

// NewServer is a server whose names are looked up by r.
func NewServer(r *Resolver) *Server {
	d := &net.Dialer{Timeout: dialTimeout}
	return &Server{resolver: r, dial: d.DialContext, refused: refusedAddr, slots: make(chan struct{}, MaxConns)}
}

// refusedAddr says whether the server refuses a destination: the loopback, the unspecified
// address and multicast.
func refusedAddr(a netip.Addr) bool {
	return a.IsLoopback() || a.IsUnspecified() || a.IsMulticast()
}

// Serve takes the listener's connections until it is closed, and then returns nil. The
// connections that it took go on.
func (s *Server) Serve(ln net.Listener) error {
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return errors.NewErr(TagAcceptFailed, err)
		}
		select {
		case s.slots <- struct{}{}:
			go func() {
				defer func() { <-s.slots }()
				s.handle(c)
			}()
		default:
			_ = c.Close() // over MaxConns
		}
	}
}

// handle is one client: the greeting, the request, the connection to the destination and the
// reply, then the bytes of both ways until both are done.
func (s *Server) handle(c net.Conn) {
	// Every way out of here ends the client's connection.
	defer func() { _ = c.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), handshakeTimeout)
	defer cancel()
	_ = c.SetDeadline(time.Now().Add(handshakeTimeout)) // a failure shows as a failed read
	if !greet(c) {
		return
	}
	out, rep := s.request(ctx, c)
	if out == nil {
		_ = reply(c, rep, nil)
		return
	}
	// The destination's connection ends with the client's.
	defer func() { _ = out.Close() }()
	if reply(c, repSucceeded, out.LocalAddr()) != nil {
		return
	}
	_ = c.SetDeadline(time.Time{})
	relay(c, out)
}

// greet reads the client's methods and chooses "no authentication", or says that there is
// none it can use and returns false.
func greet(c net.Conn) bool {
	var h [2]byte
	if _, err := io.ReadFull(c, h[:]); err != nil || h[0] != socksVersion {
		return false
	}
	methods := make([]byte, h[1])
	if _, err := io.ReadFull(c, methods); err != nil {
		return false
	}
	for _, m := range methods {
		if m == methodNoAuth {
			_, err := c.Write([]byte{socksVersion, methodNoAuth})
			return err == nil
		}
	}
	_, _ = c.Write([]byte{socksVersion, methodNoAcceptable})
	return false
}

// request reads the client's request and connects to its destination: the connection, or nil
// and the reply that says why not.
func (s *Server) request(ctx context.Context, c net.Conn) (net.Conn, byte) {
	var h [4]byte
	if _, err := io.ReadFull(c, h[:]); err != nil || h[0] != socksVersion {
		return nil, repGeneralFailure
	}
	var name string
	var addrs []netip.Addr
	switch h[3] {
	case atypIPv4, atypIPv6:
		b := make([]byte, 4)
		if h[3] == atypIPv6 {
			b = make([]byte, 16)
		}
		if _, err := io.ReadFull(c, b); err != nil {
			return nil, repGeneralFailure
		}
		a, _ := netip.AddrFromSlice(b) // 4 or 16 bytes is always an address
		addrs = []netip.Addr{a.Unmap()}
	case atypDomain:
		var n [1]byte
		if _, err := io.ReadFull(c, n[:]); err != nil {
			return nil, repGeneralFailure
		}
		b := make([]byte, n[0])
		if _, err := io.ReadFull(c, b); err != nil {
			return nil, repGeneralFailure
		}
		name = string(b)
	default:
		return nil, repAddressNotSupported
	}
	var p [2]byte
	if _, err := io.ReadFull(c, p[:]); err != nil {
		return nil, repGeneralFailure
	}
	if h[1] != cmdConnect {
		return nil, repCommandNotSupported
	}
	port := binary.BigEndian.Uint16(p[:])
	if name != "" {
		found, err := s.resolver.Lookup(ctx, name)
		if err != nil {
			return nil, repHostUnreachable
		}
		addrs = found
	}
	return s.connect(ctx, addrs, port)
}

// connect connects to the first address that answers, after the refused ones are left out.
func (s *Server) connect(ctx context.Context, addrs []netip.Addr, port uint16) (net.Conn, byte) {
	rep := byte(repNotAllowed)
	for _, a := range addrs {
		if s.refused(a) {
			continue
		}
		out, err := s.dial(ctx, "tcp", net.JoinHostPort(a.String(), strconv.Itoa(int(port))))
		if err == nil {
			return out, repSucceeded
		}
		rep = dialReply(err)
		if ctx.Err() != nil {
			break
		}
	}
	return nil, rep
}

// dialReply is the reply for a connection that failed with err.
func dialReply(err error) byte {
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		return repConnectionRefused
	case errors.Is(err, syscall.ENETUNREACH):
		return repNetworkUnreachable
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, context.DeadlineExceeded), isTimeout(err):
		return repHostUnreachable
	}
	return repGeneralFailure
}

// isTimeout says whether err is a network timeout.
func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// reply writes the server's reply with the address that it is bound to, or with 0.0.0.0:0.
func reply(c net.Conn, rep byte, bound net.Addr) error {
	m := []byte{socksVersion, rep, 0}
	ap := netip.AddrPortFrom(netip.IPv4Unspecified(), 0)
	if t, ok := bound.(*net.TCPAddr); ok {
		ap = t.AddrPort()
	}
	if a := ap.Addr().Unmap(); a.Is4() {
		b := a.As4()
		m = append(append(m, atypIPv4), b[:]...)
	} else {
		b := a.As16()
		m = append(append(m, atypIPv6), b[:]...)
	}
	m = binary.BigEndian.AppendUint16(m, ap.Port())
	_, err := c.Write(m)
	return err
}

// closeWriter is a connection that can end its writing alone (TCP).
type closeWriter interface {
	CloseWrite() error
}

// relay copies the bytes of both ways; the end of one way is passed on as the end of writing
// to the other side. It returns when both ways are done, or at once when one of them failed.
func relay(client, out net.Conn) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		copyWay(out, client)
	}()
	copyWay(client, out)
	<-done
}

// copyWay copies one way of relay. When it failed, both connections end, and the other way
// with them.
func copyWay(dst, src net.Conn) {
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = src.Close()
		return
	}
	halfClose(dst)
}

// halfClose ends the writing to c, or all of c when it cannot end only that.
func halfClose(c net.Conn) {
	if cw, ok := c.(closeWriter); ok {
		_ = cw.CloseWrite()
		return
	}
	_ = c.Close()
}
