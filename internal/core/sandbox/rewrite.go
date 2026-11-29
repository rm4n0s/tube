// SPDX-License-Identifier: GPL-2.0-only

package sandbox

import (
	"encoding/binary"
	"net/netip"
	"sync"
	"time"

	"github.com/rm4n0s/tube/internal/core/clock"
)

// The numbers of the protocols and of the ICMP errors that the Rewriter knows.
const (
	protoICMP   = 1
	protoTCP    = 6
	protoUDP    = 17
	protoICMPv6 = 58

	ip6HopByHop = 0
	ip6Routing  = 43
	ip6Fragment = 44
	ip6DestOpts = 60

	icmpUnreachable   = 3
	icmpTimeExceeded  = 11
	icmpParamProblem  = 12
	icmp6Unreachable  = 1
	icmp6TooBig       = 2
	icmp6TimeExceeded = 3
	icmp6ParamProblem = 4

	tcpFIN = 0x01
	tcpRST = 0x04
)

// maxFlows is how many flows a Rewriter keeps at most; a packet that would start one more is
// dropped and counted.
const maxFlows = 1 << 16

// maxExtensionHeaders is how many IPv6 extension headers a packet may have before its TCP or
// UDP; a packet with more is dropped.
const maxExtensionHeaders = 8

// sweepEvery is how often the Rewriter forgets the flows whose time is over.
const sweepEvery = 10 * time.Second

// The times after which a flow is forgotten: pf's default timeouts (pf.conf(5), which
// `pfctl -s timeouts` shows), so that a flow lives as long as pf's state for it (§19.7).
const (
	tcpFirst       = 120 * time.Second // only the application has sent
	tcpEstablished = 24 * time.Hour    // both sides have sent
	tcpClosing     = 900 * time.Second // one side has sent a FIN
	tcpFinWait     = 45 * time.Second  // both sides have sent a FIN
	tcpClosed      = 90 * time.Second  // a reset
	udpTimeout     = 60 * time.Second
)

// RewriterCounters are what a Rewriter has passed and dropped since it was made.
type RewriterCounters struct {
	// Out and In are the packets passed to the tunnel and from it.
	Out, In uint64
	// NoFlow are packets from the tunnel of no known flow, or not to the tunnel's address.
	NoFlow uint64
	// NotTCPUDP are packets that are neither TCP nor UDP nor an ICMP error of a known flow,
	// both ways.
	NotTCPUDP uint64
	// Malformed are packets cut short, or not IP, or with headers that the Rewriter does not
	// read (an IPv6 routing header, too many extension headers), both ways.
	Malformed uint64
	// NoAddress are packets of a family that the tunnel has no address of.
	NoAddress uint64
	// TooManyFlows are packets that would have started a flow beyond maxFlows.
	TooManyFlows uint64
}

// Rewriter is Tube's side of the macOS device for the addresses of the packets (docs/SPEC.md
// §19.7, D37). A packet that pf sends into the device keeps the source address that the
// machine chose, the address of one of its interfaces; Out puts the tunnel's address in its
// place before the packet goes to the VPN, and remembers, for each flow (protocol, local port,
// remote address and port), the address that it replaced. In writes that address back into
// the destination of the packets that come from the VPN, and into the packet inside an ICMP
// error, so that the application's TCP learns the path's MTU. The checksums (IPv4's, TCP's,
// UDP's, ICMP's) are corrected as RFC 1624 does, without summing the packet again.
//
// What is neither TCP nor UDP nor an ICMP error of a known flow is dropped, both ways, and so is
// a packet from the VPN of no known flow; each is counted. A fragment that is not the first has
// no ports: Out changes its source alone, and In gives it the address of the last flow to its
// source. A flow is forgotten after the time that pf keeps its state.
//
// Out and In change the packet in place; they may be called from two goroutines at once.
type Rewriter struct {
	clock clock.Clock

	mu        sync.Mutex
	addr4     netip.Addr
	addr6     netip.Addr
	flows     map[flowKey]*flow
	remotes   map[remoteKey]*remote
	lastSweep time.Time
	counters  RewriterCounters
}

// flowKey is a flow: the protocol, the local port and the remote address and port.
type flowKey struct {
	proto     uint8
	localPort uint16
	remote    netip.AddrPort
}

// remoteKey is a remote address of a protocol, for the fragments that have no ports.
type remoteKey struct {
	proto  uint8
	remote netip.Addr
}

// flow is what a Rewriter knows of a flow.
type flow struct {
	local   netip.Addr // the address that Out replaced
	expires time.Time
	outSeen bool
	inSeen  bool
	finOut  bool
	finIn   bool
	reset   bool
}

// remote is the local address of the last flow to a remote address.
type remote struct {
	local   netip.Addr
	expires time.Time
}

// NewRewriter makes a Rewriter for a tunnel with the addresses v4 and v6; a zero address is a
// family that the tunnel does not have.
func NewRewriter(clk clock.Clock, v4, v6 netip.Addr) *Rewriter {
	return &Rewriter{
		clock:     clk,
		addr4:     v4,
		addr6:     v6,
		flows:     map[flowKey]*flow{},
		remotes:   map[remoteKey]*remote{},
		lastSweep: clk.Now(),
	}
}

// SetAddrs gives the Rewriter the tunnel's addresses after a reconnect or a switch. The flows of
// a family whose address changed are forgotten: their connections were made from the old one.
func (r *Rewriter) SetAddrs(v4, v6 netip.Addr) {
	r.mu.Lock()
	defer r.mu.Unlock()
	forget := func(is4 bool) {
		for k := range r.flows {
			if k.remote.Addr().Is4() == is4 {
				delete(r.flows, k)
			}
		}
		for k := range r.remotes {
			if k.remote.Is4() == is4 {
				delete(r.remotes, k)
			}
		}
	}
	if v4 != r.addr4 {
		forget(true)
	}
	if v6 != r.addr6 {
		forget(false)
	}
	r.addr4, r.addr6 = v4, v6
}

// Counters are what the Rewriter has passed and dropped so far.
func (r *Rewriter) Counters() RewriterCounters {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.counters
}

// Flows is how many flows the Rewriter knows now, the ones whose time is over included until
// they are swept.
func (r *Rewriter) Flows() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.flows)
}

// ipPacket is where the parts of an IP packet are.
type ipPacket struct {
	v6    bool
	src   int  // the offset of the source address
	dst   int  // the offset of the destination address
	alen  int  // 4 or 16
	ipSum int  // the offset of IPv4's header checksum, or -1
	proto byte // the protocol of what follows the IP headers
	l4    int  // the offset of the TCP, UDP or ICMP header, or -1 in a fragment that is not the first
	end   int  // the end of the packet
	frag  bool // a fragment, the first or another
}

// addr is the address at the offset.
func (p *ipPacket) addr(b []byte, off int) netip.Addr {
	if p.v6 {
		return netip.AddrFrom16([16]byte(b[off : off+16]))
	}
	return netip.AddrFrom4([4]byte(b[off : off+4]))
}

// parseIP reads the IP headers of a packet. A packet inside an ICMP error (quoted) may be cut
// short: its end is then the end of b.
func parseIP(b []byte, quoted bool) (ipPacket, bool) {
	if len(b) < 1 {
		return ipPacket{}, false
	}
	switch b[0] >> 4 {
	case 4:
		if len(b) < 20 {
			return ipPacket{}, false
		}
		hl := int(b[0]&0x0f) * 4
		total := int(binary.BigEndian.Uint16(b[2:]))
		if quoted && total > len(b) {
			total = len(b)
		}
		if hl < 20 || total < hl || total > len(b) {
			return ipPacket{}, false
		}
		p := ipPacket{src: 12, dst: 16, alen: 4, ipSum: 10, proto: b[9], l4: hl, end: total}
		flags := binary.BigEndian.Uint16(b[6:])
		offset := flags & 0x1fff
		p.frag = offset != 0 || flags&0x2000 != 0
		if offset != 0 {
			p.l4 = -1
		}
		return p, true
	case 6:
		if len(b) < 40 {
			return ipPacket{}, false
		}
		total := 40 + int(binary.BigEndian.Uint16(b[4:]))
		if quoted && total > len(b) {
			total = len(b)
		}
		if total > len(b) {
			return ipPacket{}, false
		}
		p := ipPacket{v6: true, src: 8, dst: 24, alen: 16, ipSum: -1, end: total}
		next, off := b[6], 40
		for range maxExtensionHeaders {
			switch next {
			case ip6HopByHop, ip6DestOpts:
				if off+2 > total {
					return ipPacket{}, false
				}
				next, off = b[off], off+(int(b[off+1])+1)*8
			case ip6Fragment:
				if off+8 > total {
					return ipPacket{}, false
				}
				p.frag = true
				offset := binary.BigEndian.Uint16(b[off+2:]) >> 3
				next, off = b[off], off+8
				if offset != 0 {
					p.proto, p.l4 = next, -1
					return p, true
				}
			case ip6Routing:
				// Its last address is the destination that TCP's and UDP's checksums cover;
				// such packets are not read.
				return ipPacket{}, false
			default:
				if off > total {
					return ipPacket{}, false
				}
				p.proto, p.l4 = next, off
				return p, true
			}
		}
		return ipPacket{}, false
	}
	return ipPacket{}, false
}

// shift moves the offsets of a packet that was read at off of a larger one (the packet inside
// an ICMP error) to that larger one.
func (p *ipPacket) shift(off int) {
	p.src += off
	p.dst += off
	if p.ipSum >= 0 {
		p.ipSum += off
	}
	if p.l4 >= 0 {
		p.l4 += off
	}
	p.end += off
}

// ports are the source and the destination ports of a TCP or UDP header, when b has them.
func (p *ipPacket) ports(b []byte) (src, dst uint16, ok bool) {
	if p.l4 < 0 || p.l4+4 > p.end {
		return 0, 0, false
	}
	return binary.BigEndian.Uint16(b[p.l4:]), binary.BigEndian.Uint16(b[p.l4+2:]), true
}

// l4Sum is the offset of the checksum of the TCP or UDP header, or -1 when b does not have it
// whole or it is UDP over IPv4 without a checksum (0).
func (p *ipPacket) l4Sum(b []byte) int {
	if p.l4 < 0 {
		return -1
	}
	at := -1
	switch p.proto {
	case protoTCP:
		at = p.l4 + 16
	case protoUDP:
		at = p.l4 + 6
	}
	if at < 0 || at+2 > p.end {
		return -1
	}
	if p.proto == protoUDP && !p.v6 && binary.BigEndian.Uint16(b[at:]) == 0 {
		return -1
	}
	return at
}

// adjust is the checksum sum after the bytes old became new (RFC 1624, eqn. 3: HC' = ~(~HC +
// ~m + m')), for old and new of an even length at an even offset of what the sum covers.
func adjust(sum uint16, old, new []byte) uint16 {
	s := uint32(^sum)
	for i := 0; i+1 < len(old); i += 2 {
		s += uint32(^binary.BigEndian.Uint16(old[i:]))
		s += uint32(binary.BigEndian.Uint16(new[i:]))
	}
	for s>>16 != 0 {
		s = s&0xffff + s>>16
	}
	return ^uint16(s)
}

// set16 writes v at off of b and corrects the checksums at sums, which cover those two bytes.
func set16(b []byte, off int, v uint16, sums ...int) {
	var nb [2]byte
	binary.BigEndian.PutUint16(nb[:], v)
	change(b, off, nb[:], sums...)
}

// change writes nb at off of b and corrects the checksums at sums, which cover those bytes.
func change(b []byte, off int, nb []byte, sums ...int) {
	for _, s := range sums {
		if s >= 0 {
			binary.BigEndian.PutUint16(b[s:], adjust(binary.BigEndian.Uint16(b[s:]), b[off:off+len(nb)], nb))
		}
	}
	copy(b[off:], nb)
}

// replaceAddr puts a in place of the address at off of the packet p (its source or its
// destination), and corrects IPv4's header checksum, the checksum of its TCP or UDP header, and
// the outer checksums at outer, which cover the whole packet p (an ICMP error's, when p is the
// packet inside it).
func replaceAddr(b []byte, p *ipPacket, off int, a netip.Addr, outer ...int) {
	var nb []byte
	if p.v6 {
		a16 := a.As16()
		nb = a16[:]
	} else {
		a4 := a.As4()
		nb = a4[:]
	}
	old := make([]byte, len(nb))
	copy(old, b[off:off+len(nb)])
	// The checksums that cover the address are corrected first, each with the outer ones
	// that cover the checksum itself.
	if p.ipSum >= 0 {
		set16(b, p.ipSum, adjust(binary.BigEndian.Uint16(b[p.ipSum:]), old, nb), outer...)
	}
	if s := p.l4Sum(b); s >= 0 {
		v := adjust(binary.BigEndian.Uint16(b[s:]), old, nb)
		if p.proto == protoUDP && v == 0 {
			v = 0xffff // 0 is UDP's "no checksum"
		}
		set16(b, s, v, outer...)
	}
	change(b, off, nb, outer...)
}

// isICMPError says whether the ICMP or ICMPv6 header at b is an error, which quotes a packet.
func isICMPError(proto byte, typ byte) bool {
	if proto == protoICMP {
		return typ == icmpUnreachable || typ == icmpTimeExceeded || typ == icmpParamProblem
	}
	return typ == icmp6Unreachable || typ == icmp6TooBig || typ == icmp6TimeExceeded || typ == icmp6ParamProblem
}

// tunnelAddr is the tunnel's address of the packet's family.
func (r *Rewriter) tunnelAddr(p *ipPacket) netip.Addr {
	if p.v6 {
		return r.addr6
	}
	return r.addr4
}

// sweep forgets the flows whose time is over, every sweepEvery, or now when force.
func (r *Rewriter) sweep(now time.Time, force bool) {
	if !force && now.Sub(r.lastSweep) < sweepEvery {
		return
	}
	r.lastSweep = now
	for k, f := range r.flows {
		if !now.Before(f.expires) {
			delete(r.flows, k)
		}
	}
	for k, rm := range r.remotes {
		if !now.Before(rm.expires) {
			delete(r.remotes, k)
		}
	}
}

// lookup is the flow of the key whose time is not over, or nil.
func (r *Rewriter) lookup(k flowKey, now time.Time) *flow {
	f := r.flows[k]
	if f == nil || !now.Before(f.expires) {
		return nil
	}
	return f
}

// see updates a flow's state with a TCP header's flags (when tcp) and its time.
func (f *flow) see(proto byte, out bool, flags byte, now time.Time) {
	if out {
		f.outSeen = true
	} else {
		f.inSeen = true
	}
	if proto == protoTCP {
		if flags&tcpRST != 0 {
			f.reset = true
		}
		if flags&tcpFIN != 0 {
			if out {
				f.finOut = true
			} else {
				f.finIn = true
			}
		}
	}
	f.expires = now.Add(f.timeout(proto))
}

// timeout is how long the flow lives after its last packet, as pf's state would.
func (f *flow) timeout(proto byte) time.Duration {
	if proto != protoTCP {
		return udpTimeout
	}
	switch {
	case f.reset:
		return tcpClosed
	case f.finOut && f.finIn:
		return tcpFinWait
	case f.finOut || f.finIn:
		return tcpClosing
	case f.outSeen && f.inSeen:
		return tcpEstablished
	default:
		return tcpFirst
	}
}

// tcpFlags are the flags of the TCP header of p, or 0.
func tcpFlags(b []byte, p *ipPacket) byte {
	if p.proto != protoTCP || p.l4 < 0 || p.l4+14 > p.end {
		return 0
	}
	return b[p.l4+13]
}

// Out rewrites a packet that the device gave (from the application, to the VPN): the tunnel's
// address in place of its source, and the flow remembered. It says whether the packet goes on.
func (r *Rewriter) Out(b []byte) (keep bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.clock.Now()
	r.sweep(now, false)
	p, ok := parseIP(b, false)
	if !ok {
		r.counters.Malformed++
		return false
	}
	a := r.tunnelAddr(&p)
	if !a.IsValid() {
		r.counters.NoAddress++
		return false
	}
	switch p.proto {
	case protoTCP, protoUDP:
		if p.l4 >= 0 {
			if p.proto == protoTCP && p.l4+20 > p.end || p.proto == protoUDP && p.l4+8 > p.end {
				r.counters.Malformed++
				return false
			}
			srcPort, dstPort, _ := p.ports(b)
			k := flowKey{proto: p.proto, localPort: srcPort, remote: netip.AddrPortFrom(p.addr(b, p.dst), dstPort)}
			f := r.lookup(k, now)
			if f == nil {
				if len(r.flows) >= maxFlows {
					r.sweep(now, true)
				}
				if len(r.flows) >= maxFlows {
					r.counters.TooManyFlows++
					return false
				}
				f = &flow{}
				r.flows[k] = f
			}
			f.local = p.addr(b, p.src)
			f.see(p.proto, true, tcpFlags(b, &p), now)
			r.seen(p.proto, k.remote.Addr(), f)
		}
		replaceAddr(b, &p, p.src, a)
	case protoICMP, protoICMPv6:
		if !r.icmpError(b, &p, a, true, now) {
			return false
		}
	default:
		r.counters.NotTCPUDP++
		return false
	}
	r.counters.Out++
	return true
}

// seen makes f the flow of its remote address that saw a packet last: the fragments of that
// address that have no ports go to its local address.
func (r *Rewriter) seen(proto byte, remoteAddr netip.Addr, f *flow) {
	rk := remoteKey{proto: proto, remote: remoteAddr}
	rm := r.remotes[rk]
	if rm == nil {
		rm = &remote{}
		r.remotes[rk] = rm
	}
	rm.local, rm.expires = f.local, f.expires
}

// In rewrites a packet that came from the VPN (to the application): the address that Out
// replaced, of its flow, in place of its destination. It says whether the packet goes on.
func (r *Rewriter) In(b []byte) (keep bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.clock.Now()
	r.sweep(now, false)
	p, ok := parseIP(b, false)
	if !ok {
		r.counters.Malformed++
		return false
	}
	a := r.tunnelAddr(&p)
	if !a.IsValid() {
		r.counters.NoAddress++
		return false
	}
	if p.addr(b, p.dst) != a {
		r.counters.NoFlow++
		return false
	}
	switch p.proto {
	case protoTCP, protoUDP:
		var local netip.Addr
		if p.l4 >= 0 {
			if p.proto == protoTCP && p.l4+20 > p.end || p.proto == protoUDP && p.l4+8 > p.end {
				r.counters.Malformed++
				return false
			}
			srcPort, dstPort, _ := p.ports(b)
			f := r.lookup(flowKey{proto: p.proto, localPort: dstPort, remote: netip.AddrPortFrom(p.addr(b, p.src), srcPort)}, now)
			if f == nil {
				r.counters.NoFlow++
				return false
			}
			f.see(p.proto, false, tcpFlags(b, &p), now)
			r.seen(p.proto, p.addr(b, p.src), f)
			local = f.local
		} else {
			rm := r.remotes[remoteKey{proto: p.proto, remote: p.addr(b, p.src)}]
			if rm == nil || !now.Before(rm.expires) {
				r.counters.NoFlow++
				return false
			}
			local = rm.local
		}
		replaceAddr(b, &p, p.dst, local)
	case protoICMP, protoICMPv6:
		if !r.icmpError(b, &p, a, false, now) {
			return false
		}
	default:
		r.counters.NotTCPUDP++
		return false
	}
	r.counters.In++
	return true
}

// icmpError rewrites an ICMP error of a known flow, out (from the application) or in (from the
// VPN), and counts what it drops. Out, the error is about a packet that came from the remote
// end: its source becomes the tunnel's address a, and so does the destination of the packet
// inside. In, the error is about a packet that the application sent: the address of the flow
// goes in place of its destination and of the source of the packet inside.
func (r *Rewriter) icmpError(b []byte, p *ipPacket, a netip.Addr, out bool, now time.Time) bool {
	wantProto := byte(protoICMP)
	if p.v6 {
		wantProto = protoICMPv6
	}
	if p.proto != wantProto || p.l4 < 0 || p.frag {
		r.counters.NotTCPUDP++
		return false
	}
	if p.l4+8 > p.end {
		r.counters.Malformed++
		return false
	}
	if !isICMPError(p.proto, b[p.l4]) {
		r.counters.NotTCPUDP++
		return false
	}
	innerAt := p.l4 + 8
	inner, ok := parseIP(b[innerAt:p.end], true)
	if !ok || inner.v6 != p.v6 || (inner.proto != protoTCP && inner.proto != protoUDP) {
		r.counters.NotTCPUDP++
		return false
	}
	inner.shift(innerAt)
	srcPort, dstPort, ok := inner.ports(b)
	if !ok {
		r.counters.NotTCPUDP++
		return false
	}
	var k flowKey
	if out {
		k = flowKey{proto: inner.proto, localPort: dstPort, remote: netip.AddrPortFrom(inner.addr(b, inner.src), srcPort)}
	} else {
		k = flowKey{proto: inner.proto, localPort: srcPort, remote: netip.AddrPortFrom(inner.addr(b, inner.dst), dstPort)}
	}
	f := r.lookup(k, now)
	if f == nil {
		if out {
			r.counters.NotTCPUDP++
		} else {
			r.counters.NoFlow++
		}
		return false
	}
	icmpSum := p.l4 + 2
	// The packet inside is changed as a packet of its own, and the ICMP checksum, which
	// covers it, with it. ICMP's checksum covers the outer addresses only over IPv6.
	outerSums := []int{p.ipSum}
	if p.v6 {
		outerSums = append(outerSums, icmpSum)
	}
	if out {
		replaceAddr(b, &inner, inner.dst, a, icmpSum)
		replaceOuter(b, p, p.src, a, outerSums)
	} else {
		replaceAddr(b, &inner, inner.src, f.local, icmpSum)
		replaceOuter(b, p, p.dst, f.local, outerSums)
	}
	return true
}

// replaceOuter puts a in place of the address at off of an ICMP error, and corrects the sums.
func replaceOuter(b []byte, p *ipPacket, off int, a netip.Addr, sums []int) {
	if p.v6 {
		a16 := a.As16()
		change(b, off, a16[:], sums...)
		return
	}
	a4 := a.As4()
	change(b, off, a4[:], sums...)
}
