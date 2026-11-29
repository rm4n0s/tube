// SPDX-License-Identifier: GPL-2.0-only

package sandbox

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/core/packettest"
)

// The addresses of the tests: the tunnel's (A), the machine's own that pf leaves on the
// packets (S), a remote end (R) and a router on the way (H).
var (
	tunnel4  = netip.MustParseAddr("10.8.0.2")
	tunnel6  = netip.MustParseAddr("fd00:8::2")
	machine4 = netip.MustParseAddr("192.168.0.114")
	machine6 = netip.MustParseAddr("2001:db8:1::114")
	remote4  = netip.MustParseAddrPort("93.184.216.34:443")
	remote6  = netip.MustParseAddrPort("[2001:db8:2::1]:443")
	router4  = netip.MustParseAddr("198.51.100.1")
	router6  = netip.MustParseAddr("2001:db8:3::1")
)

// family is one address family of the tests.
type family struct {
	name    string
	tunnel  netip.Addr
	machine netip.Addr
	remote  netip.AddrPort
	router  netip.Addr
}

var families = []family{
	{"IPv4", tunnel4, machine4, remote4, router4},
	{"IPv6", tunnel6, machine6, remote6, router6},
}

// newRewriter is a Rewriter for both families with a fake clock.
func newRewriter() (*Rewriter, *clock.Fake) {
	clk := clock.NewFake(time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC))
	return NewRewriter(clk, tunnel4, tunnel6), clk
}

// mustValid fails the test when a checksum of the packet is wrong.
func mustValid(t *testing.T, what string, packet []byte) {
	t.Helper()
	if ok, why := packettest.Valid(packet); !ok {
		t.Errorf("%s: %s is wrong: % x", what, why, packet)
	}
}

// local is the application's address and port on the machine.
func local(f family, port uint16) netip.AddrPort { return netip.AddrPortFrom(f.machine, port) }

// inTunnel is the application's address and port as the VPN sees it.
func inTunnel(f family, port uint16) netip.AddrPort { return netip.AddrPortFrom(f.tunnel, port) }

func TestRewriterTCPAndUDP(t *testing.T) {
	type build func(src, dst netip.AddrPort, payload []byte) []byte
	tcp := func(src, dst netip.AddrPort, payload []byte) []byte {
		return packettest.TCP(src, dst, packettest.FlagACK|packettest.FlagPSH, payload)
	}
	for _, f := range families {
		for _, proto := range []struct {
			name  string
			build build
		}{{"TCP", tcp}, {"UDP", packettest.UDP}} {
			t.Run(f.name+" "+proto.name, func(t *testing.T) {
				r, _ := newRewriter()
				out := proto.build(local(f, 50000), f.remote, []byte("a request"))
				if !r.Out(out) {
					t.Fatal("Out dropped the packet")
				}
				// The packet is as if the application had sent it from the tunnel's
				// address, checksums included.
				if want := proto.build(inTunnel(f, 50000), f.remote, []byte("a request")); !bytes.Equal(out, want) {
					t.Errorf("after Out:\n% x\nwant\n% x", out, want)
				}
				mustValid(t, "after Out", out)
				in := proto.build(f.remote, inTunnel(f, 50000), []byte("an answer"))
				if !r.In(in) {
					t.Fatal("In dropped the answer")
				}
				if want := proto.build(f.remote, local(f, 50000), []byte("an answer")); !bytes.Equal(in, want) {
					t.Errorf("after In:\n% x\nwant\n% x", in, want)
				}
				mustValid(t, "after In", in)
				if c := r.Counters(); c.Out != 1 || c.In != 1 || c != (RewriterCounters{Out: 1, In: 1}) {
					t.Errorf("the counters are %+v", c)
				}
			})
		}
	}
}

// TestUDPWithoutAChecksum: a UDP datagram over IPv4 without a checksum (0) keeps none.
func TestUDPWithoutAChecksum(t *testing.T) {
	r, _ := newRewriter()
	out := packettest.UDP4(local(families[0], 5353), remote4, []byte("no sum"))
	if !r.Out(out) {
		t.Fatal("Out dropped the packet")
	}
	if want := packettest.UDP4(inTunnel(families[0], 5353), remote4, []byte("no sum")); !bytes.Equal(out, want) {
		t.Errorf("after Out:\n% x\nwant\n% x", out, want)
	}
	mustValid(t, "after Out", out)
}

// TestTheFlowIsOfTheRightAddress: two machines' addresses (two interfaces) to two remote ends
// each get theirs back.
func TestTheFlowIsOfTheRightAddress(t *testing.T) {
	r, _ := newRewriter()
	wifi, wired := machine4, netip.MustParseAddr("10.0.1.7")
	other := netip.MustParseAddrPort("203.0.113.9:53")
	for _, c := range []struct {
		from netip.Addr
		to   netip.AddrPort
	}{{wifi, remote4}, {wired, other}} {
		if !r.Out(packettest.UDP(netip.AddrPortFrom(c.from, 40000), c.to, []byte("q"))) {
			t.Fatal("Out dropped a packet")
		}
	}
	for _, c := range []struct {
		from netip.AddrPort
		want netip.Addr
	}{{remote4, wifi}, {other, wired}} {
		in := packettest.UDP(c.from, inTunnel(families[0], 40000), []byte("a"))
		if !r.In(in) {
			t.Fatalf("In dropped the answer of %v", c.from)
		}
		if got := packettest.Dst(in); got != c.want {
			t.Errorf("the answer of %v goes to %v, want %v", c.from, got, c.want)
		}
	}
}

func TestRewriterDrops(t *testing.T) {
	f := families[0]
	routing := packettest.UDP(local(families[1], 1), remote6, []byte("x"))
	// A routing header (type 0, no addresses left) between the IPv6 header and UDP.
	routing = append(append(append([]byte(nil), routing[:40]...), packettest.UDP(local(families[1], 1), remote6, nil)[6], 0, 0, 0, 0, 0, 0, 0), routing[40:]...)
	routing[6] = 43
	binary.BigEndian.PutUint16(routing[4:], binary.BigEndian.Uint16(routing[4:])+8)
	tests := []struct {
		name   string
		out    bool
		packet []byte
		want   RewriterCounters
	}{
		{"from the tunnel, of no flow", false, packettest.UDP(f.remote, inTunnel(f, 50000), []byte("x")), RewriterCounters{NoFlow: 1}},
		{"from the tunnel, to another address", false, packettest.UDP(f.remote, local(f, 50000), []byte("x")), RewriterCounters{NoFlow: 1}},
		{"an echo request out", true, packettest.EchoRequest4(f.machine, f.remote.Addr(), 1, 1), RewriterCounters{NotTCPUDP: 1}},
		{"an echo reply in", false, packettest.EchoReply4(packettest.EchoRequest4(f.tunnel, f.remote.Addr(), 1, 1)), RewriterCounters{NotTCPUDP: 1}},
		{"ICMPv6 echo out", true, packettest.EchoRequest6(machine6, remote6.Addr(), 1, 1), RewriterCounters{NotTCPUDP: 1}},
		{"empty", true, nil, RewriterCounters{Malformed: 1}},
		{"not IP", true, []byte{0x20, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19}, RewriterCounters{Malformed: 1}},
		{"cut short", true, packettest.UDP(local(f, 1), f.remote, []byte("cut"))[:24], RewriterCounters{Malformed: 1}},
		{"a TCP header cut short", true, func() []byte {
			p := packettest.TCP(local(f, 1), f.remote, packettest.FlagACK, nil)[:30]
			binary.BigEndian.PutUint16(p[2:], 30)
			p[10], p[11] = 0, 0
			binary.BigEndian.PutUint16(p[10:], packettest.Checksum(p[:20]))
			return p
		}(), RewriterCounters{Malformed: 1}},
		{"an IPv6 routing header", true, routing, RewriterCounters{Malformed: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := newRewriter()
			before := append([]byte(nil), tt.packet...)
			var keep bool
			if tt.out {
				keep = r.Out(tt.packet)
			} else {
				keep = r.In(tt.packet)
			}
			if keep {
				t.Error("the packet was kept")
			}
			if !bytes.Equal(tt.packet, before) {
				t.Error("a dropped packet was changed")
			}
			if c := r.Counters(); c != tt.want {
				t.Errorf("the counters are %+v, want %+v", c, tt.want)
			}
		})
	}
	t.Run("a family without an address", func(t *testing.T) {
		clk := clock.NewFake(time.Now())
		r := NewRewriter(clk, tunnel4, netip.Addr{})
		if r.Out(packettest.UDP(local(families[1], 1), remote6, []byte("x"))) {
			t.Error("an IPv6 packet was kept")
		}
		if r.In(packettest.UDP(remote6, inTunnel(families[1], 1), []byte("x"))) {
			t.Error("an IPv6 answer was kept")
		}
		if c := r.Counters(); c != (RewriterCounters{NoAddress: 2}) {
			t.Errorf("the counters are %+v", c)
		}
	})
}

// TestICMPErrorsFromTheTunnel: "fragmentation needed" and "packet too big" of a flow reach the
// application, with its address in the error and in the packet inside, quoted whole or cut
// short; one of no flow is dropped.
func TestICMPErrorsFromTheTunnel(t *testing.T) {
	for _, f := range families {
		typ, code := byte(packettest.ICMPUnreachable), byte(packettest.ICMPFragNeeded)
		if f.tunnel.Is6() {
			typ, code = packettest.ICMP6TooBig, 0
		}
		for _, quote := range []struct {
			name string
			cut  int // 0 for the whole packet
		}{{"whole", 0}, {"cut short", 48}} {
			t.Run(f.name+" "+quote.name, func(t *testing.T) {
				r, _ := newRewriter()
				sent := packettest.TCP(local(f, 50000), f.remote, packettest.FlagACK, bytes.Repeat([]byte("d"), 64))
				if !r.Out(sent) {
					t.Fatal("Out dropped the packet")
				}
				q := sent
				if quote.cut > 0 {
					q = sent[:quote.cut]
				}
				icmp := packettest.ICMPError(f.router, f.tunnel, typ, code, 1400, q)
				if !r.In(icmp) {
					t.Fatalf("In dropped the error; counters %+v", r.Counters())
				}
				mustValid(t, "after In", icmp)
				if got := packettest.Dst(icmp); got != f.machine {
					t.Errorf("the error goes to %v", got)
				}
				innerAt := 20 + 8
				if f.tunnel.Is6() {
					innerAt = 40 + 8
				}
				if got := packettest.Src(icmp[innerAt:]); got != f.machine {
					t.Errorf("the packet inside is from %v", got)
				}
				// What the application sent, as it sent it: the quote is the original packet.
				original := packettest.TCP(local(f, 50000), f.remote, packettest.FlagACK, bytes.Repeat([]byte("d"), 64))
				if quote.cut > 0 {
					original = original[:quote.cut]
				}
				if !bytes.Equal(icmp[innerAt:], original) {
					t.Errorf("the packet inside:\n% x\nwant\n% x", icmp[innerAt:], original)
				}
			})
		}
		t.Run(f.name+" of no flow", func(t *testing.T) {
			r, _ := newRewriter()
			sent := packettest.TCP(inTunnel(f, 50000), f.remote, packettest.FlagACK, nil)
			if r.In(packettest.ICMPError(f.router, f.tunnel, typ, code, 1400, sent)) {
				t.Error("the error was kept")
			}
			if c := r.Counters(); c != (RewriterCounters{NoFlow: 1}) {
				t.Errorf("the counters are %+v", c)
			}
		})
	}
}

// TestICMPErrorsToTheTunnel: an ICMP error that the machine sends about a packet of a flow
// goes to the VPN from the tunnel's address, about the packet as the VPN sent it.
func TestICMPErrorsToTheTunnel(t *testing.T) {
	for _, f := range families {
		t.Run(f.name, func(t *testing.T) {
			r, _ := newRewriter()
			if !r.Out(packettest.UDP(local(f, 40000), f.remote, []byte("q"))) {
				t.Fatal("Out dropped the packet")
			}
			answer := packettest.UDP(f.remote, inTunnel(f, 40000), []byte("a"))
			if !r.In(answer) {
				t.Fatal("In dropped the answer")
			}
			typ := byte(packettest.ICMPUnreachable)
			if f.tunnel.Is6() {
				typ = packettest.ICMP6Unreachable
			}
			icmp := packettest.ICMPError(f.machine, f.remote.Addr(), typ, 3, 0, answer)
			if !r.Out(icmp) {
				t.Fatalf("Out dropped the error; counters %+v", r.Counters())
			}
			mustValid(t, "after Out", icmp)
			want := packettest.ICMPError(f.tunnel, f.remote.Addr(), typ, 3, 0, packettest.UDP(f.remote, inTunnel(f, 40000), []byte("a")))
			if !bytes.Equal(icmp, want) {
				t.Errorf("after Out:\n% x\nwant\n% x", icmp, want)
			}
		})
	}
	t.Run("of no flow", func(t *testing.T) {
		r, _ := newRewriter()
		about := packettest.UDP(remote4, local(families[0], 40000), []byte("a"))
		if r.Out(packettest.ICMPError(machine4, remote4.Addr(), packettest.ICMPUnreachable, 3, 0, about)) {
			t.Error("the error was kept")
		}
		if c := r.Counters(); c != (RewriterCounters{NotTCPUDP: 1}) {
			t.Errorf("the counters are %+v", c)
		}
	})
}

// TestFragments: both fragments of a datagram go out from the tunnel's address and come back
// to the machine's, and put together again their checksums are right; a fragment that is not
// the first, from a remote end of no flow, is dropped.
func TestFragments(t *testing.T) {
	payload := bytes.Repeat([]byte("0123456789abcdef"), 8)
	for _, f := range families {
		t.Run(f.name, func(t *testing.T) {
			r, _ := newRewriter()
			first, second := packettest.Fragments(packettest.UDP(local(f, 40000), f.remote, payload), 64)
			if !r.Out(first) || !r.Out(second) {
				t.Fatalf("Out dropped a fragment; counters %+v", r.Counters())
			}
			whole := packettest.Reassemble(first, second)
			mustValid(t, "out, put together", whole)
			if want := packettest.UDP(inTunnel(f, 40000), f.remote, payload); !bytes.Equal(whole, want) {
				t.Errorf("out, put together:\n% x\nwant\n% x", whole, want)
			}
			first, second = packettest.Fragments(packettest.UDP(f.remote, inTunnel(f, 40000), payload), 64)
			// The second comes first.
			if !r.In(second) || !r.In(first) {
				t.Fatalf("In dropped a fragment; counters %+v", r.Counters())
			}
			whole = packettest.Reassemble(first, second)
			mustValid(t, "in, put together", whole)
			if want := packettest.UDP(f.remote, local(f, 40000), payload); !bytes.Equal(whole, want) {
				t.Errorf("in, put together:\n% x\nwant\n% x", whole, want)
			}
		})
		t.Run(f.name+" of a flow that only answers", func(t *testing.T) {
			// The application asked once; the answers keep the flow alive, and their
			// fragments too, long after the question.
			r, clk := newRewriter()
			if !r.Out(packettest.UDP(local(f, 40000), f.remote, []byte("q"))) {
				t.Fatal("Out dropped the packet")
			}
			for range 3 {
				clk.Advance(udpTimeout - time.Second)
				first, second := packettest.Fragments(packettest.UDP(f.remote, inTunnel(f, 40000), payload), 64)
				if !r.In(first) || !r.In(second) {
					t.Fatalf("In dropped a fragment; counters %+v", r.Counters())
				}
				if got := packettest.Dst(second); got != f.machine {
					t.Errorf("the second fragment goes to %v", got)
				}
			}
		})
		t.Run(f.name+" of no flow", func(t *testing.T) {
			r, _ := newRewriter()
			_, second := packettest.Fragments(packettest.UDP(f.remote, inTunnel(f, 40000), payload), 64)
			if r.In(second) {
				t.Error("the fragment was kept")
			}
			if c := r.Counters(); c != (RewriterCounters{NoFlow: 1}) {
				t.Errorf("the counters are %+v", c)
			}
		})
	}
}

// TestFlowsAreForgotten: a flow lives as long as pf's state for it.
func TestFlowsAreForgotten(t *testing.T) {
	f := families[0]
	type step struct {
		out   bool
		flags byte
	}
	tcp := func(s step) []byte {
		if s.out {
			return packettest.TCP(local(f, 50000), f.remote, s.flags, nil)
		}
		return packettest.TCP(f.remote, inTunnel(f, 50000), s.flags, nil)
	}
	tests := []struct {
		name  string
		steps []step
		udp   bool
		alive time.Duration // still known after this
		gone  time.Duration // forgotten after this
	}{
		{"UDP", nil, true, 59 * time.Second, 61 * time.Second},
		{"TCP, only a SYN", []step{{true, packettest.FlagSYN}}, false, 119 * time.Second, 121 * time.Second},
		{"TCP, established", []step{{true, packettest.FlagSYN}, {false, packettest.FlagSYN | packettest.FlagACK}, {true, packettest.FlagACK}}, false, 23 * time.Hour, 25 * time.Hour},
		{"TCP, one FIN", []step{{true, packettest.FlagSYN}, {false, packettest.FlagSYN | packettest.FlagACK}, {true, packettest.FlagFIN | packettest.FlagACK}}, false, 899 * time.Second, 901 * time.Second},
		{"TCP, both FINs", []step{{true, packettest.FlagSYN}, {false, packettest.FlagSYN | packettest.FlagACK}, {true, packettest.FlagFIN | packettest.FlagACK}, {false, packettest.FlagFIN | packettest.FlagACK}}, false, 44 * time.Second, 46 * time.Second},
		{"TCP, a reset", []step{{true, packettest.FlagSYN}, {false, packettest.FlagRST | packettest.FlagACK}}, false, 89 * time.Second, 91 * time.Second},
	}
	for _, tt := range tests {
		for _, after := range []time.Duration{tt.alive, tt.gone} {
			r, clk := newRewriter()
			if tt.udp {
				if !r.Out(packettest.UDP(local(f, 50000), f.remote, []byte("q"))) {
					t.Fatal("Out dropped the packet")
				}
			}
			for _, s := range tt.steps {
				var ok bool
				if s.out {
					ok = r.Out(tcp(s))
				} else {
					ok = r.In(tcp(s))
				}
				if !ok {
					t.Fatalf("%s: a packet was dropped; counters %+v", tt.name, r.Counters())
				}
			}
			clk.Advance(after)
			var in []byte
			if tt.udp {
				in = packettest.UDP(f.remote, inTunnel(f, 50000), []byte("a"))
			} else {
				in = tcp(step{false, packettest.FlagACK})
			}
			if got, want := r.In(in), after == tt.alive; got != want {
				t.Errorf("%s: after %v the answer is kept: %v, want %v", tt.name, after, got, want)
			}
		}
	}
}

// TestSweep: the flows whose time is over are forgotten, and with them their memory.
func TestSweep(t *testing.T) {
	r, clk := newRewriter()
	for port := uint16(1); port <= 100; port++ {
		if !r.Out(packettest.UDP(local(families[0], port), remote4, []byte("q"))) {
			t.Fatal("Out dropped a packet")
		}
	}
	if n := r.Flows(); n != 100 {
		t.Fatalf("%d flows", n)
	}
	clk.Advance(udpTimeout + sweepEvery)
	// Any packet sweeps.
	r.Out(packettest.UDP(local(families[0], 1000), remote4, []byte("q")))
	if n := r.Flows(); n != 1 {
		t.Errorf("%d flows after the sweep, want 1", n)
	}
}

// TestTooManyFlows: beyond maxFlows a new flow is refused, until old ones are over.
func TestTooManyFlows(t *testing.T) {
	r, clk := newRewriter()
	packet := func(i int) []byte {
		return packettest.UDP(netip.AddrPortFrom(machine4, uint16(1024+i%60000)), netip.AddrPortFrom(remote4.Addr(), uint16(1+i/60000)), nil)
	}
	for i := range maxFlows {
		if !r.Out(packet(i)) {
			t.Fatalf("flow %d was refused", i)
		}
	}
	if r.Out(packet(maxFlows)) {
		t.Fatal("one flow more than maxFlows was kept")
	}
	if c := r.Counters(); c.TooManyFlows != 1 {
		t.Errorf("the counters are %+v", c)
	}
	// A packet of a flow that is known still goes.
	if !r.Out(packet(5)) {
		t.Error("a packet of a known flow was refused")
	}
	clk.Advance(udpTimeout + time.Second)
	if !r.Out(packet(maxFlows)) {
		t.Error("a new flow was refused after the old ones were over")
	}
}

// TestSetAddrs: a new address of one family forgets that family's flows; the same address
// keeps them.
func TestSetAddrs(t *testing.T) {
	r, _ := newRewriter()
	for _, f := range families {
		if !r.Out(packettest.UDP(local(f, 40000), f.remote, []byte("q"))) {
			t.Fatal("Out dropped a packet")
		}
	}
	r.SetAddrs(tunnel4, tunnel6)
	if r.Flows() != 2 {
		t.Fatalf("the same addresses forgot flows: %d", r.Flows())
	}
	newTunnel4 := netip.MustParseAddr("10.8.0.9")
	r.SetAddrs(newTunnel4, tunnel6)
	if r.In(packettest.UDP(remote4, netip.AddrPortFrom(newTunnel4, 40000), []byte("a"))) {
		t.Error("an IPv4 flow of the old address is still known")
	}
	if !r.In(packettest.UDP(remote6, inTunnel(families[1], 40000), []byte("a"))) {
		t.Error("the IPv6 flow was forgotten")
	}
}

// TestRewriterFromTwoGoroutines: Out and In at once (for the race detector).
func TestRewriterFromTwoGoroutines(t *testing.T) {
	r, _ := newRewriter()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := range 2000 {
			r.Out(packettest.UDP(local(families[0], uint16(1000+i%50)), remote4, []byte("q")))
		}
	}()
	go func() {
		defer wg.Done()
		for i := range 2000 {
			r.In(packettest.UDP(remote4, inTunnel(families[0], uint16(1000+i%50)), []byte("a")))
		}
	}()
	wg.Wait()
	if c := r.Counters(); c.Out != 2000 || c.In+c.NoFlow != 2000 {
		t.Errorf("the counters are %+v", c)
	}
}

func TestProbe(t *testing.T) {
	nonce := [NonceSize]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	other := nonce
	other[15] = 0
	probe := ProbePacket(tunnel4, nonce)
	mustValid(t, "the probe", probe)
	withExtra := packettest.UDP(netip.AddrPortFrom(tunnel4, 49152), ProbeDestination(), append(nonce[:], 0))
	first, _ := packettest.Fragments(packettest.UDP(netip.AddrPortFrom(tunnel4, 49152), ProbeDestination(), nonce[:]), 8)
	tests := []struct {
		name   string
		packet []byte
		ok     bool
	}{
		{"the probe", probe, true},
		{"the probe, as a socket sends it", packettest.UDP(netip.AddrPortFrom(tunnel4, 61000), ProbeDestination(), nonce[:]), true},
		{"another nonce", ProbePacket(tunnel4, other), false},
		{"another port", packettest.UDP(netip.AddrPortFrom(tunnel4, 49152), netip.MustParseAddrPort("192.0.2.1:10"), nonce[:]), false},
		{"another address", packettest.UDP(netip.AddrPortFrom(tunnel4, 49152), netip.MustParseAddrPort("192.0.2.2:9"), nonce[:]), false},
		{"more data", withExtra, false},
		{"TCP", packettest.TCP(netip.AddrPortFrom(tunnel4, 49152), ProbeDestination(), 0, nonce[:]), false},
		{"a fragment", first, false},
		{"IPv6", packettest.UDP(netip.AddrPortFrom(tunnel6, 49152), netip.MustParseAddrPort("[2001:db8::1]:9"), nonce[:]), false},
		{"cut short", probe[:30], false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, ok := IsProbe(tt.packet, nonce)
			if ok != tt.ok {
				t.Fatalf("IsProbe says %v", ok)
			}
			if ok && src != tunnel4 {
				t.Errorf("the source is %v", src)
			}
		})
	}
	t.Run("after Out", func(t *testing.T) {
		r, _ := newRewriter()
		p := packettest.UDP(netip.AddrPortFrom(machine4, 61000), ProbeDestination(), nonce[:])
		if !r.Out(p) {
			t.Fatal("Out dropped the probe")
		}
		if src, ok := IsProbe(p, nonce); !ok || src != tunnel4 {
			t.Errorf("IsProbe says %v, %v", src, ok)
		}
	})
}
