// SPDX-License-Identifier: GPL-2.0-only

//go:build darwin

package helper

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/core/helperwire"
	"golang.org/x/sys/unix"
)

const testVersion = "0.9.0-test"

// The slots of the tests.
var testSlots = []SlotConfig{
	{N: 1, Group: "_tubetest1", GID: 471, Launcher: "/x/launch-1"},
	{N: 2, Group: "_tubetest2", GID: 472, Launcher: "/x/launch-2"},
}

// The users of the tests.
var (
	alice = Cred{UID: 501, GID: 20}
	bob   = Cred{UID: 502, GID: 20}
)

// rig is a Server on a fake machine with a fake clock.
type rig struct {
	t   *testing.T
	s   *Server
	m   *fakeMachine
	clk *clock.Fake
	ctx context.Context
	log *bytes.Buffer
	wg  sync.WaitGroup
}

// lockedBuffer is a buffer that goroutines may write at once.
type lockedBuffer struct {
	mu sync.Mutex
	b  *bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func newRig(t *testing.T) *rig {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := &rig{t: t, m: newFake(t), clk: clock.NewFake(time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)), ctx: ctx, log: &bytes.Buffer{}}
	r.s = New(Options{
		Machine:      r.m,
		Clock:        r.clk,
		Log:          slog.New(slog.NewTextHandler(&lockedBuffer{b: r.log}, nil)),
		Version:      testVersion,
		Slots:        testSlots,
		AnchorPrefix: "com.apple/tubetest.",
	})
	t.Cleanup(func() {
		cancel()
		r.wg.Wait()
	})
	return r
}

// uses are the slots in use, read under the server's lock.
func (r *rig) uses() []helperwire.SlotUse {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	return r.s.uses()
}

// connect is a connection to the server from the user.
func (r *rig) connect(cred Cred) *net.UnixConn {
	r.t.Helper()
	a, b := pair(r.t)
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		r.s.serveConn(r.ctx, b, cred)
	}()
	return a
}

// pair is a connected pair of stream sockets.
func pair(t *testing.T) (*net.UnixConn, *net.UnixConn) {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	conns := make([]*net.UnixConn, 2)
	for i, fd := range fds {
		f := os.NewFile(uintptr(fd), "pair")
		c, err := net.FileConn(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		conns[i] = c.(*net.UnixConn)
		t.Cleanup(func() { _ = c.Close() })
	}
	return conns[0], conns[1]
}

// ask sends m and reads the answer, and its descriptor (closed at the end of the test).
func ask(t *testing.T, c *net.UnixConn, m helperwire.Message) (helperwire.Message, int) {
	t.Helper()
	if err := helperwire.Write(c, m, -1); err != nil {
		t.Fatal(err)
	}
	return read(t, c)
}

// read reads one message; its descriptor is closed at the end of the test.
func read(t *testing.T, c *net.UnixConn) (helperwire.Message, int) {
	t.Helper()
	reply, fd := readKeep(t, c)
	if fd >= 0 {
		t.Cleanup(func() { _ = unix.Close(fd) })
	}
	return reply, fd
}

// readKeep reads one message; its descriptor is the caller's to close.
func readKeep(t *testing.T, c *net.UnixConn) (helperwire.Message, int) {
	t.Helper()
	if err := c.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	reply, fd, err := helperwire.Read(c)
	if err != nil {
		t.Fatal(err)
	}
	return reply, fd
}

// mustBe fails unless the answer has the type.
func mustBe(t *testing.T, m helperwire.Message, typ string) {
	t.Helper()
	if m.Type != typ {
		t.Fatalf("the answer is %+v, want %s", m, typ)
	}
}

// mustFail fails unless the answer is a failed message whose route has route.
func mustFail(t *testing.T, m helperwire.Message, route string) {
	t.Helper()
	if m.Type != helperwire.TypeFailed || !strings.Contains(m.Route, route) {
		t.Fatalf("the answer is %+v, want a failure with the route %s", m, route)
	}
}

// hello says hello.
func hello(t *testing.T, c *net.UnixConn) {
	t.Helper()
	m, _ := ask(t, c, helperwire.Message{Type: helperwire.TypeHello, Seq: 1, Version: testVersion})
	mustBe(t, m, helperwire.TypeWelcome)
}

// open says hello and opens a slot.
func (r *rig) open(cred Cred) (*net.UnixConn, helperwire.Message, int) {
	r.t.Helper()
	c := r.connect(cred)
	hello(r.t, c)
	m, fd := ask(r.t, c, helperwire.Message{Type: helperwire.TypeOpen, Seq: 2})
	mustBe(r.t, m, helperwire.TypeOpened)
	return c, m, fd
}

// network4 is a tunnel with an IPv4 address.
var network4 = helperwire.Network{Addrs: []netip.Prefix{netip.MustParsePrefix("10.8.0.2/24")}, MTU: 1500}

// configure configures the slot of c.
func configure(t *testing.T, c *net.UnixConn, n helperwire.Network, port uint16) {
	t.Helper()
	m, _ := ask(t, c, helperwire.Message{Type: helperwire.TypeConfigure, Seq: 3, Network: &n, SocksPort: port})
	mustBe(t, m, helperwire.TypeConfigured)
}

// eventually waits until ok, or fails.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 500 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("never: %s", what)
}

// overRules are the rules of slot n's run that is over.
func overRules(t *testing.T, n int) string {
	t.Helper()
	rules, err := helperwire.RulesOver(helperwire.Slot{N: n, GID: testSlots[n-1].GID})
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func TestHello(t *testing.T) {
	r := newRig(t)
	c := r.connect(alice)
	m, _ := ask(t, c, helperwire.Message{Type: helperwire.TypeHello, Seq: 1, Version: "0.8.0"})
	mustFail(t, m, "Server.serveConn->Server.message.HelperOtherVersion")
	if m.Seq != 1 || m.Meta["helper"] != testVersion || m.Meta["tube"] != "0.8.0" {
		t.Errorf("the failure is %+v", m)
	}
	// Still no hello: open is refused.
	m, _ = ask(t, c, helperwire.Message{Type: helperwire.TypeOpen, Seq: 2})
	mustFail(t, m, "Server.message.HelperHelloFirst")
	m, _ = ask(t, c, helperwire.Message{Type: helperwire.TypeHello, Seq: 3, Version: testVersion})
	mustBe(t, m, helperwire.TypeWelcome)
	if m.Version != testVersion || m.Seq != 3 {
		t.Errorf("welcome is %+v", m)
	}
}

func TestRefusals(t *testing.T) {
	r := newRig(t)
	c := r.connect(alice)
	hello(t, c)
	tests := []struct {
		name  string
		m     helperwire.Message
		route string
	}{
		{"configure before open", helperwire.Message{Type: helperwire.TypeConfigure, Network: &network4}, "Server.message.HelperNotOpen"},
		{"token before open", helperwire.Message{Type: helperwire.TypeToken}, "Server.message.HelperNotOpen"},
		{"an answer as a request", helperwire.Message{Type: helperwire.TypeOpened}, "Server.message.HelperUnexpected"},
		{"a broken from Tube", helperwire.Message{Type: helperwire.TypeBroken}, "Server.message.HelperUnexpected"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := ask(t, c, tt.m)
			mustFail(t, m, tt.route)
		})
	}
	m, _ := ask(t, c, helperwire.Message{Type: helperwire.TypeOpen})
	mustBe(t, m, helperwire.TypeOpened)
	m, _ = ask(t, c, helperwire.Message{Type: helperwire.TypeOpen})
	mustFail(t, m, "Server.message->Server.open.HelperAlreadyOpen")
}

func TestOpen(t *testing.T) {
	r := newRig(t)
	_, m, fd := r.open(alice)
	if m.Slot != 1 || m.GID != 471 || m.Launcher != "/x/launch-1" || !strings.HasPrefix(m.Device, "utun") || len(m.Token) != helperwire.TokenSize {
		t.Errorf("opened is %+v", m)
	}
	if fd < 0 {
		t.Fatal("no descriptor of the device came")
	}
	// The descriptor is the device's: what the far end writes, it reads.
	if _, err := unix.Write(r.m.device(m.Device), []byte("a packet")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64)
	n, err := unix.Read(fd, buf)
	if err != nil || string(buf[:n]) != "a packet" {
		t.Errorf("read %q, %v from the device", buf[:n], err)
	}
	loaded, _, held, _, pfOn := r.m.state()
	if loaded["com.apple/tubetest.1"] != overRules(t, 1) {
		t.Errorf("the slot's rules are %q", loaded["com.apple/tubetest.1"])
	}
	if held != 1 || !pfOn {
		t.Errorf("pf: %d tokens held, on %v", held, pfOn)
	}
	// The second run gets the second slot; there is no third.
	_, m2, _ := r.open(bob)
	if m2.Slot != 2 || m2.GID != 472 || m2.Device == m.Device {
		t.Errorf("the second opened is %+v", m2)
	}
	if _, _, held, _, _ := r.m.state(); held != 1 {
		t.Errorf("%d tokens of pf held for two slots", held)
	}
	c := r.connect(alice)
	hello(t, c)
	m3, _ := ask(t, c, helperwire.Message{Type: helperwire.TypeOpen})
	mustFail(t, m3, "Server.message->Server.open.HelperNoFreeSlot")
}

func TestOpenFails(t *testing.T) {
	t.Run("no random", func(t *testing.T) {
		r := newRig(t)
		r.s.opts.Rand = iotest.ErrReader(io.ErrUnexpectedEOF)
		c := r.connect(alice)
		hello(t, c)
		m, _ := ask(t, c, helperwire.Message{Type: helperwire.TypeOpen})
		mustFail(t, m, "Server.message->Server.open->Server.newToken.HelperRandomFailed")
		// The slot was given back: its run is over and its group has no process.
		r.s.tick(r.ctx)
		if u := r.uses(); len(u) != 0 {
			t.Errorf("slots in use: %+v", u)
		}
	})
	t.Run("pf refuses the rules", func(t *testing.T) {
		r := newRig(t)
		r.m.failLoad = true
		c := r.connect(alice)
		hello(t, c)
		m, _ := ask(t, c, helperwire.Message{Type: helperwire.TypeOpen})
		mustFail(t, m, "Server.open->fakeMachine.LoadRules.FakeLoadFailed")
		if u := r.uses(); len(u) != 0 {
			t.Errorf("slots in use: %+v", u)
		}
	})
}

func TestConfigure(t *testing.T) {
	r := newRig(t)
	c, opened, _ := r.open(alice)
	bad := helperwire.Network{Addrs: network4.Addrs, MTU: 100}
	m, _ := ask(t, c, helperwire.Message{Type: helperwire.TypeConfigure, Network: &bad})
	mustFail(t, m, "Server.message->Server.configure->CheckNetwork.HelperNetworkBadMTU")
	m, _ = ask(t, c, helperwire.Message{Type: helperwire.TypeConfigure})
	mustFail(t, m, "Server.message->Server.configure.HelperConfigureNoNetwork")
	loaded, _, _, _, _ := r.m.state()
	if loaded["com.apple/tubetest.1"] != overRules(t, 1) {
		t.Error("a refused configure changed the rules")
	}
	configure(t, c, network4, 0)
	want, err := helperwire.Rules(helperwire.Slot{N: 1, GID: 471}, network4, opened.Device, 0)
	if err != nil {
		t.Fatal(err)
	}
	loaded, _, _, _, _ = r.m.state()
	if loaded["com.apple/tubetest.1"] != want {
		t.Errorf("the rules are\n%s\nwant\n%s", loaded["com.apple/tubetest.1"], want)
	}
	// Once tube-socks listens, and after a reconnect to another address.
	other := helperwire.Network{Addrs: []netip.Prefix{netip.MustParsePrefix("10.9.0.6/24"), netip.MustParsePrefix("fd00::6/64")}, MTU: 1400}
	configure(t, c, other, 50123)
	want, err = helperwire.Rules(helperwire.Slot{N: 1, GID: 471}, other, opened.Device, 50123)
	if err != nil {
		t.Fatal(err)
	}
	loaded, _, _, _, _ = r.m.state()
	if loaded["com.apple/tubetest.1"] != want {
		t.Errorf("the rules are\n%s\nwant\n%s", loaded["com.apple/tubetest.1"], want)
	}
	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	if len(r.m.olds) != 2 || r.m.olds[0] != nil || r.m.olds[1] == nil || r.m.olds[1].MTU != 1500 {
		t.Errorf("SetAddresses was given the old networks %v", r.m.olds)
	}
	if got := r.m.addrs[opened.Device]; got.MTU != 1400 || len(got.Addrs) != 2 {
		t.Errorf("the device has %+v", got)
	}
}

func TestAdmit(t *testing.T) {
	r := newRig(t)
	tube, opened, _ := r.open(alice)
	launcher := Cred{UID: alice.UID, GID: opened.GID}
	admit := func(cred Cred, slot int, token []byte) helperwire.Message {
		t.Helper()
		m, _ := ask(t, r.connect(cred), helperwire.Message{Type: helperwire.TypeAdmit, Seq: 9, Slot: slot, Token: token})
		return m
	}
	second, _ := ask(t, tube, helperwire.Message{Type: helperwire.TypeToken, Seq: 4})
	mustBe(t, second, helperwire.TypeToken)
	if len(second.Token) != helperwire.TokenSize || bytes.Equal(second.Token, opened.Token) {
		t.Fatalf("the new token is %x", second.Token)
	}
	other := bytes.Repeat([]byte{7}, helperwire.TokenSize)
	tests := []struct {
		name  string
		cred  Cred
		slot  int
		token []byte
		why   string
	}{
		{"another user", Cred{UID: bob.UID, GID: opened.GID}, 1, opened.Token, "another user"},
		{"another group", alice, 1, opened.Token, "another group"},
		{"another slot", launcher, 2, opened.Token, "the slot has no run"},
		{"no such slot", launcher, 9, opened.Token, "no such slot"},
		{"a token of no one", launcher, 1, other, "not a token of the slot"},
		{"half a token", launcher, 1, opened.Token[:16], "not a token"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := admit(tt.cred, tt.slot, tt.token)
			mustFail(t, m, "Server.message->Server.admit.HelperAdmitRefused")
			if m.Meta["why"] != tt.why {
				t.Errorf("why: %q, want %q", m.Meta["why"], tt.why)
			}
		})
	}
	// Each token lets one launcher in, once; the refusals above used none.
	mustBe(t, admit(launcher, 1, opened.Token), helperwire.TypeAdmitted)
	m := admit(launcher, 1, opened.Token)
	mustFail(t, m, "Server.admit.HelperAdmitRefused")
	if m.Meta["why"] != "not a token of the slot" {
		t.Errorf("why: %q", m.Meta["why"])
	}
	mustBe(t, admit(launcher, 1, second.Token), helperwire.TypeAdmitted)
	// No token is left after the run.
	third, _ := ask(t, tube, helperwire.Message{Type: helperwire.TypeToken})
	if err := tube.Close(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the run ends", func() bool { u := r.uses(); return len(u) == 0 || u[0].Ended })
	if m := admit(launcher, 1, third.Token); m.Meta["why"] != "the slot has no run" {
		t.Errorf("after the run: %+v", m)
	}
}

// TestOnlyFewTokens: a slot keeps the newest maxTokens tokens.
func TestOnlyFewTokens(t *testing.T) {
	r := newRig(t)
	tube, opened, _ := r.open(alice)
	for range maxTokens {
		ask(t, tube, helperwire.Message{Type: helperwire.TypeToken})
	}
	m, _ := ask(t, r.connect(Cred{UID: alice.UID, GID: opened.GID}), helperwire.Message{Type: helperwire.TypeAdmit, Slot: 1, Token: opened.Token})
	mustFail(t, m, "Server.admit.HelperAdmitRefused")
}

// TestTheEndOfARun: when Tube's connection closes (or it says close), the slot's rules drop its
// group, the device is closed, the group's processes get SIGTERM and five seconds later
// SIGKILL, and the slot is free only when none is left (§19.10).
func TestTheEndOfARun(t *testing.T) {
	for _, how := range []string{"the connection closes", "close"} {
		t.Run(how, func(t *testing.T) {
			r := newRig(t)
			tube := r.connect(alice)
			hello(t, tube)
			if err := helperwire.Write(tube, helperwire.Message{Type: helperwire.TypeOpen}, -1); err != nil {
				t.Fatal(err)
			}
			opened, fd := readKeep(t, tube)
			mustBe(t, opened, helperwire.TypeOpened)
			// Tube's descriptor of the device goes with Tube.
			if err := unix.Close(fd); err != nil {
				t.Fatal(err)
			}
			configure(t, tube, network4, 0)
			r.m.setProcs(471, 100, 101)
			r.m.mu.Lock()
			r.m.stubborn[101] = true
			r.m.mu.Unlock()
			far := r.m.device(opened.Device)
			if how == "close" {
				if err := helperwire.Write(tube, helperwire.Message{Type: helperwire.TypeClose}, -1); err != nil {
					t.Fatal(err)
				}
			} else if err := tube.Close(); err != nil {
				t.Fatal(err)
			}
			eventually(t, "the run ends", func() bool { u := r.uses(); return len(u) == 1 && u[0].Ended })
			loaded, signals, _, _, _ := r.m.state()
			if loaded["com.apple/tubetest.1"] != overRules(t, 1) {
				t.Errorf("the rules are %q", loaded["com.apple/tubetest.1"])
			}
			if want := []sent{{100, unix.SIGTERM}, {101, unix.SIGTERM}}; !equalSignals(signals, want) {
				t.Errorf("signals %v, want %v", signals, want)
			}
			// The helper's descriptor of the device is closed: with Tube's gone too, the far
			// end has no one.
			if _, err := unix.Write(far, []byte("x")); err == nil {
				t.Error("the device is still open")
			}
			r.clk.Advance(4 * time.Second)
			r.s.tick(r.ctx)
			if _, signals, _, _, _ := r.m.state(); len(signals) != 2 {
				t.Errorf("a signal before five seconds: %v", signals)
			}
			if u := r.uses(); len(u) != 1 {
				t.Errorf("the slot is free with a process left: %+v", u)
			}
			r.clk.Advance(time.Second)
			r.s.tick(r.ctx)
			_, signals, held, _, _ := r.m.state()
			if signals[len(signals)-1] != (sent{101, unix.SIGKILL}) {
				t.Errorf("signals %v", signals)
			}
			if held != 1 {
				t.Error("the token of pf was given back while a slot was in use")
			}
			r.s.tick(r.ctx)
			if u := r.uses(); len(u) != 0 {
				t.Errorf("the slot is not free: %+v", u)
			}
			if _, _, held, given, _ := r.m.state(); held != 0 || len(given) != 1 {
				t.Errorf("pf: %d held, given back %v", held, given)
			}
			// The slot is free for the next run, with a new token of pf.
			_, m, _ := r.open(bob)
			if m.Slot != 1 {
				t.Errorf("the next run has slot %d", m.Slot)
			}
		})
	}
}

// equalSignals compares two lists of signals.
func equalSignals(a, b []sent) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestTheRulesGoAway: the rules of a slot changed, or pf off, kill the group's processes at
// once, load the rules again and tell the run (§19.10).
func TestTheRulesGoAway(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(m *fakeMachine)
		reason string
	}{
		{"the anchor flushed", func(m *fakeMachine) { m.written["com.apple/tubetest.1"] = "" }, "the rules of the slot were changed"},
		{"another rule", func(m *fakeMachine) {
			m.written["com.apple/tubetest.1"] = writtenBack(m.loaded["com.apple/tubetest.1"]) + "\npass out all"
		}, "the rules of the slot were changed"},
		{"pf off", func(m *fakeMachine) { m.pfOn, m.held = false, map[string]bool{} }, "pf was turned off"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			tube, _, _ := r.open(alice)
			configure(t, tube, network4, 50123)
			r.m.setProcs(471, 200)
			r.s.tick(r.ctx)
			if _, signals, _, _, _ := r.m.state(); len(signals) != 0 {
				t.Fatalf("signals while the rules were there: %v", signals)
			}
			r.m.mu.Lock()
			want := r.m.loaded["com.apple/tubetest.1"]
			tt.change(r.m)
			r.m.mu.Unlock()
			r.s.tick(r.ctx)
			m, _ := read(t, tube)
			mustBe(t, m, helperwire.TypeBroken)
			if m.Reason != tt.reason {
				t.Errorf("the reason is %q", m.Reason)
			}
			loaded, signals, _, _, pfOn := r.m.state()
			if !equalSignals(signals, []sent{{200, unix.SIGKILL}}) {
				t.Errorf("signals %v", signals)
			}
			if loaded["com.apple/tubetest.1"] != want || !pfOn {
				t.Errorf("the rules were not loaded again, or pf is off (%v)", pfOn)
			}
			// It is told once.
			r.m.mu.Lock()
			tt.change(r.m)
			r.m.mu.Unlock()
			r.s.tick(r.ctx)
			if err := tube.SetReadDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			if m, _, err := helperwire.Read(tube); err == nil {
				t.Errorf("told again: %+v", m)
			}
		})
	}
}

// TestTheHelperStartsAgain: a group's processes of an earlier helper are stopped, with the
// rules of a run that is over in every anchor (§19.10).
func TestTheHelperStartsAgain(t *testing.T) {
	r := newRig(t)
	r.m.setProcs(472, 300)
	r.s.Start(r.ctx)
	loaded, signals, held, _, _ := r.m.state()
	for n := 1; n <= 2; n++ {
		if a := "com.apple/tubetest." + strconv.Itoa(n); loaded[a] != overRules(t, n) {
			t.Errorf("%s has %q", a, loaded[a])
		}
	}
	if !equalSignals(signals, []sent{{300, unix.SIGTERM}}) || held != 1 {
		t.Errorf("signals %v, %d tokens of pf", signals, held)
	}
	if u := r.uses(); len(u) != 1 || u[0].Slot != 2 || !u[0].Ended {
		t.Errorf("uses %+v", u)
	}
	r.s.tick(r.ctx)
	if _, _, held, _, _ := r.m.state(); held != 0 || len(r.uses()) != 0 {
		t.Errorf("after the processes ended: %d tokens, uses %+v", held, r.uses())
	}
}

func TestStatus(t *testing.T) {
	r := newRig(t)
	r.open(alice)
	tube, _, _ := r.open(bob)
	r.m.setProcs(472, 400)
	if err := tube.Close(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the run ends", func() bool { u := r.uses(); return len(u) == 2 && u[1].Ended })
	// Status needs no hello, and is told to another version too.
	m, _ := ask(t, r.connect(bob), helperwire.Message{Type: helperwire.TypeStatus, Seq: 5})
	mustBe(t, m, helperwire.TypeStatus)
	want := []helperwire.SlotUse{{Slot: 1, UID: alice.UID}, {Slot: 2, UID: bob.UID, Ended: true}}
	if m.Version != testVersion || len(m.Uses) != 2 || m.Uses[0] != want[0] || m.Uses[1] != want[1] {
		t.Errorf("status is %+v", m)
	}
}

// TestStop: the helper stopping ends the runs, removes the rules and gives back pf's token.
func TestStop(t *testing.T) {
	r := newRig(t)
	tube, _, _ := r.open(alice)
	configure(t, tube, network4, 0)
	r.m.setProcs(471, 500)
	r.s.Stop(r.ctx)
	loaded, signals, held, _, _ := r.m.state()
	if len(loaded) != 0 || held != 0 {
		t.Errorf("after Stop: rules %v, %d tokens of pf", loaded, held)
	}
	if !equalSignals(signals, []sent{{500, unix.SIGTERM}}) {
		t.Errorf("signals %v", signals)
	}
	t.Run("a process that does not end", func(t *testing.T) {
		r := newRig(t)
		r.open(alice)
		r.m.setProcs(471, 600)
		r.m.mu.Lock()
		r.m.stubborn[600] = true
		r.m.mu.Unlock()
		start := time.Now()
		r.s.Stop(r.ctx)
		if time.Since(start) < killAfter-time.Second {
			t.Error("Stop did not wait for the process")
		}
		_, signals, _, _, _ := r.m.state()
		if signals[len(signals)-1] != (sent{600, unix.SIGKILL}) {
			t.Errorf("signals %v", signals)
		}
	})
}

// TestServe: the server on a socket, with who connected read from it.
func TestServe(t *testing.T) {
	r := newRig(t)
	dir, err := os.MkdirTemp("", "th")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	ln, err := listen(filepath.Join(dir, "s.sock"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(r.ctx)
	done := make(chan error, 1)
	go func() { done <- r.s.Serve(ctx, ln) }()
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: filepath.Join(dir, "s.sock"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	hello(t, c)
	m, _ := ask(t, c, helperwire.Message{Type: helperwire.TypeOpen})
	mustBe(t, m, helperwire.TypeOpened)
	if u := r.uses(); len(u) != 1 || u[0].UID != uint32(os.Getuid()) {
		t.Errorf("uses %+v, want the uid %d", u, os.Getuid())
	}
	if st, err := os.Stat(filepath.Join(dir, "s.sock")); err != nil || st.Mode().Perm() != 0o666 {
		t.Errorf("the socket: %v, %v", st, err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not end")
	}
	if loaded, _, held, _, _ := r.m.state(); len(loaded) != 0 || held != 0 {
		t.Errorf("after Serve: rules %v, %d tokens of pf", loaded, held)
	}
}

// TestTooManyConnections: beyond maxConns a connection is closed at once.
func TestTooManyConnections(t *testing.T) {
	r := newRig(t)
	for range maxConns {
		r.s.conns <- struct{}{}
	}
	dir, err := os.MkdirTemp("", "th")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	ln, err := listen(filepath.Join(dir, "s.sock"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(r.ctx)
	defer cancel()
	go func() { _ = r.s.Serve(ctx, ln) }()
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: filepath.Join(dir, "s.sock"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if err := helperwire.Write(c, helperwire.Message{Type: helperwire.TypeStatus}, -1); err == nil {
		_, _, err = helperwire.Read(c)
		if !errors.Is(err, &errors.Error{Tag: helperwire.TagSocketClosed}) {
			t.Errorf("the connection was served: %v", err)
		}
	}
}

func TestListenFails(t *testing.T) {
	_, err := listen(filepath.Join(t.TempDir(), "no", "such", "folder", "s.sock"))
	if err == nil {
		t.Fatal("listening in a folder that does not exist worked")
	}
	if e, ok := errors.FromError(err); !ok || !e.HasRoute("listen.HelperListenFailed") {
		t.Errorf("the error is %v", err)
	}
}

func TestSameRules(t *testing.T) {
	over := "block drop out quick proto { tcp udp } from any to any group 471\n"
	run, err := helperwire.Rules(helperwire.Slot{N: 1, GID: 471}, network4, "utun5", 50123)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		have   string
		loaded string
		ok     bool
	}{
		{"over", "block drop out quick proto tcp all group = 471\nblock drop out quick proto udp all group = 471", over, true},
		{"over, as pfctl spaces it", "block drop out quick proto tcp all group = 471\n  block drop out quick proto udp  all group = 471  \n", over, true},
		{"a run", writtenBack(run), run, true},
		{"empty", "", over, false},
		{"one rule missing", "block drop out quick proto udp all group = 471", over, false},
		{"another group", "block drop out quick proto tcp all group = 470\nblock drop out quick proto udp all group = 470", over, false},
		{"the last one changed", strings.Replace(writtenBack(run), "block drop out quick proto udp all group = 471", "pass out quick proto udp all group = 471", 1), run, false},
		{"nothing loaded", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sameRules(tt.have, tt.loaded, 471); got != tt.ok {
				t.Errorf("sameRules says %v", got)
			}
		})
	}
}
