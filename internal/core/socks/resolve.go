// SPDX-License-Identifier: GPL-2.0-only

package socks

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/rm4n0s/errors"
)

// The limits of a name (RFC 1035 §2.3.4), and of the resolver's waits.
const (
	maxNameLen  = 253
	maxLabelLen = 63
	// defaultExchangeTimeout is how long one query to one server may take, over UDP and then
	// TCP each.
	defaultExchangeTimeout = 3 * time.Second
	// maxUDPAnswer is more than any answer to a query without EDNS (512 bytes).
	maxUDPAnswer = 1500
	// maxHostsLine is the longest line of the hosts file that is read.
	maxHostsLine = 64 << 10
)

// DefaultHosts is the machine's hosts file.
const DefaultHosts = "/etc/hosts"

// Config is the run's network as the resolver uses it: the DNS servers (port 53 for Tube's),
// the search domains, and whether the run has IPv6, without which no AAAA is asked.
type Config struct {
	Servers []netip.AddrPort
	Search  []string
	IPv6    bool
}

// Resolver looks names up as docs/SPEC.md §19.9 says: the hosts file, then the run's DNS
// servers, with UDP and then TCP when an answer was truncated, and the search domains for a
// name without a dot. It is safe for concurrent use; Set changes the Config of the lookups that
// start after it.
type Resolver struct {
	// Hosts is the hosts file; "" is none.
	Hosts string
	// Timeout is how long one query to one server may take; 0 is 3 seconds.
	Timeout time.Duration

	mu  sync.Mutex
	cfg Config
}

// Set gives the resolver the run's network.
func (r *Resolver) Set(c Config) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cfg = c
}

// config is the Config of a lookup.
func (r *Resolver) config() Config {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cfg
}

// Lookup gives the addresses of the name: IPv4 first, and IPv6 only when the run has it. A name
// that is an address is that address.
func (r *Resolver) Lookup(ctx context.Context, name string) ([]netip.Addr, error) {
	cfg := r.config()
	absolute := strings.HasSuffix(name, ".")
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	if addr, err := netip.ParseAddr(name); err == nil {
		return []netip.Addr{addr.Unmap()}, nil
	}
	if !validName(name) {
		return nil, errors.New(TagNameInvalid, "the name cannot be looked up", "len", len(name))
	}
	if addrs := r.fromHosts(name, cfg.IPv6); len(addrs) > 0 {
		return addrs, nil
	}
	if len(cfg.Servers) == 0 {
		return nil, errors.New(TagNoDNSServer, "the run has no DNS server: names are not found", "name", name)
	}
	var lastErr error
	for _, candidate := range candidates(name, absolute, cfg.Search) {
		addrs, found, err := r.lookupName(ctx, cfg, candidate)
		if err != nil {
			lastErr = err
			continue
		}
		if found && len(addrs) > 0 {
			return addrs, nil
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New(TagNameNotFound, "the name was not found", "name", name)
}

// validName says whether the name (lower case, no ending dot) can be put in a query.
func validName(name string) bool {
	if name == "" || len(name) > maxNameLen {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if label == "" || len(label) > maxLabelLen {
			return false
		}
		for _, c := range []byte(label) {
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' && c != '_' {
				return false
			}
		}
	}
	return true
}

// candidates are the names to ask for, in order: a name without a dot with each search domain
// and then alone; any other name alone.
func candidates(name string, absolute bool, search []string) []string {
	if absolute || strings.Contains(name, ".") {
		return []string{name}
	}
	var out []string
	for _, d := range search {
		full := name + "." + strings.ToLower(strings.Trim(d, "."))
		if strings.Trim(d, ".") != "" && validName(full) {
			out = append(out, full)
		}
	}
	return append(out, name)
}

// fromHosts gives the addresses of the name in the hosts file, IPv4 first; the IPv6 ones only
// when the run has IPv6. A file that cannot be read has none.
func (r *Resolver) fromHosts(name string, ipv6 bool) []netip.Addr {
	if r.Hosts == "" {
		return nil
	}
	f, err := os.Open(r.Hosts)
	if err != nil {
		return nil
	}
	// The file was only read.
	defer func() { _ = f.Close() }()
	var v4, v6 []netip.Addr
	sc := bufio.NewScanner(io.LimitReader(f, 16<<20))
	sc.Buffer(make([]byte, 4096), maxHostsLine)
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "#")
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		host, _, _ := strings.Cut(fields[0], "%") // a zone is of no use through the tunnel
		addr, err := netip.ParseAddr(host)
		if err != nil {
			continue
		}
		for _, n := range fields[1:] {
			if !strings.EqualFold(strings.TrimSuffix(n, "."), name) {
				continue
			}
			addr = addr.Unmap()
			if addr.Is4() {
				v4 = append(v4, addr)
			} else if ipv6 {
				v6 = append(v6, addr)
			}
			break
		}
	}
	return append(v4, v6...)
}

// lookupName asks the servers for the addresses of one name: A, and AAAA when the run has
// IPv6. found is false when a server said that the name does not exist.
func (r *Resolver) lookupName(ctx context.Context, cfg Config, name string) ([]netip.Addr, bool, error) {
	addrs, found, err := r.lookupType(ctx, cfg.Servers, name, typeA)
	if err != nil || !found || !cfg.IPv6 {
		return addrs, found, err
	}
	v6, found6, err := r.lookupType(ctx, cfg.Servers, name, typeAAAA)
	if err != nil && len(addrs) == 0 {
		return nil, false, err
	}
	if found6 {
		addrs = append(addrs, v6...)
	}
	return addrs, true, nil
}

// lookupType asks each server in turn for the records of one type of the name, until one
// answers. found is false when it said that the name does not exist. With no answer at all,
// the error is the last server's.
func (r *Resolver) lookupType(ctx context.Context, servers []netip.AddrPort, name string, qtype uint16) ([]netip.Addr, bool, error) {
	var lastErr error
	for _, server := range servers {
		a, err := r.exchange(ctx, server, name, qtype)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				break
			}
			continue
		}
		switch a.rcode {
		case rcodeOK:
			return a.addrs, true, nil
		case rcodeNXDomain:
			return nil, false, nil
		}
		lastErr = errors.New(TagDNSServerFailed, "a DNS server could not answer", "server", server.String(), "rcode", a.rcode)
	}
	return nil, false, lastErr
}

// exchange asks one server one question: over UDP, and over TCP when the answer was truncated.
func (r *Resolver) exchange(ctx context.Context, server netip.AddrPort, name string, qtype uint16) (answer, error) {
	var b [2]byte
	// crypto/rand's Read never fails, and always fills the buffer.
	_, _ = rand.Read(b[:])
	id := binary.BigEndian.Uint16(b[:])
	query := buildQuery(id, name, qtype)
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = defaultExchangeTimeout
	}
	m, err := udpExchange(ctx, server, query, id, timeout)
	if err != nil {
		return answer{}, err
	}
	a, err := parseAnswer(m, id, name, qtype, false)
	if err != nil || !a.truncated {
		return a, err
	}
	if m, err = tcpExchange(ctx, server, query, timeout); err != nil {
		return answer{}, err
	}
	return parseAnswer(m, id, name, qtype, true)
}

// udpExchange sends the query over UDP and gives the first reply with its id.
func udpExchange(ctx context.Context, server netip.AddrPort, query []byte, id uint16, timeout time.Duration) ([]byte, error) {
	m, err := udpTry(ctx, server, query, id, timeout)
	if err != nil {
		return nil, errors.NewErr(TagDNSUDPFailed, err).SetMetadata("server", server.String())
	}
	return m, nil
}

// udpTry is udpExchange with the error of the network as it came. A connected socket gets
// replies only from the server; one with another id is not this query's, and is skipped.
func udpTry(ctx context.Context, server netip.AddrPort, query []byte, id uint16, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var d net.Dialer
	c, err := d.DialContext(ctx, "udp", server.String())
	if err != nil {
		return nil, err
	}
	// The socket is used only here.
	defer func() { _ = c.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = c.SetDeadline(time.Now()) })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(deadline) // AfterFunc ends the wait anyway
	}
	if _, err := c.Write(query); err != nil {
		return nil, err
	}
	buf := make([]byte, maxUDPAnswer)
	for {
		n, err := c.Read(buf)
		if err != nil {
			return nil, err
		}
		if n >= 2 && binary.BigEndian.Uint16(buf) == id {
			return buf[:n], nil
		}
	}
}

// tcpExchange sends the query over TCP (RFC 1035 §4.2.2: each message after its 2-byte
// length) and gives the answer.
func tcpExchange(ctx context.Context, server netip.AddrPort, query []byte, timeout time.Duration) ([]byte, error) {
	m, err := tcpTry(ctx, server, query, timeout)
	if err != nil {
		return nil, errors.NewErr(TagDNSTCPFailed, err).SetMetadata("server", server.String())
	}
	return m, nil
}

// tcpTry is tcpExchange with the error of the network as it came.
func tcpTry(ctx context.Context, server netip.AddrPort, query []byte, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var d net.Dialer
	c, err := d.DialContext(ctx, "tcp", server.String())
	if err != nil {
		return nil, err
	}
	// The connection is used only here.
	defer func() { _ = c.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = c.SetDeadline(time.Now()) })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(deadline) // AfterFunc ends the wait anyway
	}
	msg := binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(query)), uint16(len(query)))
	if _, err := c.Write(append(msg, query...)); err != nil {
		return nil, err
	}
	var size [2]byte
	if _, err := io.ReadFull(c, size[:]); err != nil {
		return nil, err
	}
	m := make([]byte, binary.BigEndian.Uint16(size[:]))
	if _, err := io.ReadFull(c, m); err != nil {
		return nil, err
	}
	return m, nil
}
