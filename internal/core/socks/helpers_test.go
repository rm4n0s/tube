// SPDX-License-Identifier: GPL-2.0-only

package socks

import (
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"testing"

	"github.com/rm4n0s/tube/internal/core/dnstest"
)

// query is one question that the test's DNS server was asked.
type query struct {
	name  string
	qtype uint16
	tcp   bool
}

// dnsServer is a DNS server of the test on 127.0.0.1, over UDP and TCP on the same port. answer
// gives the reply to a query; nil is no reply.
type dnsServer struct {
	addr   netip.AddrPort
	answer func(q []byte, tcp bool) []byte

	mu      sync.Mutex
	queries []query
}

// startDNS starts a DNS server that answers with answer until the test ends.
func startDNS(t *testing.T, answer func(q []byte, tcp bool) []byte) *dnsServer {
	t.Helper()
	s := &dnsServer{answer: answer}
	var udp net.PacketConn
	var tcp net.Listener
	for range 20 {
		u, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := u.LocalAddr().(*net.UDPAddr).Port
		l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
		if err == nil {
			udp, tcp = u, l
			break
		}
		_ = u.Close()
	}
	if udp == nil {
		t.Fatal("no port free for UDP and TCP at once")
	}
	s.addr = udp.LocalAddr().(*net.UDPAddr).AddrPort()
	t.Cleanup(func() {
		_ = udp.Close()
		_ = tcp.Close()
	})
	go s.serveUDP(udp)
	go s.serveTCP(tcp)
	return s
}

func (s *dnsServer) record(q []byte, tcp bool) {
	name, qtype, _, _ := dnstest.Question(q)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queries = append(s.queries, query{name: name, qtype: qtype, tcp: tcp})
}

// asked is what the server was asked, in order.
func (s *dnsServer) asked() []query {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]query(nil), s.queries...)
}

func (s *dnsServer) serveUDP(c net.PacketConn) {
	buf := make([]byte, 1500)
	for {
		n, from, err := c.ReadFrom(buf)
		if err != nil {
			return
		}
		q := append([]byte(nil), buf[:n]...)
		s.record(q, false)
		if m := s.answer(q, false); m != nil {
			_, _ = c.WriteTo(m, from)
		}
	}
}

func (s *dnsServer) serveTCP(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go func() {
			defer func() { _ = c.Close() }()
			var size [2]byte
			if _, err := io.ReadFull(c, size[:]); err != nil {
				return
			}
			q := make([]byte, binary.BigEndian.Uint16(size[:]))
			if _, err := io.ReadFull(c, q); err != nil {
				return
			}
			s.record(q, true)
			m := s.answer(q, true)
			if m == nil {
				return
			}
			_, _ = c.Write(binary.BigEndian.AppendUint16(nil, uint16(len(m))))
			_, _ = c.Write(m)
		}()
	}
}

// zone answers from a map of names to addresses, NXDOMAIN for any other name.
func zone(names map[string][]netip.Addr) func(q []byte, tcp bool) []byte {
	return func(q []byte, _ bool) []byte {
		name, qtype, _, ok := dnstest.Question(q)
		if !ok {
			return nil
		}
		addrs, found := names[name]
		if !found {
			return dnstest.Answer(q, netip.Addr{}, false)
		}
		for _, a := range addrs {
			if (qtype == dnstest.TypeA) == a.Is4() {
				return dnstest.Answer(q, a, true)
			}
		}
		return dnstest.Answer(q, netip.Addr{}, true)
	}
}

// withFlags is the answer m with flags added to its header.
func withFlags(m []byte, flags uint16) []byte {
	m = append([]byte(nil), m...)
	binary.BigEndian.PutUint16(m[2:], binary.BigEndian.Uint16(m[2:])|flags)
	return m
}

// startEcho starts a TCP server on 127.0.0.1 that sends back what it gets, until the test ends.
func startEcho(t *testing.T) netip.AddrPort {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				_, _ = io.Copy(c, c)
			}()
		}
	}()
	return l.Addr().(*net.TCPAddr).AddrPort()
}

// closedPort is a port of 127.0.0.1 on which nothing listens.
func closedPort(t *testing.T) uint16 {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return uint16(port)
}

func mustAddr(s string) netip.Addr { return netip.MustParseAddr(s) }
