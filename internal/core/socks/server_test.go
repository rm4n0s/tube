// SPDX-License-Identifier: GPL-2.0-only

package socks

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"syscall"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/errtest"
)

// startServer serves srv on 127.0.0.1 until the test ends, and gives its address.
func startServer(t *testing.T, srv *Server) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	t.Cleanup(func() {
		_ = l.Close()
		if err := <-done; err != nil {
			t.Errorf("Serve: %v", err)
		}
	})
	return l.Addr().String()
}

// loopbackServer is a server that lets the test's servers on 127.0.0.1 be reached.
func loopbackServer(r *Resolver) *Server {
	s := NewServer(r)
	s.refused = func(a netip.Addr) bool { return a.IsUnspecified() }
	return s
}

// dialSOCKS connects to the server and greets it with the methods; it gives the connection and
// the method that the server chose.
func dialSOCKS(t *testing.T, addr string, methods ...byte) (net.Conn, byte) {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.Write(append([]byte{5, byte(len(methods))}, methods...)); err != nil {
		t.Fatal(err)
	}
	var r [2]byte
	if _, err := io.ReadFull(c, r[:]); err != nil {
		t.Fatal(err)
	}
	if r[0] != 5 {
		t.Fatalf("version %d", r[0])
	}
	return c, r[1]
}

// connect sends a CONNECT (or cmd) to the address bytes of atyp and the port, and gives the
// reply's code and bound address.
func connect(t *testing.T, c net.Conn, cmd, atyp byte, addr []byte, port uint16) (byte, netip.AddrPort) {
	t.Helper()
	m := []byte{5, cmd, 0, atyp}
	if atyp == atypDomain {
		m = append(m, byte(len(addr)))
	}
	m = binary.BigEndian.AppendUint16(append(m, addr...), port)
	if _, err := c.Write(m); err != nil {
		t.Fatal(err)
	}
	var h [4]byte
	if _, err := io.ReadFull(c, h[:]); err != nil {
		t.Fatal(err)
	}
	size := 4
	if h[3] == atypIPv6 {
		size = 16
	}
	b := make([]byte, size+2)
	if _, err := io.ReadFull(c, b); err != nil {
		t.Fatal(err)
	}
	a, _ := netip.AddrFromSlice(b[:size])
	return h[1], netip.AddrPortFrom(a, binary.BigEndian.Uint16(b[size:]))
}

// echoes checks that what is written on c comes back.
func echoes(t *testing.T, c net.Conn) {
	t.Helper()
	if _, err := c.Write([]byte("hello through tube-socks")); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len("hello through tube-socks"))
	if _, err := io.ReadFull(c, got); err != nil || string(got) != "hello through tube-socks" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestConnectByAddress(t *testing.T) {
	echo := startEcho(t)
	addr := startServer(t, loopbackServer(resolverFor(Config{})))
	c, method := dialSOCKS(t, addr, 2, methodNoAuth)
	if method != methodNoAuth {
		t.Fatalf("method %d", method)
	}
	ip := echo.Addr().As4()
	rep, bound := connect(t, c, cmdConnect, atypIPv4, ip[:], echo.Port())
	if rep != repSucceeded || bound.Addr() != mustAddr("127.0.0.1") || bound.Port() == 0 {
		t.Fatalf("reply %d, bound %v", rep, bound)
	}
	echoes(t, c)
	// The end of the client's writing reaches the destination, whose end comes back.
	if err := c.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if rest, err := io.ReadAll(c); err != nil || len(rest) != 0 {
		t.Fatalf("after the half close: %q, %v", rest, err)
	}
}

func TestConnectByName(t *testing.T) {
	echo := startEcho(t)
	dns := startDNS(t, zone(map[string][]netip.Addr{"echo.example.org": {echo.Addr()}}))
	addr := startServer(t, loopbackServer(resolverFor(Config{Servers: []netip.AddrPort{dns.addr}})))
	c, _ := dialSOCKS(t, addr, methodNoAuth)
	if rep, _ := connect(t, c, cmdConnect, atypDomain, []byte("echo.example.org"), echo.Port()); rep != repSucceeded {
		t.Fatalf("reply %d", rep)
	}
	echoes(t, c)
	if q := dns.asked(); len(q) != 1 || q[0].name != "echo.example.org" {
		t.Fatalf("the DNS server was asked %v", q)
	}
}

func TestConnectIPv6(t *testing.T) {
	l, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Skip("no ::1 here:", err)
	}
	_ = l.Close()
	addr := startServer(t, NewServer(resolverFor(Config{})))
	c, _ := dialSOCKS(t, addr, methodNoAuth)
	ip := mustAddr("::1").As16()
	if rep, _ := connect(t, c, cmdConnect, atypIPv6, ip[:], 9); rep != repNotAllowed {
		t.Fatalf("::1: reply %d", rep)
	}
}

func TestConnectRefusals(t *testing.T) {
	dns := startDNS(t, zone(map[string][]netip.Addr{"loop.example.org": {mustAddr("127.0.0.1")}}))
	r := resolverFor(Config{Servers: []netip.AddrPort{dns.addr}})
	addr := startServer(t, NewServer(r))
	loop := mustAddr("127.0.0.1").As4()
	zero := mustAddr("0.0.0.0").As4()
	for _, tc := range []struct {
		name string
		cmd  byte
		atyp byte
		addr []byte
		want byte
	}{
		{"the loopback", cmdConnect, atypIPv4, loop[:], repNotAllowed},
		{"the unspecified address", cmdConnect, atypIPv4, zero[:], repNotAllowed},
		{"a name of the loopback", cmdConnect, atypDomain, []byte("loop.example.org"), repNotAllowed},
		{"a name not found", cmdConnect, atypDomain, []byte("none.example.org"), repHostUnreachable},
		{"BIND", 2, atypIPv4, loop[:], repCommandNotSupported},
		{"UDP ASSOCIATE", 3, atypIPv4, loop[:], repCommandNotSupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := dialSOCKS(t, addr, methodNoAuth)
			if rep, _ := connect(t, c, tc.cmd, tc.atyp, tc.addr, 80); rep != tc.want {
				t.Fatalf("reply %d, want %d", rep, tc.want)
			}
			if _, err := c.Read(make([]byte, 1)); err != io.EOF {
				t.Fatalf("the connection stays: %v", err)
			}
		})
	}
}

func TestConnectRefusedByDestination(t *testing.T) {
	addr := startServer(t, loopbackServer(resolverFor(Config{})))
	c, _ := dialSOCKS(t, addr, methodNoAuth)
	loop := mustAddr("127.0.0.1").As4()
	if rep, _ := connect(t, c, cmdConnect, atypIPv4, loop[:], closedPort(t)); rep != repConnectionRefused {
		t.Fatalf("reply %d", rep)
	}
}

func TestBadGreetingAndRequest(t *testing.T) {
	addr := startServer(t, NewServer(resolverFor(Config{})))
	c, method := dialSOCKS(t, addr, 2) // only username and password
	if method != methodNoAcceptable {
		t.Fatalf("method %d", method)
	}
	if _, err := c.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("the connection stays: %v", err)
	}

	c, _ = dialSOCKS(t, addr, methodNoAuth)
	if _, err := c.Write([]byte{5, cmdConnect, 0, 5}); err != nil {
		t.Fatal(err)
	}
	var h [4]byte
	if _, err := io.ReadFull(c, h[:]); err != nil || h[1] != repAddressNotSupported {
		t.Fatalf("an unknown address type: %v, %v", h, err)
	}

	// Another version than 5 ends the connection with no answer.
	c2, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c2.Close() }()
	_ = c2.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := c2.Write([]byte{4, 1, 0}); err != nil {
		t.Fatal(err)
	}
	// The server closes with bytes unread, which may reset the connection.
	if b, err := io.ReadAll(c2); len(b) != 0 || (err != nil && !errors.Is(err, syscall.ECONNRESET)) {
		t.Fatalf("SOCKS4: %v, %v", b, err)
	}

	// A request of another version gets a general failure.
	c, _ = dialSOCKS(t, addr, methodNoAuth)
	if _, err := c.Write([]byte{4, cmdConnect, 0, atypIPv4, 1, 2, 3, 4, 0, 80}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(c, h[:]); err != nil || h[1] != repGeneralFailure {
		t.Fatalf("a request of version 4: %v, %v", h, err)
	}
}

func TestMaxConns(t *testing.T) {
	srv := NewServer(resolverFor(Config{}))
	srv.slots = make(chan struct{}, 1)
	addr := startServer(t, srv)
	first, _ := dialSOCKS(t, addr, methodNoAuth) // it holds the one slot
	second, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Close() }()
	_ = second.SetDeadline(time.Now().Add(10 * time.Second))
	if b, err := io.ReadAll(second); err != nil || len(b) != 0 {
		t.Fatalf("over the limit: %v, %v", b, err)
	}
	_ = first.Close()
}

// failingListener fails its Accept with err.
type failingListener struct {
	net.Listener
	err error
}

func (f failingListener) Accept() (net.Conn, error) { return nil, f.err }

func TestServeAcceptFailed(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	err = NewServer(resolverFor(Config{})).Serve(failingListener{Listener: l, err: syscall.EMFILE})
	errtest.Route(t, err, "Server.Serve.SocksAcceptFailed")
}

func TestDialReply(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want byte
	}{
		{syscall.ECONNREFUSED, repConnectionRefused},
		{syscall.ENETUNREACH, repNetworkUnreachable},
		{syscall.EHOSTUNREACH, repHostUnreachable},
		{&net.OpError{Op: "dial", Err: timeoutError{}}, repHostUnreachable},
		{syscall.EPERM, repGeneralFailure},
	} {
		if got := dialReply(tc.err); got != tc.want {
			t.Errorf("%v: %d, want %d", tc.err, got, tc.want)
		}
	}
}

// timeoutError is a network timeout.
type timeoutError struct{}

func (timeoutError) Error() string   { return "timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

func TestReplyIPv6(t *testing.T) {
	a, b := net.Pipe()
	defer func() { _ = a.Close(); _ = b.Close() }()
	go func() {
		_ = reply(a, repSucceeded, &net.TCPAddr{IP: net.ParseIP("2001:db8::1"), Port: 1080})
	}()
	got := make([]byte, 22)
	if _, err := io.ReadFull(b, got); err != nil {
		t.Fatal(err)
	}
	ip := mustAddr("2001:db8::1").As16()
	want := append(append([]byte{5, 0, 0, atypIPv6}, ip[:]...), 0x04, 0x38)
	if !bytes.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
}
