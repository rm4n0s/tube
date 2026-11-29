// SPDX-License-Identifier: GPL-2.0-only

package socks

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/netip"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/errtest"
)

func TestMessages(t *testing.T) {
	var buf bytes.Buffer
	sent := []Message{
		{Type: TypePort, Port: 40123},
		{Type: TypeNetwork, DNS: []netip.AddrPort{netip.MustParseAddrPort("10.8.0.1:53"), netip.MustParseAddrPort("[fd00::1]:53")}, Search: []string{"corp.example"}, IPv6: true},
		{Type: TypeAccept},
		{Type: TypeFailed, Text: "no port"},
	}
	for _, m := range sent {
		if err := WriteMessage(&buf, m); err != nil {
			t.Fatal(err)
		}
	}
	r := bufio.NewReader(&buf)
	for _, want := range sent {
		got, err := ReadMessage(r)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, %v; want %+v", got, err, want)
		}
	}
	_, err := ReadMessage(r)
	errtest.Route(t, err, "ReadMessage.SocksControlReadFailed")
	if !errors.Is(err, io.EOF) {
		t.Fatalf("the end is not io.EOF: %v", err)
	}
	if c := ConfigOf(sent[1]); !reflect.DeepEqual(c, Config{Servers: sent[1].DNS, Search: sent[1].Search, IPv6: true}) {
		t.Fatalf("ConfigOf: %+v", c)
	}
}

func TestReadMessageInvalid(t *testing.T) {
	for _, line := range []string{"not json\n", `{"type":"other"}` + "\n", `{"port":1}` + "\n"} {
		_, err := ReadMessage(bufio.NewReader(strings.NewReader(line)))
		errtest.Route(t, err, "ReadMessage.SocksControlInvalid")
	}
	long := `{"type":"network","search":["` + strings.Repeat("a", MaxMessage) + `"]}` + "\n"
	_, err := ReadMessage(bufio.NewReader(strings.NewReader(long)))
	errtest.Route(t, err, "ReadMessage.SocksControlReadFailed")
	if !errors.Is(err, bufio.ErrTooLong) {
		t.Fatalf("a long line: %v", err)
	}
}

func TestWriteMessageFailed(t *testing.T) {
	a, b := net.Pipe()
	_ = b.Close()
	err := WriteMessage(a, Message{Type: TypeAccept})
	meta := errtest.Route(t, err, "WriteMessage.SocksControlWriteFailed")
	if meta["type"] != TypeAccept {
		t.Fatalf("type %v", meta["type"])
	}
}

// tube is the test's side of tube-socks' socket pair.
type tube struct {
	conn net.Conn
	r    *bufio.Reader
	done chan error
}

// startServe runs Serve with srv on a socket pair, and reads its first message.
func startServe(t *testing.T, ctx context.Context, srv *Server) (*tube, Message) {
	t.Helper()
	ours, theirs := net.Pipe()
	tb := &tube{conn: ours, r: bufio.NewReader(ours), done: make(chan error, 1)}
	go func() {
		tb.done <- Serve(ctx, theirs, srv)
		_ = theirs.Close()
	}()
	t.Cleanup(func() { _ = ours.Close() })
	_ = ours.SetDeadline(time.Now().Add(10 * time.Second))
	m, err := ReadMessage(tb.r)
	if err != nil {
		t.Fatal(err)
	}
	return tb, m
}

func (tb *tube) send(t *testing.T, m Message) {
	t.Helper()
	if err := WriteMessage(tb.conn, m); err != nil {
		t.Fatal(err)
	}
}

func (tb *tube) wait(t *testing.T) error {
	t.Helper()
	select {
	case err := <-tb.done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not return")
		return nil
	}
}

func TestServe(t *testing.T) {
	echo := startEcho(t)
	dns := startDNS(t, zone(map[string][]netip.Addr{"echo.example.org": {echo.Addr()}}))
	tb, m := startServe(t, context.Background(), loopbackServer(&Resolver{}))
	if m.Type != TypePort || m.Port == 0 {
		t.Fatalf("first message %+v", m)
	}
	addr := "127.0.0.1:" + strconv.Itoa(int(m.Port))

	// Before accept a connection is not answered.
	early, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = early.Close() }()
	if _, err := early.Write([]byte{5, 1, methodNoAuth}); err != nil {
		t.Fatal(err)
	}
	_ = early.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if n, err := early.Read(make([]byte, 2)); n != 0 || !isTimeout(err) {
		t.Fatalf("answered before accept: %d, %v", n, err)
	}

	tb.send(t, Message{Type: TypeNetwork, DNS: []netip.AddrPort{dns.addr}})
	tb.send(t, Message{Type: TypeAccept})
	tb.send(t, Message{Type: TypeAccept}) // a second one changes nothing
	_ = early.SetReadDeadline(time.Now().Add(10 * time.Second))
	var r [2]byte
	if _, err := io.ReadFull(early, r[:]); err != nil || r != [2]byte{5, methodNoAuth} {
		t.Fatalf("after accept: %v, %v", r, err)
	}

	c, _ := dialSOCKS(t, addr, methodNoAuth)
	if rep, _ := connect(t, c, cmdConnect, atypDomain, []byte("echo.example.org"), echo.Port()); rep != repSucceeded {
		t.Fatalf("reply %d", rep)
	}
	echoes(t, c)

	// A new network: the next names go to its servers.
	other := startDNS(t, zone(map[string][]netip.Addr{"echo.example.org": {echo.Addr()}}))
	tb.send(t, Message{Type: TypeNetwork, DNS: []netip.AddrPort{other.addr}})
	deadline := time.Now().Add(10 * time.Second)
	for len(other.asked()) == 0 && time.Now().Before(deadline) {
		c, _ := dialSOCKS(t, addr, methodNoAuth)
		connect(t, c, cmdConnect, atypDomain, []byte("echo.example.org"), echo.Port())
	}
	if len(other.asked()) == 0 {
		t.Fatal("the new DNS server was never asked")
	}

	// Tube closes the socket pair: Serve ends, and the port with it.
	_ = tb.conn.Close()
	if err := tb.wait(t); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	if c, err := net.Dial("tcp", addr); err == nil {
		_ = c.Close()
		t.Fatal("the port still listens")
	}
}

func TestServeEndsBeforeAccept(t *testing.T) {
	tb, _ := startServe(t, context.Background(), NewServer(&Resolver{}))
	_ = tb.conn.Close()
	if err := tb.wait(t); err != nil {
		t.Fatalf("Serve: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	tb, _ = startServe(t, ctx, NewServer(&Resolver{}))
	cancel()
	if err := tb.wait(t); err != nil {
		t.Fatalf("Serve cancelled before accept: %v", err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	tb, _ = startServe(t, ctx, NewServer(&Resolver{}))
	tb.send(t, Message{Type: TypeAccept})
	cancel()
	if err := tb.wait(t); err != nil {
		t.Fatalf("Serve cancelled after accept: %v", err)
	}
}

func TestServeInvalidMessage(t *testing.T) {
	tb, _ := startServe(t, context.Background(), NewServer(&Resolver{}))
	if _, err := io.WriteString(tb.conn, "nonsense\n"); err != nil {
		t.Fatal(err)
	}
	errtest.Route(t, tb.wait(t), "Serve->controller.read->ReadMessage.SocksControlInvalid")

	tb, _ = startServe(t, context.Background(), NewServer(&Resolver{}))
	tb.send(t, Message{Type: TypeAccept})
	if _, err := io.WriteString(tb.conn, "nonsense\n"); err != nil {
		t.Fatal(err)
	}
	errtest.Route(t, tb.wait(t), "ReadMessage.SocksControlInvalid")
}

func TestServeCannotSayPort(t *testing.T) {
	ours, theirs := net.Pipe()
	_ = ours.Close()
	err := Serve(context.Background(), theirs, NewServer(&Resolver{}))
	errtest.Route(t, err, "Serve->WriteMessage.SocksControlWriteFailed")
}

func TestUserJS(t *testing.T) {
	js := UserJS(40123)
	for _, line := range []string{
		`user_pref("network.proxy.type", 1);`,
		`user_pref("network.proxy.socks", "127.0.0.1");`,
		`user_pref("network.proxy.socks_port", 40123);`,
		`user_pref("network.proxy.socks_version", 5);`,
		`user_pref("network.proxy.socks5_remote_dns", true);`,
		`user_pref("network.proxy.socks_remote_dns", true);`,
		`user_pref("network.proxy.no_proxies_on", "");`,
		`user_pref("network.proxy.failover_direct", false);`,
		`user_pref("network.dns.disablePrefetch", true);`,
		`user_pref("network.trr.mode", 5);`,
		`user_pref("network.http.http3.enable", false);`,
		`user_pref("media.peerconnection.ice.proxy_only_if_behind_proxy", true);`,
	} {
		if !strings.Contains(js, line+"\n") {
			t.Errorf("no line %s", line)
		}
	}
	// Each line is a preference, but the first, a comment.
	lines := strings.Split(strings.TrimSuffix(js, "\n"), "\n")
	for _, l := range lines[1:] {
		if !strings.HasPrefix(l, "user_pref(") || !strings.HasSuffix(l, ");") {
			t.Errorf("not a preference: %q", l)
		}
	}
	if !strings.HasPrefix(lines[0], "// ") || len(lines) != 13 {
		t.Errorf("%d lines, the first %q", len(lines), lines[0])
	}
}
