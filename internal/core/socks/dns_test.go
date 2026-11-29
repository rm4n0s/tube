// SPDX-License-Identifier: GPL-2.0-only

package socks

import (
	"encoding/binary"
	"net/netip"
	"slices"
	"testing"

	"github.com/rm4n0s/tube/internal/core/dnstest"
	"github.com/rm4n0s/tube/internal/core/errtest"
)

func TestBuildQuery(t *testing.T) {
	name, qtype, id, ok := dnstest.Question(buildQuery(4711, "www.example.org", typeAAAA))
	if !ok || name != "www.example.org" || qtype != typeAAAA || id != 4711 {
		t.Fatalf("got %q %d %d %v", name, qtype, id, ok)
	}
}

func TestParseAnswer(t *testing.T) {
	q := buildQuery(7, "www.example.org", typeA)
	a, err := parseAnswer(dnstest.Answer(q, mustAddr("192.0.2.10"), true), 7, "www.example.org", typeA, false)
	if err != nil || a.rcode != rcodeOK || a.truncated || !slices.Equal(a.addrs, []netip.Addr{mustAddr("192.0.2.10")}) {
		t.Fatalf("A: got %+v, %v", a, err)
	}
	q6 := buildQuery(8, "www.example.org", typeAAAA)
	a, err = parseAnswer(dnstest.Answer(q6, mustAddr("2001:db8::10"), true), 8, "WWW.Example.org", typeAAAA, false)
	if err != nil || !slices.Equal(a.addrs, []netip.Addr{mustAddr("2001:db8::10")}) {
		t.Fatalf("AAAA: got %+v, %v", a, err)
	}
	a, err = parseAnswer(dnstest.Answer(q, netip.Addr{}, false), 7, "www.example.org", typeA, false)
	if err != nil || a.rcode != rcodeNXDomain || len(a.addrs) != 0 {
		t.Fatalf("NXDOMAIN: got %+v, %v", a, err)
	}
	a, err = parseAnswer(withFlags(dnstest.Answer(q, netip.Addr{}, true), flagTC), 7, "www.example.org", typeA, false)
	if err != nil || !a.truncated {
		t.Fatalf("truncated: got %+v, %v", a, err)
	}
	// A record of another type (a CNAME) is skipped; the A after it is taken.
	m := dnstest.Answer(q, mustAddr("192.0.2.11"), true)
	cname := binary.BigEndian.AppendUint16(nil, 0xc000|dnsHeaderLen)
	cname = binary.BigEndian.AppendUint16(cname, 5) // CNAME
	cname = binary.BigEndian.AppendUint16(cname, classIN)
	cname = binary.BigEndian.AppendUint32(cname, 60)
	cname = binary.BigEndian.AppendUint16(cname, 2)
	cname = binary.BigEndian.AppendUint16(cname, 0xc000|dnsHeaderLen)
	end := len(q)
	m = append(append(append([]byte(nil), m[:end]...), cname...), m[end:]...)
	binary.BigEndian.PutUint16(m[6:], 2)
	a, err = parseAnswer(m, 7, "www.example.org", typeA, false)
	if err != nil || !slices.Equal(a.addrs, []netip.Addr{mustAddr("192.0.2.11")}) {
		t.Fatalf("CNAME then A: got %+v, %v", a, err)
	}
}

func TestParseAnswerInvalid(t *testing.T) {
	q := buildQuery(7, "www.example.org", typeA)
	good := dnstest.Answer(q, mustAddr("192.0.2.10"), true)
	otherQuestion := dnstest.Answer(buildQuery(7, "www.example.com", typeA), mustAddr("192.0.2.10"), true)
	twoQuestions := append([]byte(nil), good...)
	binary.BigEndian.PutUint16(twoQuestions[4:], 2)
	opcode := withFlags(good, 1<<11)
	loop := append([]byte(nil), good[:dnsHeaderLen]...)
	loop = binary.BigEndian.AppendUint16(loop, 0xc000|dnsHeaderLen) // a name that points at itself
	for _, tc := range []struct {
		name    string
		m       []byte
		overTCP bool
		reason  string
	}{
		{"short", good[:5], false, "shorter than a header"},
		{"other id", good, false, "another id"},
		{"a query", q, false, "a query, not an answer"},
		{"opcode", opcode, false, "not a standard query's answer"},
		{"two questions", twoQuestions, false, "not one question"},
		{"question cut", good[:dnsHeaderLen+4], false, "the question cannot be read"},
		{"pointer loop", loop, false, "the question cannot be read"},
		{"other question", otherQuestion, false, "another question"},
		{"record cut", good[:len(good)-12], false, "a record cannot be read"},
		{"record data cut", good[:len(good)-2], false, "a record ends after the message"},
		{"truncated over TCP", withFlags(good, flagTC), true, "truncated over TCP"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := uint16(7)
			if tc.name == "other id" {
				id = 8
			}
			_, err := parseAnswer(tc.m, id, "www.example.org", typeA, tc.overTCP)
			meta := errtest.Route(t, err, "parseAnswer.SocksDNSAnswerInvalid")
			if meta["reason"] != tc.reason {
				t.Errorf("reason %v, want %q", meta["reason"], tc.reason)
			}
		})
	}
}

func TestReadNameLabelTypes(t *testing.T) {
	// A label of the extended types (the top bits 01 or 10) is not read.
	m := append(make([]byte, dnsHeaderLen), 0x41, 'a', 0)
	if _, _, ok := readName(m, dnsHeaderLen); ok {
		t.Fatal("an extended label type was read")
	}
	// A pointer cut after its first byte.
	m = append(make([]byte, dnsHeaderLen), 0xc0)
	if _, _, ok := readName(m, dnsHeaderLen); ok {
		t.Fatal("a cut pointer was read")
	}
	// A label longer than the message.
	m = append(make([]byte, dnsHeaderLen), 5, 'a')
	if _, _, ok := readName(m, dnsHeaderLen); ok {
		t.Fatal("a cut label was read")
	}
}
