// SPDX-License-Identifier: GPL-2.0-only

// The tests of macOS's sandbox without root (docs/SPEC.md §19.13): a fake helper on a unix
// socket of the test, a device that is one end of a socket pair, and the test binary as the
// launcher (with a fake of what the launcher does to the machine) and as the application.

package sandbox

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/core/errtest"
	"github.com/rm4n0s/tube/internal/core/helperwire"
	"github.com/rm4n0s/tube/internal/core/socks"
	"github.com/rm4n0s/tube/internal/core/vpn"
	"golang.org/x/sys/unix"
)

// The variables of the test binary's other roles.
const (
	// fakeLauncherVar makes the test binary a launcher whose helper is at this socket.
	fakeLauncherVar = "TUBE_TEST_FAKE_LAUNCHER"
	// fakeProbeVar is the datagram socket to which the fake launcher sends its nonce.
	fakeProbeVar = "TUBE_TEST_FAKE_PROBE"
	// appVar makes the test binary the application: exit7, wait, stubborn or report.
	appVar = "TUBE_TEST_APP"
)

func TestMain(m *testing.M) {
	if sock := os.Getenv(fakeLauncherVar); sock != "" {
		err := launch(fakeLaunch{realLaunch: realLaunch{start: os.NewFile(launcherFD, "tube-start"), socket: sock}, probePath: os.Getenv(fakeProbeVar)}, os.Args)
		fmt.Fprintln(os.Stderr, "fake launcher:", err)
		os.Exit(launcherStatus(err))
	}
	// A fake launcher starts tube-socks as the real one does: the test binary, with its argv[0].
	if len(os.Args) > 0 && os.Args[0] == socks.Argv0 {
		os.Exit(socks.Main())
	}
	if mode := os.Getenv(appVar); mode != "" {
		os.Exit(testApp(mode))
	}
	os.Exit(m.Run())
}

// fakeLaunch is the launcher without root: it is admitted by the fake helper, keeps its group,
// sends its nonce to the test instead of a probe, and exec's the application without the
// variable that made it a launcher.
type fakeLaunch struct {
	realLaunch
	probePath string
}

func (fakeLaunch) setGroup() error { return nil }

func (f fakeLaunch) probe(nonce [NonceSize]byte) error {
	c, err := net.Dial("unixgram", f.probePath)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	_, err = c.Write(nonce[:])
	return err
}

func (fakeLaunch) exec(path string, argv []string) error {
	env := slices.DeleteFunc(os.Environ(), func(e string) bool { return strings.HasPrefix(e, fakeLauncherVar+"=") })
	return syscall.Exec(path, argv, env)
}

// appReport is what the application report prints.
type appReport struct {
	Args       []string `json:"args"`
	Cwd        string   `json:"cwd"`
	FD3        bool     `json:"fd3"`
	IsLauncher bool     `json:"is_launcher"`
	// Proxy is ALL_PROXY, and Lower all_proxy.
	Proxy string `json:"proxy"`
	Lower string `json:"lower"`
}

// testApp is the test binary as the application.
func testApp(mode string) int {
	switch mode {
	case "exit7":
		return 7
	case "stubborn":
		signal.Ignore(syscall.SIGTERM)
		if _, err := os.Stdout.WriteString("ready\n"); err != nil {
			return 1
		}
		time.Sleep(time.Hour)
	case "wait":
		if _, err := os.Stdout.WriteString("ready\n"); err != nil {
			return 1
		}
		time.Sleep(time.Hour)
	case "report":
		cwd, _ := os.Getwd()
		_, err := unix.FcntlInt(launcherFD, unix.F_GETFD, 0)
		r := appReport{Args: os.Args, Cwd: cwd, FD3: err == nil, IsLauncher: os.Getenv(fakeLauncherVar) != "",
			Proxy: os.Getenv("ALL_PROXY"), Lower: os.Getenv("all_proxy")}
		if json.NewEncoder(os.Stdout).Encode(r) != nil {
			return 1
		}
	}
	return 0
}

// machineAddr is the source address that the machine gives the application's packets.
var machineAddr = netip.MustParseAddr("192.168.0.114")

// testNetwork is the tunnel of the tests.
var testNetwork = vpn.Network{Addrs: []netip.Prefix{netip.MustParsePrefix("10.8.0.2/24")}, MTU: 1500}

// fakeHelper is a helper of the test: it answers as §19.5 says, unless told otherwise, and plays
// the kernel's side of the device.
type fakeHelper struct {
	t       *testing.T
	exe     string
	dir     string
	version string

	// What it does differently.
	uses        int
	launcher    string
	refuseHello string
	openFails   bool
	badSlot     bool
	silent      bool
	wrongType   bool
	refuseAdmit bool
	dropProbe   bool
	failConfig  bool
	// rulesGone makes the helper find the rules gone when a launcher is admitted: "broken"
	// sends broken, "kill" kills the launcher first, as the watchdog does (§19.10), and
	// "kill only" kills it and says nothing, as someone else would.
	rulesGone string
	// appOnly makes refuseAdmit, dropProbe and rulesGone apply to the application's launcher
	// only, which comes after tube-socks' (§19.9).
	appOnly bool
	// noToken refuses the token of the application's launcher.
	noToken bool

	mu     sync.Mutex
	tube   *net.UnixConn
	kernel *os.File
	// tokens are the tokens that let a launcher in, once each.
	tokens     map[string]bool
	networks   []helperwire.Network
	socksPorts []uint16
	admitted   int
	probesSeen int
	closed     chan struct{}
}

// newFakeHelper starts a fake helper and makes it the one that Tube connects to.
func newFakeHelper(t *testing.T, set func(*fakeHelper)) *fakeHelper {
	t.Helper()
	dir, err := os.MkdirTemp("", "tube")
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h := &fakeHelper{t: t, exe: exe, dir: dir, version: "test", launcher: exe, tokens: map[string]bool{}, closed: make(chan struct{})}
	if set != nil {
		set(h)
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, "helper.sock"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	probe, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: filepath.Join(dir, "probe.sock"), Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	old := helperSocket
	helperSocket = filepath.Join(dir, "helper.sock")
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		h.accept(ln)
	}()
	go func() {
		defer wg.Done()
		h.probes(probe)
	}()
	t.Cleanup(func() {
		helperSocket = old
		_ = ln.Close()
		_ = probe.Close()
		h.mu.Lock()
		if h.kernel != nil {
			_ = h.kernel.Close()
		}
		if h.tube != nil {
			_ = h.tube.Close()
		}
		h.mu.Unlock()
		wg.Wait()
		_ = os.RemoveAll(dir)
	})
	return h
}

// env is the environment of a run whose launcher is the test binary.
func (h *fakeHelper) env(mode string) []string {
	return append(os.Environ(), fakeLauncherVar+"="+filepath.Join(h.dir, "helper.sock"),
		fakeProbeVar+"="+filepath.Join(h.dir, "probe.sock"), appVar+"="+mode)
}

// accept serves every connection until the listener closes.
func (h *fakeHelper) accept(ln *net.UnixListener) {
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		c, err := ln.AcceptUnix()
		if err != nil {
			return
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.serve(c)
		}()
	}
}

// serve answers one connection: Tube's, or a launcher's.
func (h *fakeHelper) serve(c *net.UnixConn) {
	defer func() { _ = c.Close() }()
	isTube := false
	for {
		m, fd, err := helperwire.Read(c)
		if fd >= 0 {
			_ = unix.Close(fd)
		}
		if err != nil || m.Type == helperwire.TypeClose {
			if isTube {
				close(h.closed)
			}
			return
		}
		if m.Type == helperwire.TypeHello {
			isTube = true
		}
		if h.silent {
			continue
		}
		reply, replyFD := h.answer(c, m)
		reply.Seq = m.Seq
		if h.wrongType {
			reply.Type = helperwire.TypeToken
		}
		err = helperwire.Write(c, reply, replyFD)
		if replyFD >= 0 {
			_ = unix.Close(replyFD)
		}
		if err != nil {
			return
		}
	}
}

// answer is the answer to one message, and the descriptor that goes with it.
func (h *fakeHelper) answer(c *net.UnixConn, m helperwire.Message) (helperwire.Message, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch m.Type {
	case helperwire.TypeHello:
		h.tube = c
		switch {
		case h.refuseHello != "":
			return helperwire.Message{Type: helperwire.TypeFailed, Tag: h.refuseHello, Text: "no", Meta: map[string]string{"helper": "0.0.1"}}, -1
		case m.Version != h.version:
			return helperwire.Message{Type: helperwire.TypeFailed, Tag: helperwire.TagOtherVersion, Meta: map[string]string{"helper": h.version}}, -1
		}
		return helperwire.Message{Type: helperwire.TypeWelcome, Version: h.version}, -1
	case helperwire.TypeStatus:
		uses := make([]helperwire.SlotUse, h.uses)
		return helperwire.Message{Type: helperwire.TypeStatus, Version: h.version, Uses: uses}, -1
	case helperwire.TypeOpen:
		if h.openFails {
			return helperwire.Message{Type: helperwire.TypeFailed, Tag: helperwire.TagNoFreeSlot, Text: "every slot of the helper is in use"}, -1
		}
		fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
		if err != nil {
			h.t.Error(err)
			return helperwire.Message{Type: helperwire.TypeFailed}, -1
		}
		h.kernel = os.NewFile(uintptr(fds[1]), "kernel")
		token := bytes.Repeat([]byte{7}, helperwire.TokenSize)
		h.tokens[string(token)] = true
		slot := 1
		if h.badSlot {
			slot = 0
		}
		return helperwire.Message{Type: helperwire.TypeOpened, Slot: slot, GID: 470, Launcher: h.launcher, Device: "utun9", Token: token}, fds[0]
	case helperwire.TypeToken:
		if h.noToken {
			return helperwire.Message{Type: helperwire.TypeFailed, Tag: "HelperNoToken", Text: "no token"}, -1
		}
		token := bytes.Repeat([]byte{byte(8 + len(h.tokens))}, helperwire.TokenSize)
		h.tokens[string(token)] = true
		return helperwire.Message{Type: helperwire.TypeToken, Token: token}, -1
	case helperwire.TypeConfigure:
		if h.failConfig {
			return helperwire.Message{Type: helperwire.TypeFailed, Tag: "HelperNetworkBadMTU", Text: "bad"}, -1
		}
		h.networks = append(h.networks, *m.Network)
		h.socksPorts = append(h.socksPorts, m.SocksPort)
		return helperwire.Message{Type: helperwire.TypeConfigured}, -1
	case helperwire.TypeAdmit:
		// The first launcher is tube-socks', the second the application's.
		failing := !h.appOnly || h.admitted >= 1
		if (h.refuseAdmit && failing) || m.Slot != 1 || !h.tokens[string(m.Token)] {
			return helperwire.Message{Type: helperwire.TypeFailed, Tag: "HelperAdmitRefused", Text: "the launcher is not let into the slot"}, -1
		}
		delete(h.tokens, string(m.Token))
		h.admitted++
		if h.rulesGone != "" && failing {
			h.watchdog(c)
		}
		return helperwire.Message{Type: helperwire.TypeAdmitted}, -1
	}
	return helperwire.Message{Type: helperwire.TypeFailed, Tag: "HelperUnexpected"}, -1
}

// probes writes into the device, as pf would, the probe of each nonce that a fake launcher
// sends.
func (h *fakeHelper) probes(c *net.UnixConn) {
	buf := make([]byte, 64)
	for {
		n, err := c.Read(buf)
		if err != nil {
			return
		}
		h.mu.Lock()
		drop := h.dropProbe && (!h.appOnly || h.probesSeen >= 1)
		h.probesSeen++
		h.mu.Unlock()
		if drop || n != NonceSize {
			continue
		}
		var nonce [NonceSize]byte
		copy(nonce[:], buf[:n])
		h.write(ProbePacket(machineAddr, nonce))
	}
}

// write writes an IPv4 packet into the device from the kernel's side.
func (h *fakeHelper) write(packet []byte) {
	h.mu.Lock()
	k := h.kernel
	h.mu.Unlock()
	b := binary.BigEndian.AppendUint32(nil, familyIPv4)
	if _, err := k.Write(append(b, packet...)); err != nil {
		h.t.Error(err)
	}
}

// send sends Tube a message, as the helper does when the rules broke.
func (h *fakeHelper) send(m helperwire.Message) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := helperwire.Write(h.tube, m, -1); err != nil {
		h.t.Error(err)
	}
}

// watchdog finds the rules gone a moment after the launcher on c was admitted: it kills the
// launcher when rulesGone is "kill" or "kill only", and sends broken unless it is "kill only".
func (h *fakeHelper) watchdog(c *net.UnixConn) {
	pid := -1
	if raw, err := c.SyscallConn(); err == nil {
		_ = raw.Control(func(fd uintptr) {
			pid, err = unix.GetsockoptInt(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERPID)
		})
	}
	kill, tell := h.rulesGone != "broken", h.rulesGone != "kill only"
	go func() {
		time.Sleep(100 * time.Millisecond)
		if kill {
			if err := unix.Kill(pid, unix.SIGKILL); err != nil {
				h.t.Errorf("killing the launcher %d: %v", pid, err)
			}
		}
		if tell {
			h.send(helperwire.Message{Type: helperwire.TypeBroken, Reason: "the rules of the slot were changed"})
		}
	}()
}

// dropTube closes Tube's connection, as a helper that ended.
func (h *fakeHelper) dropTube() {
	h.mu.Lock()
	defer h.mu.Unlock()
	_ = h.tube.Close()
}

// readAll reads the device as the pump does, until it is closed, and hands every packet over.
func readAll(t *testing.T, s *Sandbox) <-chan []byte {
	t.Helper()
	got := make(chan []byte, 64)
	go func() {
		defer close(got)
		buf := make([]byte, 2000)
		for {
			n, err := s.Device().Read(buf)
			if err != nil {
				return
			}
			got <- slices.Clone(buf[:n])
		}
	}()
	return got
}

// started starts a sandbox on the fake helper, configured, with its device read.
func started(t *testing.T, h *fakeHelper, opts Options) (*Sandbox, <-chan []byte) {
	t.Helper()
	ctx := context.Background()
	if opts.Version == "" {
		opts.Version = "test"
	}
	s, err := Start(ctx, opts)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.Configure(ctx, testNetwork, nil); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	return s, readAll(t, s)
}

// running starts the application in the mode "wait" and returns once it said "ready": a
// signal that comes while the launcher is still in its exec may be lost on macOS, which the
// tests must not depend on.
func running(t *testing.T, h *fakeHelper) *Sandbox {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	s, _ := started(t, h, Options{Path: h.exe, Argv: []string{"x"}, Env: h.env("wait"), Stdout: w})
	err = s.Run(context.Background())
	_ = w.Close()
	if err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(r).ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("the application said %q, %v", line, err)
	}
	return s
}

// TestCheckOnMacOS: Check is the hello of §19.11 and a free slot.
func TestCheckOnMacOS(t *testing.T) {
	tests := []struct {
		name  string
		set   func(*fakeHelper)
		ver   string
		route string
	}{
		{name: "ok", ver: "test"},
		{name: "other version", ver: "0.9.0", route: "Check->link.hello.MacHelperOtherVersion"},
		{name: "refused", ver: "test", set: func(h *fakeHelper) { h.refuseHello = "HelperUnexpected" }, route: "Check->link.hello.MacHelperRefused"},
		{name: "no free slot", ver: "test", set: func(h *fakeHelper) { h.uses = helperwire.Slots }, route: "Check.MacNoFreeSlot"},
		{name: "wrong answer", ver: "test", set: func(h *fakeHelper) { h.wrongType = true }, route: "Check->link.hello->link.exchange.MacHelperProtocol"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			newFakeHelper(t, tt.set)
			err := Check(context.Background(), tt.ver)
			if tt.route == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			meta := errtest.Route(t, err, tt.route)
			if tt.name == "other version" && meta["helper"] != "test" {
				t.Errorf("metadata %v", meta)
			}
		})
	}
	t.Run("not installed", func(t *testing.T) {
		old := helperSocket
		helperSocket = filepath.Join(t.TempDir(), "none.sock")
		defer func() { helperSocket = old }()
		err := Check(context.Background(), "test")
		errtest.Route(t, err, "Check->dialHelper.MacHelperNotInstalled")
		if e, _ := errors.FromError(err); !strings.Contains(e.Message, "sudo tube --install-helper") {
			t.Errorf("message %q", e.Message)
		}
	})
}

// TestStartOnMacOS: what the helper's answer to hello and open can be.
func TestStartOnMacOS(t *testing.T) {
	tests := []struct {
		name  string
		set   func(*fakeHelper)
		ctx   time.Duration
		route string
	}{
		{name: "silent", set: func(h *fakeHelper) { h.silent = true }, route: "Start->Sandbox.open->link.hello->link.exchange.MacHelperSilent"},
		{name: "cancelled", set: func(h *fakeHelper) { h.silent = true }, ctx: 100 * time.Millisecond, route: "Start->Sandbox.open->link.hello->link.exchange.MacHelperCancelled"},
		{name: "open failed", set: func(h *fakeHelper) { h.openFails = true }, route: "Start->Sandbox.open.MacOpenFailed"},
		{name: "bad slot", set: func(h *fakeHelper) { h.badSlot = true }, route: "Start->Sandbox.open.MacOpenedInvalid"},
		{name: "relative launcher", set: func(h *fakeHelper) { h.launcher = "launch-1" }, route: "Start->Sandbox.open.MacOpenedInvalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newFakeHelper(t, tt.set)
			ctx := context.Background()
			timeout := 200 * time.Millisecond
			if tt.ctx > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.ctx)
				defer cancel()
				timeout = 10 * time.Second
			}
			s, err := Start(ctx, Options{Version: "test", StepTimeout: timeout})
			if s != nil {
				t.Fatal("Start gave a sandbox")
			}
			errtest.Route(t, err, tt.route)
			select {
			case <-h.closed:
			case <-time.After(5 * time.Second):
				t.Error("the connection to the helper stayed open")
			}
		})
	}
	t.Run("cancelled before", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := Start(ctx, Options{})
		errtest.Route(t, err, "Start.SandboxStartCancelled")
	})
}

// TestConfigureOnMacOS: the helper gets the tunnel's addresses and MTU; its refusal.
func TestConfigureOnMacOS(t *testing.T) {
	h := newFakeHelper(t, nil)
	s, _ := started(t, h, Options{})
	h.mu.Lock()
	got := h.networks
	h.mu.Unlock()
	if len(got) != 1 || got[0].MTU != 1500 || len(got[0].Addrs) != 1 || got[0].Addrs[0] != testNetwork.Addrs[0] {
		t.Errorf("the helper got %+v", got)
	}
	_ = s.Close()

	// The new fake is the one that Start connects to.
	newFakeHelper(t, func(h *fakeHelper) { h.failConfig = true })
	s, err := Start(context.Background(), Options{Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	_, err = s.Configure(context.Background(), testNetwork, nil)
	errtest.Route(t, err, "Sandbox.Configure->Sandbox.configure.SandboxConfigureFailed")
}

// TestRunOnMacOS: tube-socks' launcher and then the application's are admitted, each with a
// token of its own, their probes are seen and dropped, and the application is exec'd in its
// place with its arguments, folder and streams, without the pipe, and with ALL_PROXY for
// tube-socks, whose port the helper's rules get (§19.9).
func TestRunOnMacOS(t *testing.T) {
	h := newFakeHelper(t, nil)
	out, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	dir := t.TempDir()
	// A proxy of the user's environment is replaced.
	env := append(h.env("report"), "ALL_PROXY=http://proxy.example:3128", "all_proxy=http://proxy.example:3128")
	s, packets := started(t, h, Options{Path: h.exe, Argv: []string{"report-app", "a b", "c"}, Env: env, Dir: dir, Stdout: out})
	if err := s.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	port := s.socksPort
	if port == 0 {
		t.Fatal("no port of tube-socks")
	}
	// tube-socks takes connections, and refuses the machine's loopback.
	if rep := socksConnect(t, port, netip.MustParseAddrPort("127.0.0.1:9")); rep != 2 {
		t.Errorf("tube-socks answered %d to a connection to the loopback", rep)
	}
	st, err := s.Wait()
	if err != nil || st.Status() != 0 {
		t.Fatalf("Wait: %+v, %v", st, err)
	}
	data, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	var r appReport
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatalf("%v: %s", err, data)
	}
	realDir, _ := filepath.EvalSymlinks(dir)
	if !slices.Equal(r.Args, []string{"report-app", "a b", "c"}) || (r.Cwd != dir && r.Cwd != realDir) || r.FD3 || r.IsLauncher {
		t.Errorf("the application saw %+v", r)
	}
	proxy := "socks5h://127.0.0.1:" + strconv.Itoa(int(port))
	if r.Proxy != proxy || r.Lower != proxy {
		t.Errorf("the application's proxy is %q and %q, want %q", r.Proxy, r.Lower, proxy)
	}
	h.mu.Lock()
	admitted, ports, left := h.admitted, slices.Clone(h.socksPorts), len(h.tokens)
	h.mu.Unlock()
	if admitted != 2 || left != 0 {
		t.Errorf("admitted %d times, %d tokens left", admitted, left)
	}
	// configure before the run, and again with the port of tube-socks.
	if !slices.Equal(ports, []uint16{0, port}) {
		t.Errorf("the helper got the ports %v", ports)
	}
	// After a reconnect the rules keep the port.
	if _, err := s.Configure(context.Background(), testNetwork, nil); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	ports = slices.Clone(h.socksPorts)
	h.mu.Unlock()
	if !slices.Equal(ports, []uint16{0, port, port}) {
		t.Errorf("after a new Configure the helper got the ports %v", ports)
	}
	// Close ends tube-socks with the run.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.socks.exited:
	default:
		t.Error("tube-socks still runs")
	}
	if c, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(int(port))); err == nil {
		_ = c.Close()
		t.Error("the port of tube-socks still listens")
	}
	// The probes are dropped: nothing reached the pump before the device closed.
	for p := range packets {
		t.Errorf("the pump got %x", p)
	}
}

// TestRunExitStatusOnMacOS: Wait gives the application's own status.
func TestRunExitStatusOnMacOS(t *testing.T) {
	h := newFakeHelper(t, nil)
	s, _ := started(t, h, Options{Path: h.exe, Argv: []string{"x"}, Env: h.env("exit7")})
	if err := s.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st, err := s.Wait(); err != nil || st.Status() != 7 {
		t.Fatalf("Wait: %+v, %v", st, err)
	}
	// After the end a signal does nothing.
	if err := s.Signal(syscall.SIGTERM); err != nil {
		t.Error(err)
	}
}

// TestRunFailsOnMacOS: what Run refuses, and the application never runs.
func TestRunFailsOnMacOS(t *testing.T) {
	plain := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(plain, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		set    func(*fakeHelper)
		path   string
		ctx    time.Duration
		route  string
		reason string
		// program is the launcher's program in the metadata, when it is checked.
		program string
	}{
		{name: "not found", path: "/nonexistent/app", route: "Sandbox.Run.SandboxAppNotFound"},
		{name: "not executable", path: plain, route: "Sandbox.Run.SandboxAppNotExecutable"},
		{name: "no launcher", set: func(h *fakeHelper) { h.launcher = "/nonexistent/launch-1" }, route: "Sandbox.Run->Sandbox.startSocks->Sandbox.launch.MacLaunchFailed", program: socks.Argv0},
		{name: "tube-socks not admitted", set: func(h *fakeHelper) { h.refuseAdmit = true }, route: "Sandbox.Run->Sandbox.startSocks->Sandbox.launch.MacLauncherEnded", program: socks.Argv0},
		{name: "no probe of tube-socks", set: func(h *fakeHelper) { h.dropProbe = true }, route: "Sandbox.Run->Sandbox.startSocks->Sandbox.launch.MacProbeNotSeen", reason: "no probe within 3s", program: socks.Argv0},
		{name: "no token", set: func(h *fakeHelper) { h.noToken = true }, route: "Sandbox.Run->Sandbox.newToken.MacTokenFailed"},
		{name: "not admitted", set: func(h *fakeHelper) { h.refuseAdmit, h.appOnly = true, true }, route: "Sandbox.Run->Sandbox.launch.MacLauncherEnded", program: "the application"},
		{name: "no probe", set: func(h *fakeHelper) { h.dropProbe, h.appOnly = true, true }, route: "Sandbox.Run->Sandbox.launch.MacProbeNotSeen", reason: "no probe within 3s", program: "the application"},
		{name: "rules gone before the probe", set: func(h *fakeHelper) { h.dropProbe, h.rulesGone, h.appOnly = true, "broken", true }, route: "Sandbox.Run->Sandbox.launch.MacProbeNotSeen", reason: "the rules of the slot were changed"},
		{name: "launcher killed for the rules", set: func(h *fakeHelper) { h.dropProbe, h.rulesGone, h.appOnly = true, "kill", true }, route: "Sandbox.Run->Sandbox.launch.MacProbeNotSeen", reason: "the rules of the slot were changed"},
		{name: "launcher killed by someone else", set: func(h *fakeHelper) { h.dropProbe, h.rulesGone, h.appOnly = true, "kill only", true }, route: "Sandbox.Run->Sandbox.launch.MacLauncherEnded"},
		{name: "cancelled", set: func(h *fakeHelper) { h.dropProbe, h.appOnly = true, true }, ctx: 1500 * time.Millisecond, route: "Sandbox.Run->Sandbox.launch.MacRunCancelled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newFakeHelper(t, tt.set)
			mark := filepath.Join(t.TempDir(), "ran")
			path := tt.path
			if path == "" {
				path = "/usr/bin/touch"
			}
			s, _ := started(t, h, Options{Path: path, Argv: []string{"touch", mark}, Env: h.env("")})
			ctx := context.Background()
			if tt.ctx > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.ctx)
				defer cancel()
			}
			meta := errtest.Route(t, s.Run(ctx), tt.route)
			if (tt.reason != "" && meta["reason"] != tt.reason) || (tt.program != "" && meta["program"] != tt.program) {
				t.Errorf("metadata %v", meta)
			}
			if _, err := os.Stat(mark); err == nil {
				t.Error("the application ran")
			}
		})
	}
}

// socksConnect asks tube-socks on the port for a connection to to, and returns its reply.
func socksConnect(t *testing.T, port uint16, to netip.AddrPort) byte {
	t.Helper()
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(int(port)), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	req := []byte{5, 1, 0, 5, 1, 0, 1}
	a := to.Addr().As4()
	req = append(append(req, a[:]...), byte(to.Port()>>8), byte(to.Port()))
	if _, err := c.Write(req); err != nil {
		t.Fatal(err)
	}
	var greet [2]byte
	var reply [10]byte
	if _, err := io.ReadFull(c, greet[:]); err != nil || greet != [2]byte{5, 0} {
		t.Fatalf("the greeting: %v, %v", greet, err)
	}
	if _, err := io.ReadFull(c, reply[:]); err != nil {
		t.Fatalf("the reply: %v", err)
	}
	return reply[1]
}

// TestRunSocksOnMacOS: the user.js of Tube's own profile, and what stops tube-socks.
func TestRunSocksOnMacOS(t *testing.T) {
	t.Run("user.js", func(t *testing.T) {
		h := newFakeHelper(t, nil)
		profile := t.TempDir()
		js := filepath.Join(profile, socks.UserJSName)
		if err := os.WriteFile(js, []byte("user_pref(\"network.proxy.type\", 0);\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		s, _ := started(t, h, Options{Path: h.exe, Argv: []string{"x"}, Env: h.env("exit7"), OwnProfile: profile})
		if err := s.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(js)
		if err != nil || string(data) != socks.UserJS(s.socksPort) {
			t.Errorf("user.js is %q, %v", data, err)
		}
		if st, err := os.Stat(js); err != nil || st.Mode().Perm() != 0o600 {
			t.Errorf("user.js: %v, %v", st, err)
		}
		// Nothing else is left in the folder.
		if entries, err := os.ReadDir(profile); err != nil || len(entries) != 1 {
			t.Errorf("the folder has %v, %v", entries, err)
		}
	})
	t.Run("user.js cannot be written", func(t *testing.T) {
		h := newFakeHelper(t, nil)
		mark := filepath.Join(t.TempDir(), "ran")
		s, _ := started(t, h, Options{Path: "/usr/bin/touch", Argv: []string{"touch", mark}, Env: h.env(""), OwnProfile: filepath.Join(t.TempDir(), "none")})
		errtest.Route(t, s.Run(context.Background()), "Sandbox.Run->writeUserJS.MacUserJSFailed")
		if _, err := os.Stat(mark); err == nil {
			t.Error("the application ran")
		}
	})
	t.Run("tube-socks says nothing", func(t *testing.T) {
		h := newFakeHelper(t, nil)
		mark := filepath.Join(t.TempDir(), "ran")
		// A program that is not tube-socks: it ends without a port.
		s, _ := started(t, h, Options{Path: "/usr/bin/touch", Argv: []string{"touch", mark}, Env: h.env(""), Exe: "/usr/bin/true"})
		meta := errtest.Route(t, s.Run(context.Background()), "Sandbox.Run->Sandbox.startSocks.MacSocksNotReady")
		if r, _ := meta["reason"].(string); !strings.HasPrefix(r, "it said nothing") {
			t.Errorf("metadata %v", meta)
		}
		if _, err := os.Stat(mark); err == nil {
			t.Error("the application ran")
		}
	})
}

// TestNetworkMessage: tube-socks gets the profile's DNS servers, else the VPN's, on port 53,
// the search domains, and IPv6 when the tunnel has it.
func TestNetworkMessage(t *testing.T) {
	v4 := netip.MustParsePrefix("10.8.0.2/24")
	v6 := netip.MustParsePrefix("fd00::2/64")
	vpnDNS := []netip.Addr{netip.MustParseAddr("10.8.0.1")}
	own := []netip.Addr{netip.MustParseAddr("9.9.9.9"), netip.MustParseAddr("2620:fe::fe")}
	tests := []struct {
		name string
		n    vpn.Network
		dns  []netip.Addr
		want socks.Message
	}{
		{"the VPN's", vpn.Network{Addrs: []netip.Prefix{v4}, DNSServers: vpnDNS, SearchDomains: []string{"corp.example"}},
			nil, socks.Message{Type: socks.TypeNetwork, DNS: []netip.AddrPort{netip.MustParseAddrPort("10.8.0.1:53")}, Search: []string{"corp.example"}}},
		{"the profile's, with IPv6", vpn.Network{Addrs: []netip.Prefix{v4, v6}, DNSServers: vpnDNS},
			own, socks.Message{Type: socks.TypeNetwork, DNS: []netip.AddrPort{netip.MustParseAddrPort("9.9.9.9:53"), netip.MustParseAddrPort("[2620:fe::fe]:53")}, IPv6: true}},
		{"none", vpn.Network{Addrs: []netip.Prefix{v4}}, nil, socks.Message{Type: socks.TypeNetwork}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := networkMessage(tt.n, tt.dns); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestWithProxy: ALL_PROXY and all_proxy are tube-socks', in place of the user's.
func TestWithProxy(t *testing.T) {
	got := withProxy([]string{"HOME=/h", "ALL_PROXY=http://p:1", "all_proxy=http://p:1", "ALL_PROXYX=keep", "http_proxy=http://p:2"}, 40123)
	want := []string{"HOME=/h", "ALL_PROXYX=keep", "http_proxy=http://p:2", "ALL_PROXY=socks5h://127.0.0.1:40123", "all_proxy=socks5h://127.0.0.1:40123"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	if NamesNote(true) != "" || !strings.Contains(NamesNote(false), "§19.9") {
		t.Errorf("NamesNote: %q, %q", NamesNote(true), NamesNote(false))
	}
}

// TestWaitOnMacOS: a signal reaches the application; the helper's broken and the end of its
// connection end the wait with an error; Close ends a stubborn application.
func TestWaitOnMacOS(t *testing.T) {
	t.Run("signal", func(t *testing.T) {
		h := newFakeHelper(t, nil)
		s := running(t, h)
		if err := s.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if st, err := s.Wait(); err != nil || st.Signal != syscall.SIGTERM || st.Status() != 128+15 {
			t.Fatalf("Wait: %+v, %v", st, err)
		}
	})
	t.Run("broken", func(t *testing.T) {
		h := newFakeHelper(t, nil)
		s := running(t, h)
		h.send(helperwire.Message{Type: helperwire.TypeBroken, Reason: "pf is off"})
		_, err := s.Wait()
		if meta := errtest.Route(t, err, "Sandbox.Wait.MacRulesGone"); meta["reason"] != "pf is off" {
			t.Errorf("metadata %v", meta)
		}
	})
	t.Run("killed then broken", func(t *testing.T) {
		h := newFakeHelper(t, nil)
		s := running(t, h)
		if err := s.cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		<-s.exited
		go func() {
			time.Sleep(100 * time.Millisecond)
			h.send(helperwire.Message{Type: helperwire.TypeBroken, Reason: "the anchor has no rules"})
		}()
		_, err := s.Wait()
		errtest.Route(t, err, "Sandbox.Wait.MacRulesGone")
	})
	t.Run("helper lost", func(t *testing.T) {
		h := newFakeHelper(t, nil)
		s := running(t, h)
		h.dropTube()
		_, err := s.Wait()
		errtest.Route(t, err, "Sandbox.Wait.MacHelperLost")
	})
	t.Run("stubborn", func(t *testing.T) {
		h := newFakeHelper(t, nil)
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = r.Close() }()
		s, _ := started(t, h, Options{Path: h.exe, Argv: []string{"x"}, Env: h.env("stubborn"), KillDelay: 300 * time.Millisecond, Stdout: w})
		err = s.Run(context.Background())
		_ = w.Close()
		if err != nil {
			t.Fatal(err)
		}
		// SIGTERM is ignored once it says so.
		if line, err := bufio.NewReader(r).ReadString('\n'); err != nil || line != "ready\n" {
			t.Fatalf("the application said %q, %v", line, err)
		}
		begin := time.Now()
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if st := exitStatusOf(s.cmd.ProcessState); st.Signal != syscall.SIGKILL {
			t.Errorf("the application ended with %+v", st)
		}
		if d := time.Since(begin); d < 300*time.Millisecond || d > 5*time.Second {
			t.Errorf("Close took %v", d)
		}
		select {
		case <-h.closed:
		case <-time.After(5 * time.Second):
			t.Error("the connection to the helper stayed open")
		}
	})
}

// TestUtun: the 4 bytes of the family, the rewriting, the probe, and the read deadline.
func TestUtun(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.SetNonblock(fds[1], true); err != nil {
		t.Fatal(err)
	}
	kernel := os.NewFile(uintptr(fds[1]), "kernel")
	defer func() { _ = kernel.Close() }()
	u, err := newUtun(fds[0], "utun9", clock.NewFake(time.Unix(0, 0)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = u.close() }()
	write := func(family uint32, p []byte) {
		t.Helper()
		if _, err := kernel.Write(append(binary.BigEndian.AppendUint32(nil, family), p...)); err != nil {
			t.Fatal(err)
		}
	}
	read := func() ([]byte, error) {
		buf := make([]byte, 2000)
		if err := u.SetReadDeadline(time.Now().Add(300 * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		n, err := u.Read(buf)
		return buf[:n], err
	}
	var nonce [NonceSize]byte
	nonce[0] = 1
	probe := ProbePacket(machineAddr, nonce)

	// Before the addresses, every packet is dropped.
	write(familyIPv4, probe)
	if p, err := read(); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("before the addresses: %x, %v", p, err)
	}
	u.setAddrs(testNetwork.Addrs)
	tunnel := testNetwork.Addrs[0].Addr()

	// The probe is seen once, from the tunnel's address, and dropped.
	seen := u.expect(nonce)
	write(familyIPv4, probe)
	if p, err := read(); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("the probe reached the pump: %x, %v", p, err)
	}
	if src := <-seen; src != tunnel {
		t.Errorf("the probe came from %v", src)
	}
	u.stopExpecting()
	// A late copy is dropped too, and a packet of another nonce passes with the tunnel's
	// address.
	write(familyIPv4, probe)
	var other [NonceSize]byte
	write(familyIPv4, ProbePacket(machineAddr, other))
	p, err := read()
	if err != nil {
		t.Fatal(err)
	}
	if src := netip.AddrFrom4([4]byte(p[12:16])); src != tunnel || len(p) != len(probe) {
		t.Errorf("the pump got %x", p)
	}

	// Write puts the family in front, and gives the machine's address back.
	reply := ProbePacket(netip.MustParseAddr("192.0.2.1"), other)
	copy(reply[16:20], tunnel.AsSlice())
	binary.BigEndian.PutUint16(reply[20:], probePort)
	binary.BigEndian.PutUint16(reply[22:], 49152)
	reply = fixChecksums(t, reply)
	if n, err := u.Write(reply); err != nil || n != len(reply) {
		t.Fatalf("Write: %d, %v", n, err)
	}
	buf := make([]byte, 2000)
	if err := kernel.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	n, err := kernel.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint32(buf) != familyIPv4 || netip.AddrFrom4([4]byte(buf[4+16:4+20])) != machineAddr {
		t.Errorf("the kernel got %x", buf[:n])
	}

	// What is refused.
	for _, bad := range [][]byte{nil, {0x10, 0}, make([]byte, maxPacket+1), ProbePacket(machineAddr, other)} {
		if _, err := u.Write(bad); !errors.Is(err, syscall.EINVAL) {
			t.Errorf("Write(%d bytes): %v", len(bad), err)
		}
	}
	if c := u.Counters(); c == (RewriterCounters{}) {
		t.Errorf("no counters: %+v", c)
	}
}

// fixChecksums makes the IP and UDP checksums of an IPv4 UDP packet right again.
func fixChecksums(t *testing.T, b []byte) []byte {
	t.Helper()
	binary.BigEndian.PutUint16(b[10:], 0)
	binary.BigEndian.PutUint16(b[10:], ^sum16(0, b[:20]))
	u := b[20:]
	binary.BigEndian.PutUint16(u[6:], 0)
	pseudo := append(slices.Clone(b[12:20]), 0, protoUDP, 0, byte(len(u)))
	v := ^sum16(sum16(0, pseudo), u)
	if v == 0 {
		v = 0xffff
	}
	binary.BigEndian.PutUint16(u[6:], v)
	return b
}

// fakeOS is what the launcher does to the machine, for the tests of launch.
type fakeOS struct {
	start    io.ReadCloser
	dialed   *net.UnixConn
	dialErr  error
	groupErr error
	probeErr error
	probed   [NonceSize]byte
	execPath string
	execArgv []string
}

func (f *fakeOS) startPipe() io.ReadCloser { return f.start }

func (f *fakeOS) dial() (*net.UnixConn, error) { return f.dialed, f.dialErr }

func (f *fakeOS) setGroup() error { return f.groupErr }

func (f *fakeOS) probe(nonce [NonceSize]byte) error {
	f.probed = nonce
	return f.probeErr
}

func (f *fakeOS) exec(path string, argv []string) error {
	f.execPath, f.execArgv = path, argv
	return errors.New("FakeExec", "exec'd")
}

// helperPair is a connection of the launcher and a helper that answers it with reply.
func helperPair(t *testing.T, reply string) *net.UnixConn {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	conn := func(fd int) *net.UnixConn {
		f := os.NewFile(uintptr(fd), "pair")
		defer func() { _ = f.Close() }()
		c, err := net.FileConn(f)
		if err != nil {
			t.Fatal(err)
		}
		return c.(*net.UnixConn)
	}
	launcher, helper := conn(fds[0]), conn(fds[1])
	t.Cleanup(func() { _ = helper.Close() })
	go func() {
		m, _, err := helperwire.Read(helper)
		if err != nil || m.Type != helperwire.TypeAdmit || m.Slot != 2 || len(m.Token) != helperwire.TokenSize {
			return
		}
		_ = helperwire.Write(helper, helperwire.Message{Type: reply, Seq: m.Seq, Tag: "HelperAdmitRefused"}, -1)
	}()
	return launcher
}

// TestLaunch: the launcher's steps, and where each can fail.
func TestLaunch(t *testing.T) {
	header := append(append([]byte{2}, bytes.Repeat([]byte{9}, helperwire.TokenSize)...), bytes.Repeat([]byte{5}, NonceSize)...)
	args := []string{"launch-2", "/bin/app", "app", "-x"}
	tests := []struct {
		name  string
		input []byte
		args  []string
		reply string
		set   func(*fakeOS)
		route string
	}{
		{name: "exec", input: append(slices.Clone(header), 'g'), reply: helperwire.TypeAdmitted, route: "launch->fakeOS.exec.FakeExec"},
		{name: "no application", input: header, args: []string{"launch-2", "/bin/app"}, route: "launch.MacLauncherBadStart"},
		{name: "short header", input: header[:10], route: "launch.MacLauncherNoHeader"},
		{name: "refused", input: header, reply: helperwire.TypeFailed, route: "launch->admit.MacLauncherNotAdmitted"},
		{name: "no go", input: append(slices.Clone(header), 'x'), reply: helperwire.TypeAdmitted, route: "launch.MacLauncherNoGo"},
		{name: "pipe ends", input: header, reply: helperwire.TypeAdmitted, route: "launch.MacLauncherNoGo"},
		{name: "group", input: header, reply: helperwire.TypeAdmitted, set: func(f *fakeOS) { f.groupErr = errors.New("FakeGroup", "no") }, route: "FakeGroup"},
		{name: "probe", input: header, reply: helperwire.TypeAdmitted, set: func(f *fakeOS) { f.probeErr = errors.New("FakeProbe", "no") }, route: "FakeProbe"},
		{name: "no helper", input: header, set: func(f *fakeOS) { f.dialErr = errors.New("FakeDial", "no") }, route: "FakeDial"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeOS{start: io.NopCloser(bytes.NewReader(tt.input))}
			if tt.reply != "" {
				f.dialed = helperPair(t, tt.reply)
			}
			if tt.set != nil {
				tt.set(f)
			}
			a := args
			if tt.args != nil {
				a = tt.args
			}
			errtest.Route(t, launch(f, a), tt.route)
			if tt.name == "exec" {
				if f.execPath != "/bin/app" || !slices.Equal(f.execArgv, []string{"app", "-x"}) || f.probed != [NonceSize]byte(bytes.Repeat([]byte{5}, NonceSize)) {
					t.Errorf("exec'd %q %q after the probe %x", f.execPath, f.execArgv, f.probed)
				}
			} else if f.execPath != "" {
				t.Errorf("exec'd %q", f.execPath)
			}
		})
	}
}

// TestRealLaunch: what the launcher does to the machine that a test without root can do.
func TestRealLaunch(t *testing.T) {
	_, err := realLaunch{socket: filepath.Join(t.TempDir(), "none.sock")}.dial()
	errtest.Route(t, err, "realLaunch.dial.MacLauncherNoHelper")
	err = realLaunch{}.exec("/nonexistent/app", []string{"app"})
	errtest.Route(t, err, "realLaunch.exec.MacLauncherExecFailed")
	if s := launcherStatus(err); s != StatusNotFound {
		t.Errorf("status %d", s)
	}
	err = realLaunch{}.exec(t.TempDir(), []string{"app"})
	if s := launcherStatus(err); s != StatusNotExecutable {
		t.Errorf("status of a folder %d (%v)", s, err)
	}
	if s := launcherStatus(errors.New("Other", "x")); s != StatusTubeFailed {
		t.Errorf("status %d", s)
	}
	// This test does not run setgid.
	if IsLauncher() {
		t.Error("IsLauncher")
	}
	if err := (realLaunch{}).setGroup(); err != nil {
		t.Errorf("setGroup to the group it has: %v", err)
	}
}

// TestCheckApplicationOnMacOS: D40.
func TestCheckApplicationOnMacOS(t *testing.T) {
	for _, p := range []string{"/sbin/ping", "/sbin/ping6", "/usr/sbin/traceroute", "traceroute6", "/opt/homebrew/bin/mtr"} {
		errtest.Route(t, CheckApplication(p), "CheckApplication.MacNoICMP")
	}
	for _, p := range []string{"/usr/bin/curl", "/bin/pingu", "/Applications/Firefox.app/Contents/MacOS/firefox"} {
		if err := CheckApplication(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
}
