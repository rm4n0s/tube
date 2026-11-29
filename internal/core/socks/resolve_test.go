// SPDX-License-Identifier: GPL-2.0-only

package socks

import (
	"context"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/tube/internal/core/dnstest"
	"github.com/rm4n0s/tube/internal/core/errtest"
)

// resolverFor is a resolver with the servers, no hosts file and a short timeout.
func resolverFor(cfg Config) *Resolver {
	r := &Resolver{Timeout: 300 * time.Millisecond}
	r.Set(cfg)
	return r
}

func TestLookupAddress(t *testing.T) {
	r := resolverFor(Config{})
	for in, want := range map[string]string{"192.0.2.1": "192.0.2.1", "2001:db8::1": "2001:db8::1", "::ffff:192.0.2.2": "192.0.2.2"} {
		got, err := r.Lookup(context.Background(), in)
		if err != nil || !slices.Equal(got, []netip.Addr{mustAddr(want)}) {
			t.Errorf("%s: got %v, %v", in, got, err)
		}
	}
}

func TestLookupInvalidName(t *testing.T) {
	r := resolverFor(Config{})
	for _, name := range []string{"", ".", "a..b", "a b", "ex/ample", strings.Repeat("a", 64) + ".org", strings.Repeat("a.", 127) + "aa"} {
		_, err := r.Lookup(context.Background(), name)
		errtest.Route(t, err, "Resolver.Lookup.SocksNameInvalid")
	}
}

func TestLookupHosts(t *testing.T) {
	hosts := filepath.Join(t.TempDir(), "hosts")
	content := "# the machine's\n127.0.0.1 localhost\n::1 localhost\nfd00::7 intranet.corp\n10.1.2.3   intranet.corp intranet # a comment\nnot-an-address intranet\nfe80::1%en0 linklocal\n"
	if err := os.WriteFile(hosts, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	r := resolverFor(Config{})
	r.Hosts = hosts
	got, err := r.Lookup(context.Background(), "Intranet.Corp.")
	if err != nil || !slices.Equal(got, []netip.Addr{mustAddr("10.1.2.3")}) {
		t.Fatalf("without IPv6: got %v, %v", got, err)
	}
	r.Set(Config{IPv6: true})
	got, err = r.Lookup(context.Background(), "intranet.corp")
	if err != nil || !slices.Equal(got, []netip.Addr{mustAddr("10.1.2.3"), mustAddr("fd00::7")}) {
		t.Fatalf("with IPv6: got %v, %v", got, err)
	}
	got, err = r.Lookup(context.Background(), "linklocal")
	if err != nil || !slices.Equal(got, []netip.Addr{mustAddr("fe80::1")}) {
		t.Fatalf("a zone: got %v, %v", got, err)
	}
	// A name that is not in the file goes to the DNS servers, of which there are none.
	_, err = r.Lookup(context.Background(), "www.example.org")
	errtest.Route(t, err, "Resolver.Lookup.SocksNoDNSServer")
	// A file that cannot be read has no names.
	r.Hosts = filepath.Join(t.TempDir(), "none")
	_, err = r.Lookup(context.Background(), "intranet")
	errtest.Route(t, err, "Resolver.Lookup.SocksNoDNSServer")
}

func TestLookupDNS(t *testing.T) {
	srv := startDNS(t, zone(map[string][]netip.Addr{
		"www.example.org":       {mustAddr("192.0.2.10"), mustAddr("2001:db8::10")},
		"intranet.corp.example": {mustAddr("10.0.0.5")},
		"v4only.example.org":    {mustAddr("192.0.2.12")},
		"printer":               {mustAddr("10.0.0.9")},
	}))
	r := resolverFor(Config{Servers: []netip.AddrPort{srv.addr}})
	got, err := r.Lookup(context.Background(), "www.example.org")
	if err != nil || !slices.Equal(got, []netip.Addr{mustAddr("192.0.2.10")}) {
		t.Fatalf("without IPv6: got %v, %v", got, err)
	}
	if q := srv.asked(); !slices.Equal(q, []query{{"www.example.org", typeA, false}}) {
		t.Fatalf("without IPv6 the server was asked %v", q)
	}

	r.Set(Config{Servers: []netip.AddrPort{srv.addr}, IPv6: true, Search: []string{"corp.example."}})
	got, err = r.Lookup(context.Background(), "www.example.org")
	if err != nil || !slices.Equal(got, []netip.Addr{mustAddr("192.0.2.10"), mustAddr("2001:db8::10")}) {
		t.Fatalf("with IPv6: got %v, %v", got, err)
	}
	got, err = r.Lookup(context.Background(), "v4only.example.org")
	if err != nil || !slices.Equal(got, []netip.Addr{mustAddr("192.0.2.12")}) {
		t.Fatalf("no AAAA: got %v, %v", got, err)
	}
	got, err = r.Lookup(context.Background(), "intranet")
	if err != nil || !slices.Equal(got, []netip.Addr{mustAddr("10.0.0.5")}) {
		t.Fatalf("a search domain: got %v, %v", got, err)
	}
	// Not in the search domain: the name alone, after it.
	got, err = r.Lookup(context.Background(), "printer")
	if err != nil || !slices.Equal(got, []netip.Addr{mustAddr("10.0.0.9")}) {
		t.Fatalf("after the search domains: got %v, %v", got, err)
	}
	// A name with an ending dot is not searched.
	_, err = r.Lookup(context.Background(), "intranet.")
	errtest.Route(t, err, "Resolver.Lookup.SocksNameNotFound")
	_, err = r.Lookup(context.Background(), "nothing.example.org")
	errtest.Route(t, err, "Resolver.Lookup.SocksNameNotFound")
}

func TestCandidates(t *testing.T) {
	got := candidates("host", false, []string{"a.example", "", ".", strings.Repeat("b", 250), "C.Example."})
	if !slices.Equal(got, []string{"host.a.example", "host.c.example", "host"}) {
		t.Fatalf("got %v", got)
	}
	if got := candidates("host", true, []string{"a.example"}); !slices.Equal(got, []string{"host"}) {
		t.Fatalf("absolute: got %v", got)
	}
}

func TestLookupTruncatedGoesToTCP(t *testing.T) {
	srv := startDNS(t, func(q []byte, tcp bool) []byte {
		if !tcp {
			return withFlags(dnstest.Answer(q, netip.Addr{}, true), flagTC)
		}
		return dnstest.Answer(q, mustAddr("192.0.2.20"), true)
	})
	r := resolverFor(Config{Servers: []netip.AddrPort{srv.addr}})
	got, err := r.Lookup(context.Background(), "big.example.org")
	if err != nil || !slices.Equal(got, []netip.Addr{mustAddr("192.0.2.20")}) {
		t.Fatalf("got %v, %v", got, err)
	}
	if q := srv.asked(); !slices.Equal(q, []query{{"big.example.org", typeA, false}, {"big.example.org", typeA, true}}) {
		t.Fatalf("the server was asked %v", q)
	}
}

func TestLookupNextServer(t *testing.T) {
	silent := startDNS(t, func([]byte, bool) []byte { return nil })
	good := startDNS(t, zone(map[string][]netip.Addr{"www.example.org": {mustAddr("192.0.2.10")}}))
	r := resolverFor(Config{Servers: []netip.AddrPort{silent.addr, good.addr}})
	got, err := r.Lookup(context.Background(), "www.example.org")
	if err != nil || !slices.Equal(got, []netip.Addr{mustAddr("192.0.2.10")}) {
		t.Fatalf("got %v, %v", got, err)
	}
	if len(silent.asked()) != 1 || len(good.asked()) != 1 {
		t.Fatalf("asked: silent %v, good %v", silent.asked(), good.asked())
	}
}

func TestLookupFailures(t *testing.T) {
	silent := startDNS(t, func([]byte, bool) []byte { return nil })
	r := resolverFor(Config{Servers: []netip.AddrPort{silent.addr}})
	_, err := r.Lookup(context.Background(), "www.example.org")
	meta := errtest.Route(t, err, "Resolver.Lookup->Resolver.lookupName->Resolver.lookupType->Resolver.exchange->udpExchange.SocksDNSUDPFailed")
	if meta["server"] != silent.addr.String() {
		t.Errorf("server %v", meta["server"])
	}

	servfail := startDNS(t, func(q []byte, _ bool) []byte { return withFlags(dnstest.Answer(q, netip.Addr{}, true), 2) })
	r.Set(Config{Servers: []netip.AddrPort{servfail.addr}})
	_, err = r.Lookup(context.Background(), "www.example.org")
	meta = errtest.Route(t, err, "Resolver.lookupType.SocksDNSServerFailed")
	if meta["rcode"] != 2 {
		t.Errorf("rcode %v", meta["rcode"])
	}

	// Truncated over UDP, and no answer over TCP.
	noTCP := startDNS(t, func(q []byte, tcp bool) []byte {
		if tcp {
			return nil
		}
		return withFlags(dnstest.Answer(q, netip.Addr{}, true), flagTC)
	})
	r.Set(Config{Servers: []netip.AddrPort{noTCP.addr}})
	_, err = r.Lookup(context.Background(), "www.example.org")
	errtest.Route(t, err, "Resolver.exchange->tcpExchange.SocksDNSTCPFailed")

	wrong := startDNS(t, func(q []byte, _ bool) []byte {
		_, _, id, _ := dnstest.Question(q)
		return dnstest.Answer(buildQuery(id, "other.example.org", typeA), mustAddr("192.0.2.66"), true)
	})
	r.Set(Config{Servers: []netip.AddrPort{wrong.addr}})
	_, err = r.Lookup(context.Background(), "www.example.org")
	errtest.Route(t, err, "Resolver.exchange->parseAnswer.SocksDNSAnswerInvalid")

	// A failure of the search domain's name is kept when the name alone is not found.
	r.Set(Config{Servers: []netip.AddrPort{silent.addr}, Search: []string{"corp.example"}})
	_, err = r.Lookup(context.Background(), "host")
	errtest.Route(t, err, "udpExchange.SocksDNSUDPFailed")
}

func TestLookupSkipsRepliesOfOtherIDs(t *testing.T) {
	// The server sends a reply of another id first: it is not this query's.
	l, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	go func() {
		buf := make([]byte, 1500)
		n, from, err := l.ReadFrom(buf)
		if err != nil {
			return
		}
		q := buf[:n]
		name, qtype, id, _ := dnstest.Question(q)
		_, _ = l.WriteTo(dnstest.Answer(buildQuery(id+1, name, qtype), mustAddr("192.0.2.66"), true), from)
		_, _ = l.WriteTo(dnstest.Answer(q, mustAddr("192.0.2.10"), true), from)
	}()
	r := resolverFor(Config{Servers: []netip.AddrPort{l.LocalAddr().(*net.UDPAddr).AddrPort()}})
	got, err := r.Lookup(context.Background(), "www.example.org")
	if err != nil || !slices.Equal(got, []netip.Addr{mustAddr("192.0.2.10")}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestLookupCancelled(t *testing.T) {
	silent := startDNS(t, func([]byte, bool) []byte { return nil })
	other := startDNS(t, func([]byte, bool) []byte { return nil })
	r := resolverFor(Config{Servers: []netip.AddrPort{silent.addr, other.addr}})
	r.Timeout = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := r.Lookup(ctx, "www.example.org")
	errtest.Route(t, err, "udpExchange.SocksDNSUDPFailed")
	if time.Since(start) > 10*time.Second || len(other.asked()) != 0 {
		t.Fatalf("a cancelled lookup went on: %v, other asked %v", time.Since(start), other.asked())
	}
}
