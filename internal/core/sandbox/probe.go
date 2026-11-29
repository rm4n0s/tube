// SPDX-License-Identifier: GPL-2.0-only

package sandbox

import (
	"crypto/subtle"
	"encoding/binary"
	"net/netip"
)

// NonceSize is the size of the probe's nonce, in bytes (docs/SPEC.md §19.8).
const NonceSize = 16

// probePort is the port of the probe's destination: discard.
const probePort = 9

// ProbeDestination is where the launcher sends its probe: port 9 of 192.0.2.1 (TEST-NET-1), an
// address that nothing answers, so that the packet is seen only in the device (§19.8).
func ProbeDestination() netip.AddrPort {
	return netip.AddrPortFrom(netip.AddrFrom4([4]byte{192, 0, 2, 1}), probePort)
}

// ProbePacket is the probe as the device gives it after Out, from src: an IPv4 packet with a
// UDP datagram to ProbeDestination whose data is the nonce, with its checksums. The launcher
// sends it through a UDP socket; this is for the tests.
func ProbePacket(src netip.Addr, nonce [NonceSize]byte) []byte {
	const udpLen = 8 + NonceSize
	b := make([]byte, 20+udpLen)
	b[0] = 0x45
	binary.BigEndian.PutUint16(b[2:], uint16(len(b)))
	b[8] = 64
	b[9] = protoUDP
	s, d := src.As4(), ProbeDestination().Addr().As4()
	copy(b[12:16], s[:])
	copy(b[16:20], d[:])
	binary.BigEndian.PutUint16(b[10:], ^sum16(0, b[:20]))
	u := b[20:]
	binary.BigEndian.PutUint16(u[0:], 49152)
	binary.BigEndian.PutUint16(u[2:], probePort)
	binary.BigEndian.PutUint16(u[4:], udpLen)
	copy(u[8:], nonce[:])
	pseudo := make([]byte, 0, 12)
	pseudo = append(pseudo, s[:]...)
	pseudo = append(pseudo, d[:]...)
	pseudo = append(pseudo, 0, protoUDP, 0, udpLen)
	v := ^sum16(sum16(0, pseudo), u)
	if v == 0 {
		v = 0xffff
	}
	binary.BigEndian.PutUint16(u[6:], v)
	return b
}

// sum16 adds b to the one's-complement sum s (RFC 1071), folded to 16 bits.
func sum16(s uint16, b []byte) uint16 {
	acc := uint32(s)
	for i := 0; i+1 < len(b); i += 2 {
		acc += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	if len(b)%2 == 1 {
		acc += uint32(b[len(b)-1]) << 8
	}
	for acc>>16 != 0 {
		acc = acc&0xffff + acc>>16
	}
	return uint16(acc)
}

// IsProbe says whether a packet that the device gave (after Out) is the probe with the nonce:
// IPv4, UDP, not a fragment, to ProbeDestination, with the nonce as its data and nothing else.
// It gives the packet's source, the address that the application's packets will have.
func IsProbe(b []byte, nonce [NonceSize]byte) (src netip.Addr, ok bool) {
	p, ok := parseIP(b, false)
	if !ok || p.v6 || p.proto != protoUDP || p.frag || p.l4 < 0 || p.l4+8 > p.end {
		return netip.Addr{}, false
	}
	_, dstPort, _ := p.ports(b)
	if netip.AddrPortFrom(p.addr(b, p.dst), dstPort) != ProbeDestination() {
		return netip.Addr{}, false
	}
	udpLen := int(binary.BigEndian.Uint16(b[p.l4+4:]))
	if udpLen != 8+NonceSize || p.l4+udpLen > p.end {
		return netip.Addr{}, false
	}
	if subtle.ConstantTimeCompare(b[p.l4+8:p.l4+udpLen], nonce[:]) != 1 {
		return netip.Addr{}, false
	}
	return p.addr(b, p.src), true
}
