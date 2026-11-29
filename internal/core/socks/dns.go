// SPDX-License-Identifier: GPL-2.0-only

package socks

import (
	"encoding/binary"
	"net/netip"
	"strings"

	"github.com/rm4n0s/errors"
)

// The parts of a DNS message (RFC 1035 §4) that the resolver uses.
const (
	typeA    = 1
	typeAAAA = 28
	classIN  = 1

	dnsHeaderLen = 12
	// flagQR marks an answer, flagTC a truncated one, flagRD asks for recursion.
	flagQR = 0x8000
	flagTC = 0x0200
	flagRD = 0x0100
	// opcodeMask is the opcode's bits; a standard query's opcode is 0.
	opcodeMask = 0x7800
	rcodeMask  = 0x000f

	rcodeOK       = 0
	rcodeNXDomain = 3

	// maxPointers is how many compression pointers one name may follow.
	maxPointers = 16
	// pointerMask marks a compression pointer in a label's length byte.
	pointerMask = 0xc0
)

// buildQuery is a standard query, with recursion, for one name (no ending dot) and type.
func buildQuery(id uint16, name string, qtype uint16) []byte {
	m := make([]byte, dnsHeaderLen, dnsHeaderLen+len(name)+6)
	binary.BigEndian.PutUint16(m[0:], id)
	binary.BigEndian.PutUint16(m[2:], flagRD)
	binary.BigEndian.PutUint16(m[4:], 1) // one question
	for _, label := range strings.Split(name, ".") {
		m = append(m, byte(len(label)))
		m = append(m, label...)
	}
	m = append(m, 0)
	m = binary.BigEndian.AppendUint16(m, qtype)
	m = binary.BigEndian.AppendUint16(m, classIN)
	return m
}

// answer is what the resolver takes from a DNS answer.
type answer struct {
	rcode     int
	truncated bool
	addrs     []netip.Addr
}

// parseAnswer reads the answer to the query for name and qtype with the id: its error code,
// whether it was truncated, and the addresses of its records of that type. An answer whose
// header or question is not the query's, that ends in the middle, or that is truncated although
// it came over TCP, is TagDNSAnswerInvalid.
func parseAnswer(m []byte, id uint16, name string, qtype uint16, overTCP bool) (answer, error) {
	a, reason := readAnswer(m, id, name, qtype)
	if reason == "" && overTCP && a.truncated {
		reason = "truncated over TCP"
	}
	if reason != "" {
		return answer{}, errors.New(TagDNSAnswerInvalid, "a DNS server's answer is not the answer to the query",
			"reason", reason, "size", len(m))
	}
	return a, nil
}

// readAnswer is parseAnswer, with what is wrong as a reason instead of an error.
func readAnswer(m []byte, id uint16, name string, qtype uint16) (answer, string) {
	if len(m) < dnsHeaderLen {
		return answer{}, "shorter than a header"
	}
	flags := binary.BigEndian.Uint16(m[2:])
	switch {
	case binary.BigEndian.Uint16(m[0:]) != id:
		return answer{}, "another id"
	case flags&flagQR == 0:
		return answer{}, "a query, not an answer"
	case flags&opcodeMask != 0:
		return answer{}, "not a standard query's answer"
	}
	a := answer{rcode: int(flags & rcodeMask), truncated: flags&flagTC != 0}
	if a.truncated {
		return a, ""
	}
	if binary.BigEndian.Uint16(m[4:]) != 1 {
		return answer{}, "not one question"
	}
	ancount := int(binary.BigEndian.Uint16(m[6:]))
	qname, off, ok := readName(m, dnsHeaderLen)
	if !ok || off+4 > len(m) {
		return answer{}, "the question cannot be read"
	}
	if !strings.EqualFold(qname, name) || binary.BigEndian.Uint16(m[off:]) != qtype || binary.BigEndian.Uint16(m[off+2:]) != classIN {
		return answer{}, "another question"
	}
	off += 4
	for range ancount {
		_, end, ok := readName(m, off)
		if !ok || end+10 > len(m) {
			return answer{}, "a record cannot be read"
		}
		rtype := binary.BigEndian.Uint16(m[end:])
		rclass := binary.BigEndian.Uint16(m[end+2:])
		rdlen := int(binary.BigEndian.Uint16(m[end+8:]))
		data := end + 10
		if data+rdlen > len(m) {
			return answer{}, "a record ends after the message"
		}
		if rtype == qtype && rclass == classIN {
			if addr, ok := netip.AddrFromSlice(m[data : data+rdlen]); ok && (rdlen == 4 || rdlen == 16) {
				a.addrs = append(a.addrs, addr.Unmap())
			}
		}
		off = data + rdlen
	}
	return a, ""
}

// readName reads the name that starts at off, following compression pointers: the name in
// lower case without its ending dot, and where it ends in the message (after its first
// pointer, when it has one).
func readName(m []byte, off int) (string, int, bool) {
	var labels []string
	end := -1
	for pointers := 0; ; {
		if off >= len(m) {
			return "", 0, false
		}
		n := int(m[off])
		switch {
		case n == 0:
			if end < 0 {
				end = off + 1
			}
			return strings.ToLower(strings.Join(labels, ".")), end, true
		case n&pointerMask == pointerMask:
			if off+2 > len(m) || pointers == maxPointers {
				return "", 0, false
			}
			if end < 0 {
				end = off + 2
			}
			pointers++
			off = int(binary.BigEndian.Uint16(m[off:]) &^ (pointerMask << 8))
		case n&pointerMask != 0:
			return "", 0, false // the other label types of RFC 6891 are not used
		default:
			if off+1+n > len(m) {
				return "", 0, false
			}
			labels = append(labels, string(m[off+1:off+1+n]))
			off += 1 + n
		}
	}
}
