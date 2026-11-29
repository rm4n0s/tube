// SPDX-License-Identifier: GPL-2.0-only

//go:build darwin && tube_mac_root

// The root tests of a run on macOS (docs/SPEC.md §19.13, step 8.5): scripts/mac-root.sh builds
// them as the user and runs them with sudo. They install a helper of their own (label
// io.github.rm4n0s.tube.test, groups _tubetest1 and _tubetest2, anchors com.apple/tubetest.<n>,
// a socket and files under /private/tmp), play the VPN on the utun device with a tunnel in
// memory, as §16.2 does on Linux, and remove all of it at the end, also when they fail. The
// application is this test binary in a mode of its own; it sends only to the tunnel's network
// and to listeners of the test on 127.0.0.1.

package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/rm4n0s/tube/internal/core/dnstest"
	"github.com/rm4n0s/tube/internal/core/errtest"
	"github.com/rm4n0s/tube/internal/core/helper"
	"github.com/rm4n0s/tube/internal/core/helperwire"
	"github.com/rm4n0s/tube/internal/core/packettest"
	"github.com/rm4n0s/tube/internal/core/sandbox"
	"github.com/rm4n0s/tube/internal/core/session"
	"github.com/rm4n0s/tube/internal/core/socks"
	"github.com/rm4n0s/tube/internal/core/storage"
	"github.com/rm4n0s/tube/internal/core/storage/storagetest"
	"github.com/rm4n0s/tube/internal/core/vpn"
	"github.com/rm4n0s/tube/internal/core/vpn/vpntest"
	"golang.org/x/sys/unix"
)

// rootTestVersion is the version of the test helper and of the Tube that the tests run.
const rootTestVersion = "0.0.0-root-test"

// The environment of the modes of the test binary.
const (
	// rootAppVar makes the binary the application, in a mode: net, names, loop, stubborn-loop
	// or mark.
	rootAppVar = "TUBE_ROOT_APP"
	// rootTubeVar makes the binary a Tube that runs a session with the stubborn-loop
	// application and its temporary folders under the variable's value.
	rootTubeVar = "TUBE_ROOT_TUBE"
	// rootUDPVar and rootTCPVar are the ports of the test's listeners on 127.0.0.1.
	rootUDPVar = "TUBE_ROOT_UDP"
	rootTCPVar = "TUBE_ROOT_TCP"
	// rootFileVar is the file where the application writes its process id (loop) or that it
	// makes (mark).
	rootFileVar = "TUBE_ROOT_FILE"
	// rootEgidVar is a group that the loop application tries to make its effective group; it
	// writes "refused" or "allowed" into the file with ".egid" after its name.
	rootEgidVar = "TUBE_ROOT_EGID"
	// rootVMVar is what the vm application reaches (mac_vm_test.go): the HTTP server of the
	// VM at the server's tunnel address, at the VM's own address, and by a name that the DNS
	// server of the tunnel knows, as "<address:port> <address:port> <name:port>".
	rootVMVar = "TUBE_ROOT_VM"
)

// The tunnel of the tests, and the peer in its network that answers.
var (
	rootNetwork = vpn.Network{Addrs: []netip.Prefix{netip.MustParsePrefix("10.200.0.2/24")}, MTU: 1400}
	tunnelAddr  = netip.MustParseAddr("10.200.0.2")
	peerUDP     = netip.MustParseAddrPort("10.200.0.1:7")
	peerTCP     = netip.MustParseAddrPort("10.200.0.1:80")
	// peerDNS is the DNS server of the tunnel of the names test, and peerName the name that
	// it knows: the peer's address.
	peerDNS  = netip.MustParseAddrPort("10.200.0.1:53")
	peerName = "tube-root-test.example"
)

// TestMain: launchd starts the test binary as the test helper, the slots' launchers are copies
// of it, and it is the application and a Tube of the tests.
func TestMain(m *testing.M) {
	switch {
	case helper.IsHelper(os.Args):
		os.Exit(helper.Run(context.Background(), os.Args[1:], rootTestVersion, os.Stderr))
	case sandbox.IsLauncher():
		os.Exit(sandbox.LauncherMain())
	case len(os.Args) > 0 && os.Args[0] == socks.Argv0:
		os.Exit(socks.Main())
	case os.Getenv(rootAppVar) != "":
		os.Exit(rootApp(os.Getenv(rootAppVar)))
	case os.Getenv(rootTubeVar) != "":
		os.Exit(rootTube(os.Getenv(rootTubeVar)))
	}
	os.Exit(m.Run())
}

// rootApp is the application of the tests:
//   - net sends a UDP datagram to the peer and reads its echo, and connects to the peer over
//     TCP, and says so on standard output;
//   - loop tries the group of rootEgidVar as its effective group when there is one, writes its
//     process id into the file, then sends a UDP datagram to the peer and to
//     the test's UDP listener and connects to its TCP listener, every 100 ms, until it is
//     ended; stubborn-loop does the same and ignores SIGTERM;
//   - names writes the port of ALL_PROXY into the file, asks tube-socks for a connection to
//     peerName port 80, says its reply on standard output, and waits until it is ended;
//   - mark makes the file;
//   - vm asks the three HTTP servers of rootVMVar, the last through ALL_PROXY, and says what
//     each answered ("tunnel: ", "direct: ", "name: ") on standard output.
func rootApp(mode string) int {
	say := func(s string) { _, _ = os.Stdout.WriteString(s + "\n") }
	fail := func(s string, err error) int {
		_, _ = os.Stderr.WriteString("app: " + s + ": " + err.Error() + "\n")
		return 1
	}
	switch mode {
	case "net":
		u, err := net.Dial("udp4", peerUDP.String())
		if err != nil {
			return fail("udp", err)
		}
		if _, err := u.Write([]byte("hello")); err != nil {
			return fail("udp write", err)
		}
		if err := u.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return fail("udp deadline", err)
		}
		buf := make([]byte, 64)
		n, err := u.Read(buf)
		if err != nil {
			return fail("udp read", err)
		}
		say("udp: " + string(buf[:n]))
		c, err := net.DialTimeout("tcp4", peerTCP.String(), 5*time.Second)
		if err != nil {
			return fail("tcp", err)
		}
		say("tcp: connected")
		// A reset ends the connection at once: the peer of the test has no more to it.
		_ = c.(*net.TCPConn).SetLinger(0)
		_ = c.Close()
		return 0
	case "loop", "stubborn-loop":
		if mode == "stubborn-loop" {
			signal.Ignore(syscall.SIGTERM)
		}
		if g := os.Getenv(rootEgidVar); g != "" {
			gid, err := strconv.Atoi(g)
			if err != nil {
				return fail("egid", err)
			}
			result := "refused"
			if unix.Setegid(gid) == nil {
				result = "allowed"
			}
			if err := os.WriteFile(os.Getenv(rootFileVar)+".egid", []byte(result), 0o600); err != nil {
				return fail("egid", err)
			}
		}
		if err := os.WriteFile(os.Getenv(rootFileVar), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
			return fail("pid", err)
		}
		for {
			for _, to := range []string{peerUDP.String(), "127.0.0.1:" + os.Getenv(rootUDPVar)} {
				// What pf drops fails or vanishes; either is what the test wants.
				if u, err := net.Dial("udp4", to); err == nil {
					_, _ = u.Write([]byte("tick"))
					_ = u.Close()
				}
			}
			if c, err := net.DialTimeout("tcp4", "127.0.0.1:"+os.Getenv(rootTCPVar), 50*time.Millisecond); err == nil {
				_ = c.Close()
			}
			time.Sleep(100 * time.Millisecond)
		}
	case "names":
		port, ok := strings.CutPrefix(os.Getenv("ALL_PROXY"), "socks5h://127.0.0.1:")
		if !ok {
			return fail("ALL_PROXY", syscall.EINVAL)
		}
		if err := os.WriteFile(os.Getenv(rootFileVar), []byte(port), 0o600); err != nil {
			return fail("port", err)
		}
		c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, 5*time.Second)
		if err != nil {
			return fail("tube-socks", err)
		}
		_ = c.SetDeadline(time.Now().Add(10 * time.Second))
		req := append([]byte{5, 1, 0, 5, 1, 0, 3, byte(len(peerName))}, peerName...)
		req = append(req, byte(peerTCP.Port()>>8), byte(peerTCP.Port()))
		if _, err := c.Write(req); err != nil {
			return fail("socks write", err)
		}
		reply := make([]byte, 12)
		if _, err := io.ReadFull(c, reply); err != nil {
			return fail("socks read", err)
		}
		say("socks: " + strconv.Itoa(int(reply[3])))
		_ = c.(*net.TCPConn).SetLinger(0)
		_ = c.Close()
		time.Sleep(time.Hour)
		return 0
	case "mark":
		if err := os.WriteFile(os.Getenv(rootFileVar), nil, 0o600); err != nil {
			return fail("mark", err)
		}
		return 0
	case "vm":
		to := strings.Fields(os.Getenv(rootVMVar))
		if len(to) != 3 {
			return fail(rootVMVar, syscall.EINVAL)
		}
		for i, what := range []string{"tunnel", "direct", "name"} {
			body, err := httpGet(to[i], i == 2)
			if err != nil {
				body = "failed: " + err.Error()
			}
			say(what + ": " + body)
		}
		return 0
	}
	return 2
}

// httpGet asks the HTTP server at hostport for "/" and returns the body of its answer: over a
// connection of its own, or, with viaProxy, through the SOCKS5 proxy of ALL_PROXY, which is
// given hostport as it is (a name is looked up by the proxy).
func httpGet(hostport string, viaProxy bool) (string, error) {
	dial := hostport
	if viaProxy {
		port, ok := strings.CutPrefix(os.Getenv("ALL_PROXY"), "socks5h://127.0.0.1:")
		if !ok {
			return "", syscall.EINVAL
		}
		dial = "127.0.0.1:" + port
	}
	c, err := net.DialTimeout("tcp4", dial, 10*time.Second)
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close() }()
	if err := c.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		return "", err
	}
	if viaProxy {
		host, portText, err := net.SplitHostPort(hostport)
		if err != nil {
			return "", err
		}
		port, err := strconv.Atoi(portText)
		if err != nil {
			return "", err
		}
		req := append([]byte{5, 1, 0, 5, 1, 0, 3, byte(len(host))}, host...)
		req = append(req, byte(port>>8), byte(port))
		if _, err := c.Write(req); err != nil {
			return "", err
		}
		// The method's answer (2 bytes) and the reply with an IPv4 address (10 bytes).
		reply := make([]byte, 12)
		if _, err := io.ReadFull(c, reply); err != nil {
			return "", err
		}
		if reply[3] != 0 {
			return "the proxy's reply " + strconv.Itoa(int(reply[3])), nil
		}
	}
	if _, err := io.WriteString(c, "GET / HTTP/1.0\r\nHost: "+hostport+"\r\n\r\n"); err != nil {
		return "", err
	}
	b, err := io.ReadAll(c)
	if err != nil {
		return "", err
	}
	_, body, ok := strings.Cut(string(b), "\r\n\r\n")
	if !ok {
		return "", syscall.EPROTO
	}
	return body, nil
}

// rootTube is a Tube that runs the stubborn-loop application on a tunnel in memory until it is
// killed; it writes "running" once the application runs.
func rootTube(dir string) int {
	exe, err := os.Executable()
	if err != nil {
		return 1
	}
	tun := vpntest.NewTunnel(rootNetwork)
	tun.OnWrite(newPeer().answer)
	s, err := session.Start(context.Background(), session.Options{
		Tunnel: tun, Dirs: storage.Dirs{Config: dir, State: dir, TempBase: dir}, Path: exe, Argv: []string{"app"},
		ProfileName: "root", ExtraEnv: []string{rootAppVar + "=stubborn-loop"}, Sandbox: sandbox.Options{Version: rootTestVersion},
	})
	if err != nil {
		_, _ = os.Stderr.WriteString("tube: " + err.Error() + "\n")
		return 1
	}
	_, _ = os.Stdout.WriteString("running\n")
	status, _ := s.Wait()
	return status
}

// peer plays the other end of the tunnel: it echoes UDP to peerUDP, answers a SYN to peerTCP
// and a query for peerName to peerDNS, and keeps what it saw.
type peer struct {
	mu      sync.Mutex
	udp     int
	syns    int
	names   []string
	foreign []string
}

func newPeer() *peer { return &peer{} }

// answer is the tunnel's OnWrite.
func (p *peer) answer(packet []byte) [][]byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	if src := packettest.Src(packet); src != tunnelAddr {
		p.foreign = append(p.foreign, src.String())
	}
	if src, dst, payload, ok := packettest.ParseUDP4(packet); ok && dst == peerUDP {
		p.udp++
		return [][]byte{swapUDP(packet)}
	} else if ok && dst == peerDNS {
		name, _, _, _ := dnstest.Question(payload)
		p.names = append(p.names, name)
		if answer := dnstest.Answer(payload, peerTCP.Addr(), name == peerName); answer != nil {
			return [][]byte{packettest.UDP4(dst, src, answer)}
		}
		return nil
	}
	if packettest.Dst(packet) == peerTCP.Addr() {
		if synack := packettest.SYNACK4(packet, 1360); synack != nil {
			p.syns++
			return [][]byte{synack}
		}
	}
	return nil
}

// counts are what the peer saw.
func (p *peer) counts() (udp, syns int, foreign []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.udp, p.syns, append([]string(nil), p.foreign...)
}

// swapUDP is the echo of an IPv4 UDP datagram: the addresses and the ports swapped, which
// leaves both checksums right.
func swapUDP(packet []byte) []byte {
	b := bytes.Clone(packet)
	copy(b[12:16], packet[16:20])
	copy(b[16:20], packet[12:16])
	h := int(b[0]&0x0f) * 4
	copy(b[h:h+2], packet[h+2:h+4])
	copy(b[h+2:h+4], packet[h:h+2])
	return b
}

// rootPaths are the Paths of the test helper, under dir (as the helper's own root tests).
func rootPaths(dir string) helper.Paths {
	return helper.Paths{
		Label:        "io.github.rm4n0s.tube.test",
		Dir:          filepath.Join(dir, "bin"),
		ConfigFile:   filepath.Join(dir, "etc", "helper.json"),
		Plist:        filepath.Join(dir, "io.github.rm4n0s.tube.test.plist"),
		Socket:       helperwire.Socket,
		Log:          filepath.Join(dir, "log", "helper.log"),
		GroupPrefix:  "_tubetest",
		AnchorPrefix: "com.apple/tubetest.",
		Slots:        2,
		FirstGID:     470,
		PfConf:       "/etc/pf.conf",
	}
}

// runProgram runs a program and returns what it wrote, and whether it succeeded.
func runProgram(name string, args ...string) (string, bool) {
	b, err := exec.Command(name, args...).CombinedOutput()
	return strings.TrimSpace(string(b)), err == nil
}

// anchorRules are the rules of an anchor as pfctl writes them, without the notes about ALTQ.
func anchorRules(t *testing.T, anchor string) []string {
	t.Helper()
	b, err := exec.Command("/sbin/pfctl", "-a", anchor, "-s", "rules").Output()
	if err != nil {
		t.Fatalf("pfctl -a %s -s rules: %v", anchor, err)
	}
	var rules []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.Contains(l, "ALTQ") {
			rules = append(rules, l)
		}
	}
	return rules
}

// installRoot installs the test helper and removes all of it at the end of the test.
func installRoot(t *testing.T) helper.Paths {
	t.Helper()
	ctx := context.Background()
	dir, err := os.MkdirTemp("/private/tmp", "tt")
	if err != nil {
		t.Fatal(err)
	}
	// A Tube of the user starts the launchers in it, as in /Library/PrivilegedHelperTools.
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := rootPaths(dir)
	t.Cleanup(func() {
		waitFree(t, p)
		if err := helper.Uninstall(ctx, p, func(s string) { t.Log("uninstall: " + s) }); err != nil {
			t.Errorf("Uninstall: %v", err)
		}
		if log, err := os.ReadFile(p.Log); err == nil {
			t.Logf("the test helper's log:\n%s", log)
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
		if _, ok := runProgram("/bin/launchctl", "print", "system/"+p.Label); ok {
			t.Error("launchd still has the test helper")
		}
		for n := 1; n <= p.Slots; n++ {
			if o, ok := runProgram("/usr/bin/dscl", ".", "-read", "/Groups/_tubetest"+strconv.Itoa(n)); ok {
				t.Errorf("the group _tubetest%d is left: %s", n, o)
			}
			if r := anchorRules(t, p.AnchorPrefix+strconv.Itoa(n)); len(r) > 0 {
				t.Errorf("the anchor of slot %d has rules: %v", n, r)
			}
		}
	})
	if err := helper.Install(ctx, p, rootTestVersion, func(s string) { t.Log("install: " + s) }); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return p
}

// waitFree waits until the helper has no slot in use: a run that ended keeps its slot until
// no process of its group is left.
func waitFree(t *testing.T, p helper.Paths) {
	t.Helper()
	waitFor(t, 15*time.Second, "the slots are free", func() bool {
		st, err := helper.Status(context.Background(), p.Socket)
		return err != nil || len(st.Uses) == 0
	})
}

// usedSlot is the one slot in use, its anchor and its group's id.
func usedSlot(t *testing.T, p helper.Paths) (anchor string, gid int) {
	t.Helper()
	st, err := helper.Status(context.Background(), p.Socket)
	if err != nil || len(st.Uses) != 1 {
		t.Fatalf("status %+v, %v", st, err)
	}
	n := strconv.Itoa(st.Uses[0].Slot)
	o, ok := runProgram("/usr/bin/dscl", ".", "-read", "/Groups/"+p.GroupPrefix+n, "PrimaryGroupID")
	f := strings.Fields(o)
	if !ok || len(f) == 0 {
		t.Fatalf("the group of slot %s: %s", n, o)
	}
	gid, err = strconv.Atoi(f[len(f)-1])
	if err != nil {
		t.Fatal(err)
	}
	return p.AnchorPrefix + n, gid
}

// waitFor waits until ok, or fails the test after the time.
func waitFor(t *testing.T, limit time.Duration, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("never: %s", what)
}

// loopback is a UDP and a TCP listener of the test on 127.0.0.1, which must hear nothing from
// the application.
type loopback struct {
	udp *net.UDPConn
	tcp *net.TCPListener

	mu    sync.Mutex
	heard []string
}

// listenLoopback starts the listeners; they are closed at the end of the test.
func listenLoopback(t *testing.T) *loopback {
	t.Helper()
	u, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	lb := &loopback{udp: u, tcp: l}
	done := make(chan struct{}, 2)
	go func() {
		defer func() { done <- struct{}{} }()
		buf := make([]byte, 64)
		for {
			n, from, err := u.ReadFromUDP(buf)
			if err != nil {
				return
			}
			lb.hear("udp " + string(buf[:n]) + " from " + from.String())
		}
	}()
	go func() {
		defer func() { done <- struct{}{} }()
		for {
			c, err := l.AcceptTCP()
			if err != nil {
				return
			}
			lb.hear("tcp from " + c.RemoteAddr().String())
			_ = c.Close()
		}
	}()
	t.Cleanup(func() {
		_ = u.Close()
		_ = l.Close()
		<-done
		<-done
	})
	return lb
}

func (lb *loopback) hear(s string) {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.heard = append(lb.heard, s)
}

// env is the environment that tells the application the listeners' ports and its file.
func (lb *loopback) env(file string) []string {
	return []string{
		rootUDPVar + "=" + strconv.Itoa(lb.udp.LocalAddr().(*net.UDPAddr).Port),
		rootTCPVar + "=" + strconv.Itoa(lb.tcp.Addr().(*net.TCPAddr).Port),
		rootFileVar + "=" + file,
	}
}

// heardNothing fails the test when a listener heard something.
func (lb *loopback) heardNothing(t *testing.T) {
	t.Helper()
	lb.mu.Lock()
	defer lb.mu.Unlock()
	if len(lb.heard) > 0 {
		t.Errorf("the application reached 127.0.0.1: %q", lb.heard)
	}
}

// readPID waits for the process id that the loop application writes.
func readPID(t *testing.T, file string) int {
	t.Helper()
	var pid int
	waitFor(t, 10*time.Second, "the application's process id", func() bool {
		b, err := os.ReadFile(file)
		if err != nil {
			return false
		}
		pid, err = strconv.Atoi(string(b))
		return err == nil
	})
	return pid
}

// alive says whether the process lives.
func alive(pid int) bool {
	return unix.Kill(pid, 0) == nil
}

// startSession starts a session of the application in the mode, on a tunnel with the peer.
func startSession(t *testing.T, mode string, extra []string, out *os.File) (*session.Session, *vpntest.Tunnel, *peer) {
	t.Helper()
	return startSessionOn(t, rootNetwork, mode, extra, out)
}

// startSessionOn is startSession on the tunnel's network n.
func startSessionOn(t *testing.T, n vpn.Network, mode string, extra []string, out *os.File) (*session.Session, *vpntest.Tunnel, *peer) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	tun := vpntest.NewTunnel(n)
	p := newPeer()
	tun.OnWrite(p.answer)
	s, err := session.Start(context.Background(), session.Options{
		Tunnel: tun, Dirs: storagetest.Isolate(t), Path: exe, Argv: []string{"app"}, ProfileName: "root",
		ExtraEnv: append([]string{rootAppVar + "=" + mode}, extra...),
		Sandbox:  sandbox.Options{Version: rootTestVersion, Stdout: out, Stderr: out},
	})
	if err != nil {
		t.Fatalf("session.Start: %v", err)
	}
	return s, tun, p
}

// outFile is a file for the application's output; read gives what it holds.
func outFile(t *testing.T) (*os.File, func() string) {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f, func() string {
		b, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
}

// TestARunOnMacOSAsRoot installs the test helper once and runs Tube's sessions on it.
func TestARunOnMacOSAsRoot(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("a root test: run scripts/mac-root.sh")
	}
	p := installRoot(t)
	ctx := context.Background()

	// The application's UDP and TCP go through the tunnel and are answered, with the tunnel's
	// address on every packet in the pump; it reaches nothing on 127.0.0.1.
	t.Run("through the tunnel", func(t *testing.T) {
		defer waitFree(t, p)
		out, read := outFile(t)
		s, _, peer := startSession(t, "net", nil, out)
		status, err := s.Wait()
		if err != nil || status != 0 {
			t.Fatalf("Wait: %d, %v; the application wrote:\n%s", status, err, read())
		}
		if got := read(); !strings.Contains(got, "udp: hello\n") || !strings.Contains(got, "tcp: connected\n") {
			t.Errorf("the application wrote:\n%s", got)
		}
		udp, syns, foreign := peer.counts()
		if udp != 1 || syns != 1 || len(foreign) > 0 {
			t.Errorf("the peer saw %d datagrams, %d SYNs, and packets from %v", udp, syns, foreign)
		}
	})

	// A name that the application gives tube-socks is looked up at the tunnel's DNS server,
	// through the tunnel, and the connection to its address goes through the tunnel too
	// (§19.9). Nobody outside the slot's group reaches tube-socks' port.
	t.Run("names through tube-socks", func(t *testing.T) {
		defer waitFree(t, p)
		portFile := filepath.Join(t.TempDir(), "port")
		out, read := outFile(t)
		n := rootNetwork
		n.DNSServers = []netip.Addr{peerDNS.Addr()}
		s, _, peer := startSessionOn(t, n, "names", []string{rootFileVar + "=" + portFile}, out)
		waitFor(t, 15*time.Second, "the application's reply from tube-socks", func() bool { return strings.Contains(read(), "socks: ") })
		if got := read(); !strings.Contains(got, "socks: 0\n") {
			t.Errorf("the application wrote:\n%s", got)
		}
		peer.mu.Lock()
		names, syns, foreign := slices.Clone(peer.names), peer.syns, slices.Clone(peer.foreign)
		peer.mu.Unlock()
		if !slices.Contains(names, peerName) || syns != 1 || len(foreign) > 0 {
			t.Errorf("the peer was asked %q, saw %d SYNs, and packets from %v", names, syns, foreign)
		}
		port, err := os.ReadFile(portFile)
		if err != nil {
			t.Fatal(err)
		}
		// The test is root, outside the group: pf drops what it sends to the port.
		if c, err := net.DialTimeout("tcp4", "127.0.0.1:"+string(port), time.Second); err == nil {
			_ = c.Close()
			t.Error("a process outside the slot's group reached tube-socks")
		}
		s.Signal(syscall.SIGTERM)
		if status, err := s.Wait(); err != nil || status != 128+int(syscall.SIGTERM) {
			t.Errorf("Wait: %d, %v; the application wrote:\n%s", status, err, read())
		}
	})

	// Before configure the group has no network at all, and the launcher's probe is not seen:
	// the application is never started.
	t.Run("nothing before configure", func(t *testing.T) {
		defer waitFree(t, p)
		lb := listenLoopback(t)
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		mark := filepath.Join(t.TempDir(), "ran")
		sb, err := sandbox.Start(ctx, sandbox.Options{Version: rootTestVersion, Path: exe, Argv: []string{"app"},
			Env: append(os.Environ(), append([]string{rootAppVar + "=mark"}, lb.env(mark)...)...)})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = sb.Close() }()
		anchor, gid := usedSlot(t, p)
		if rules := anchorRules(t, anchor); len(rules) != 2 || !strings.HasPrefix(rules[0], "block drop out quick proto tcp all group = "+strconv.Itoa(gid)) {
			t.Errorf("the rules before configure: %q", rules)
		}
		// A process of the slot's group, as the launcher makes them, sends for two seconds.
		pidFile := filepath.Join(t.TempDir(), "pid")
		loop := exec.Command(exe)
		loop.Env = append(os.Environ(), append([]string{rootAppVar + "=loop"}, lb.env(pidFile)...)...)
		loop.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 0, Gid: uint32(gid)}}
		if err := loop.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = loop.Process.Kill(); _ = loop.Wait() }()
		readPID(t, pidFile)
		time.Sleep(2 * time.Second)
		lb.heardNothing(t)
		// tube-socks' launcher comes first (§19.9), and its probe is not seen either.
		meta := errtest.Route(t, sb.Run(ctx), "Sandbox.Run->Sandbox.startSocks->Sandbox.launch.MacProbeNotSeen")
		if meta["reason"] != "no probe within 3s" {
			t.Errorf("metadata %v", meta)
		}
		if _, err := os.Stat(mark); err == nil {
			t.Error("the application ran")
		}
	})

	// After the tunnel ended the application runs on with no network: nothing reaches the
	// tunnel or 127.0.0.1, and the rules of the configured run stay (§19.10).
	t.Run("nothing after the tunnel ended", func(t *testing.T) {
		defer waitFree(t, p)
		lb := listenLoopback(t)
		pidFile := filepath.Join(t.TempDir(), "pid")
		out, read := outFile(t)
		s, tun, peer := startSession(t, "loop", lb.env(pidFile), out)
		pid := readPID(t, pidFile)
		waitFor(t, 10*time.Second, "the peer hears the application", func() bool { udp, _, _ := peer.counts(); return udp >= 3 })
		anchor, _ := usedSlot(t, p)
		tun.Fail(net.ErrClosed)
		time.Sleep(500 * time.Millisecond)
		before, _, _ := peer.counts()
		time.Sleep(2 * time.Second)
		after, _, foreign := peer.counts()
		if after != before || len(foreign) > 0 {
			t.Errorf("after the tunnel ended the peer saw %d more datagrams, and packets from %v", after-before, foreign)
		}
		if !alive(pid) {
			t.Error("the application was ended with the tunnel")
		}
		if rules := strings.Join(anchorRules(t, anchor), "\n"); !strings.Contains(rules, "route-to") {
			t.Errorf("the rules after the tunnel ended:\n%s", rules)
		}
		lb.heardNothing(t)
		s.Signal(syscall.SIGTERM)
		if status, err := s.Wait(); err != nil || status != 128+int(syscall.SIGTERM) {
			t.Errorf("Wait: %d, %v; the application wrote:\n%s", status, err, read())
		}
	})

	// Tube killed: the helper makes the slot's rules those of a run that is over, so the
	// application's packets are dropped, and stops it (SIGTERM, then SIGKILL, §19.10). This
	// Tube is the user who ran sudo, as a real one is, so its application is too: it cannot
	// take the user's own group as its effective group (§19.12).
	t.Run("Tube killed", func(t *testing.T) {
		defer waitFree(t, p)
		lb := listenLoopback(t)
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		// Not t.TempDir: its parent is root's with mode 0700, which the user cannot enter.
		dir, err := os.MkdirTemp("/private/tmp", "tube-root-killed-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.RemoveAll(dir); err != nil {
				t.Error(err)
			}
		})
		pidFile := filepath.Join(dir, "pid")
		tube := exec.Command(exe)
		tube.Env = append(os.Environ(), append([]string{rootTubeVar + "=" + dir}, lb.env(pidFile)...)...)
		uid, uerr := strconv.Atoi(os.Getenv("SUDO_UID"))
		gid, gerr := strconv.Atoi(os.Getenv("SUDO_GID"))
		asUser := uerr == nil && gerr == nil && uid != 0
		if asUser {
			if err := os.Chown(dir, uid, gid); err != nil {
				t.Fatal(err)
			}
			tube.Env = append(tube.Env, rootEgidVar+"="+strconv.Itoa(gid))
			tube.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}}
		} else {
			t.Log("no SUDO_UID: this Tube runs as root")
		}
		// A file, not a buffer: the application inherits it, and with a buffer Wait would wait
		// until the application closed it too.
		stderr, err := os.Create(filepath.Join(dir, "stderr"))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = stderr.Close() }()
		tube.Stderr = stderr
		stdout, err := tube.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := tube.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tube.Process.Kill(); _ = tube.Wait() }()
		if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "running\n" {
			b, _ := os.ReadFile(stderr.Name())
			t.Fatalf("the Tube of the test: %q, %v; %s", line, err, b)
		}
		pid := readPID(t, pidFile)
		anchor, slotGID := usedSlot(t, p)
		if asUser {
			if b, err := os.ReadFile(pidFile + ".egid"); err != nil || string(b) != "refused" {
				t.Errorf("setegid to the user's group: %q, %v", b, err)
			}
		}
		if err := tube.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		_ = tube.Wait()
		waitFor(t, 5*time.Second, "the rules of a run that is over", func() bool {
			r := anchorRules(t, anchor)
			return len(r) == 2 && strings.HasPrefix(r[1], "block drop out quick proto udp all group = "+strconv.Itoa(slotGID))
		})
		if !alive(pid) {
			t.Error("the stubborn application ended at once")
		}
		time.Sleep(time.Second)
		waitFor(t, 15*time.Second, "the application is stopped", func() bool { return !alive(pid) })
		lb.heardNothing(t)
	})

	// The slot's anchor flushed while the application runs: the helper kills it and Tube ends
	// with MacRulesGone.
	t.Run("anchor flushed", func(t *testing.T) {
		defer waitFree(t, p)
		lb := listenLoopback(t)
		pidFile := filepath.Join(t.TempDir(), "pid")
		out, read := outFile(t)
		s, _, peer := startSession(t, "loop", lb.env(pidFile), out)
		pid := readPID(t, pidFile)
		waitFor(t, 10*time.Second, "the peer hears the application", func() bool { udp, _, _ := peer.counts(); return udp >= 3 })
		anchor, _ := usedSlot(t, p)
		if o, ok := runProgram("/sbin/pfctl", "-a", anchor, "-F", "rules"); !ok {
			t.Fatalf("flushing %s: %s", anchor, o)
		}
		status, err := s.Wait()
		if status != 125 {
			t.Errorf("status %d; the application wrote:\n%s", status, read())
		}
		if meta := errtest.Route(t, err, "Session.waitApp->Sandbox.Wait.MacRulesGone"); meta["reason"] == "" {
			t.Errorf("metadata %v", meta)
		}
		if alive(pid) {
			t.Error("the application lives")
		}
	})

	// The slot's anchor flushed after configure and before the start: the probe is not seen
	// and the application never runs. Without the rules the probe, 16 bytes to TEST-NET-1
	// (192.0.2.1, §19.8), takes the machine's route. The watchdog loads the rules again within
	// a second; when it did so before the probe went out, the probe is seen and the
	// application runs, which is right, and the test tries again.
	t.Run("anchor flushed before the start", func(t *testing.T) {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		for try := 1; ; try++ {
			mark := filepath.Join(t.TempDir(), "ran")
			sb, err := sandbox.Start(ctx, sandbox.Options{Version: rootTestVersion, Path: exe, Argv: []string{"app"},
				Env: append(os.Environ(), rootAppVar+"=mark", rootFileVar+"="+mark)})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := sb.Configure(ctx, rootNetwork, nil); err != nil {
				t.Fatal(err)
			}
			anchor, _ := usedSlot(t, p)
			if o, ok := runProgram("/sbin/pfctl", "-a", anchor, "-F", "rules"); !ok {
				t.Fatalf("flushing %s: %s", anchor, o)
			}
			err = sb.Run(ctx)
			if err == nil && try < 3 {
				t.Logf("try %d: the watchdog loaded the rules again before the probe", try)
				_, _ = sb.Wait()
				_ = sb.Close()
				waitFree(t, p)
				continue
			}
			meta := errtest.Route(t, err, "Sandbox.launch.MacProbeNotSeen")
			t.Logf("the probe was not seen: %v", meta)
			if _, err := os.Stat(mark); err == nil {
				t.Error("the application ran")
			}
			if err := sb.Close(); err != nil {
				t.Error(err)
			}
			waitFree(t, p)
			return
		}
	})
}
