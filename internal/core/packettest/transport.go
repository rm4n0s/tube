// SPDX-License-Identifier: GPL-2.0-only

package packettest

import (
	"encoding/binary"
	"net/netip"
)

// The flags of a TCP header.
const (
	FlagFIN = 0x01
	FlagSYN = 0x02
	FlagRST = 0x04
	FlagPSH = 0x08
	FlagACK = 0x10
)

// The ICMP errors that the tests build.
const (
	ICMPUnreachable  = 3 // with code ICMPFragNeeded: "fragmentation needed", the MTU in rest
	ICMPFragNeeded   = 4
	ICMPTimeExceeded = 11
	ICMP6TooBig      = 2 // "packet too big", the MTU in rest
	ICMP6Unreachable = 1
)

// ip6Fragment is the next header of IPv6's fragment header.
const ip6Fragment = 44

// header builds the IP header of either family, as the addresses are.
func header(src, dst netip.Addr, proto byte, payloadLen int) []byte {
	if src.Is4() {
		return ipv4(src, dst, proto, payloadLen)
	}
	return ipv6(src, dst, proto, payloadLen)
}

// transportSum is the checksum of a TCP, UDP or ICMPv6 message over its pseudo-header (RFC 768,
// RFC 8200 §8.1), with the message's own checksum field as it is.
func transportSum(src, dst netip.Addr, proto byte, msg []byte) uint16 {
	var pseudo []byte
	if src.Is4() {
		s, d := src.As4(), dst.As4()
		pseudo = append(pseudo, s[:]...)
		pseudo = append(pseudo, d[:]...)
		pseudo = append(pseudo, 0, proto)
		pseudo = binary.BigEndian.AppendUint16(pseudo, uint16(len(msg)))
	} else {
		s, d := src.As16(), dst.As16()
		pseudo = append(pseudo, s[:]...)
		pseudo = append(pseudo, d[:]...)
		pseudo = binary.BigEndian.AppendUint32(pseudo, uint32(len(msg)))
		pseudo = append(pseudo, 0, 0, 0, proto)
	}
	return Checksum(append(pseudo, msg...))
}

// TCP builds a packet with a TCP segment from src to dst with the flags and the payload, and
// its checksums, over IPv4 or IPv6 as the addresses are.
func TCP(src, dst netip.AddrPort, flags byte, payload []byte) []byte {
	tcp := make([]byte, 20+len(payload))
	binary.BigEndian.PutUint16(tcp[0:], src.Port())
	binary.BigEndian.PutUint16(tcp[2:], dst.Port())
	binary.BigEndian.PutUint32(tcp[4:], 1000)
	tcp[12] = 5 << 4
	tcp[13] = flags
	binary.BigEndian.PutUint16(tcp[14:], 65535)
	copy(tcp[20:], payload)
	binary.BigEndian.PutUint16(tcp[16:], transportSum(src.Addr(), dst.Addr(), protoTCP, tcp))
	return append(header(src.Addr(), dst.Addr(), protoTCP, len(tcp)), tcp...)
}

// UDP builds a packet with a UDP datagram from src to dst with its checksums, over IPv4 or IPv6
// as the addresses are. (UDP4 builds one without a UDP checksum.)
func UDP(src, dst netip.AddrPort, payload []byte) []byte {
	udp := make([]byte, udpHeaderLen+len(payload))
	binary.BigEndian.PutUint16(udp[0:], src.Port())
	binary.BigEndian.PutUint16(udp[2:], dst.Port())
	binary.BigEndian.PutUint16(udp[4:], uint16(len(udp)))
	copy(udp[udpHeaderLen:], payload)
	sum := transportSum(src.Addr(), dst.Addr(), protoUDP, udp)
	if sum == 0 {
		sum = 0xffff
	}
	binary.BigEndian.PutUint16(udp[6:], sum)
	return append(header(src.Addr(), dst.Addr(), protoUDP, len(udp)), udp...)
}

// ICMPError builds an ICMP error (ICMPv6 over IPv6) from src to dst of the type and code, with
// rest as its second word (the MTU of "fragmentation needed" and "packet too big"), quoting
// the packet quote, and its checksums.
func ICMPError(src, dst netip.Addr, typ, code byte, rest uint32, quote []byte) []byte {
	icmp := make([]byte, 8+len(quote))
	icmp[0], icmp[1] = typ, code
	binary.BigEndian.PutUint32(icmp[4:], rest)
	copy(icmp[8:], quote)
	if src.Is4() {
		binary.BigEndian.PutUint16(icmp[2:], Checksum(icmp))
		return append(ipv4(src, dst, protoICMP, len(icmp)), icmp...)
	}
	binary.BigEndian.PutUint16(icmp[2:], transportSum(src, dst, protoICMPv6, icmp))
	return append(ipv6(src, dst, protoICMPv6, len(icmp)), icmp...)
}

// Fragments cuts a packet with no options or extension headers in two fragments, the first with
// at bytes of its payload (a multiple of 8), as a router would.
func Fragments(packet []byte, at int) (first, second []byte) {
	if Version(packet) == 4 {
		payload := packet[ipv4HeaderLen:]
		first = append(ipv4(Src(packet), Dst(packet), packet[9], at), payload[:at]...)
		binary.BigEndian.PutUint16(first[6:], 0x2000) // more fragments
		second = append(ipv4(Src(packet), Dst(packet), packet[9], len(payload)-at), payload[at:]...)
		binary.BigEndian.PutUint16(second[6:], uint16(at/8))
		for _, f := range [][]byte{first, second} {
			f[10], f[11] = 0, 0
			binary.BigEndian.PutUint16(f[10:], Checksum(f[:ipv4HeaderLen]))
		}
		return first, second
	}
	payload := packet[ipv6HeaderLen:]
	frag := func(offset int, more bool, data []byte) []byte {
		h := ipv6(Src(packet), Dst(packet), ip6Fragment, 8+len(data))
		fh := make([]byte, 8)
		fh[0] = packet[6]
		v := uint16(offset/8) << 3
		if more {
			v |= 1
		}
		binary.BigEndian.PutUint16(fh[2:], v)
		binary.BigEndian.PutUint32(fh[4:], 0x7475) // the identification
		return append(append(h, fh...), data...)
	}
	return frag(0, true, payload[:at]), frag(at, false, payload[at:])
}

// Reassemble puts two fragments that Fragments made back together.
func Reassemble(first, second []byte) []byte {
	if Version(first) == 4 {
		payload := append(append([]byte(nil), first[ipv4HeaderLen:]...), second[ipv4HeaderLen:]...)
		return append(ipv4(Src(first), Dst(first), first[9], len(payload)), payload...)
	}
	payload := append(append([]byte(nil), first[ipv6HeaderLen+8:]...), second[ipv6HeaderLen+8:]...)
	return append(ipv6(Src(first), Dst(first), first[ipv6HeaderLen], len(payload)), payload...)
}

// Valid says whether every checksum of a packet is right, summed over the whole packet: IPv4's
// header, TCP's, UDP's, ICMP's and ICMPv6's, and of the packet inside an ICMP error those that
// it quotes whole. A fragment's TCP or UDP checksum is not checked (Reassemble it first). why
// says what is wrong.
func Valid(packet []byte) (ok bool, why string) {
	return valid(packet, false)
}

// valid is Valid, also for a packet inside an ICMP error (quoted), which may be cut short.
func valid(packet []byte, quoted bool) (bool, string) {
	var src, dst netip.Addr
	var proto byte
	var msg []byte
	switch Version(packet) {
	case 4:
		hl := int(packet[0]&0x0f) * 4
		if Checksum(packet[:hl]) != 0 {
			return false, "the IPv4 header's checksum"
		}
		total := int(binary.BigEndian.Uint16(packet[2:]))
		if total > len(packet) {
			if quoted {
				return true, ""
			}
			return false, "the packet is cut short"
		}
		if binary.BigEndian.Uint16(packet[6:])&0x3fff != 0 {
			return true, ""
		}
		src, dst, proto, msg = Src(packet), Dst(packet), packet[9], packet[hl:total]
	case 6:
		total := ipv6HeaderLen + int(binary.BigEndian.Uint16(packet[4:]))
		if total > len(packet) {
			if quoted {
				return true, ""
			}
			return false, "the packet is cut short"
		}
		if packet[6] == ip6Fragment {
			return true, ""
		}
		src, dst, proto, msg = Src(packet), Dst(packet), packet[6], packet[ipv6HeaderLen:total]
	default:
		return false, "not an IP packet"
	}
	switch proto {
	case protoTCP:
		if transportSum(src, dst, proto, msg) != 0 {
			return false, "the TCP checksum"
		}
	case protoUDP:
		if (src.Is6() || binary.BigEndian.Uint16(msg[6:]) != 0) && transportSum(src, dst, proto, msg) != 0 {
			return false, "the UDP checksum"
		}
	case protoICMP:
		if Checksum(msg) != 0 {
			return false, "the ICMP checksum"
		}
		if msg[0] == ICMPUnreachable || msg[0] == ICMPTimeExceeded {
			if ok, why := valid(msg[8:], true); !ok {
				return false, "inside the ICMP error: " + why
			}
		}
	case protoICMPv6:
		if transportSum(src, dst, proto, msg) != 0 {
			return false, "the ICMPv6 checksum"
		}
		if msg[0] < 128 {
			if ok, why := valid(msg[8:], true); !ok {
				return false, "inside the ICMPv6 error: " + why
			}
		}
	}
	return true, ""
}
