// SPDX-License-Identifier: GPL-2.0-only

//go:build darwin && tube_mac_root

// The root tests of the helper (docs/SPEC.md §19.13): scripts/mac-root.sh builds them as the
// user and runs them with sudo. They install a helper of their own (label
// io.github.rm4n0s.tube.test, groups _tubetest1 and _tubetest2, anchors com.apple/tubetest.<n>,
// a socket and files under /private/tmp) and remove all of it at the end, also when they fail.

package helper

import (
	"context"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rm4n0s/tube/internal/core/helperwire"
	"golang.org/x/sys/unix"
)

// TestMain: launchd starts the test binary as the test helper.
func TestMain(m *testing.M) {
	if IsHelper(os.Args) {
		os.Exit(Run(context.Background(), os.Args[1:], testVersion, os.Stderr))
	}
	os.Exit(m.Run())
}

// needRootForTest skips a test unless it runs as root.
func needRootForTest(t *testing.T) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("a root test: run scripts/mac-root.sh")
	}
}

// testPaths are the Paths of the test helper, under dir.
func testPaths(dir string) Paths {
	return Paths{
		Label:        "io.github.rm4n0s.tube.test",
		Dir:          filepath.Join(dir, "bin"),
		ConfigFile:   filepath.Join(dir, "etc", "helper.json"),
		Plist:        filepath.Join(dir, "io.github.rm4n0s.tube.test.plist"),
		Socket:       filepath.Join(dir, "s.sock"),
		Log:          filepath.Join(dir, "log", "helper.log"),
		GroupPrefix:  "_tubetest",
		AnchorPrefix: "com.apple/tubetest.",
		Slots:        2,
		FirstGID:     470,
		PfConf:       "/etc/pf.conf",
	}
}

// out runs a program and returns what it wrote, and whether it succeeded.
func out(t *testing.T, name string, args ...string) (string, bool) {
	t.Helper()
	b, err := exec.Command(name, args...).CombinedOutput()
	return strings.TrimSpace(string(b)), err == nil
}

// pfStatus is pf's status line.
func pfStatus(t *testing.T) string {
	t.Helper()
	o, ok := out(t, "/sbin/pfctl", "-s", "info")
	if !ok {
		t.Fatalf("pfctl -s info: %s", o)
	}
	for _, l := range strings.Split(o, "\n") {
		if strings.HasPrefix(l, "Status:") {
			return strings.Fields(l)[1]
		}
	}
	t.Fatalf("no status in %s", o)
	return ""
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

// install installs the test helper and removes all of it at the end of the test.
func install(t *testing.T) (Paths, []SlotConfig) {
	t.Helper()
	ctx := context.Background()
	p := removedAtTheEnd(t)
	if err := Install(ctx, p, testVersion, func(s string) { t.Log("install: " + s) }); err != nil {
		t.Fatalf("Install: %v", err)
	}
	cfg, err := readConfig(p.ConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	return p, cfg.Slots
}

// removedAtTheEnd returns the Paths of a test helper in a new folder, and removes everything of
// it at the end of the test: the helper, its groups, its files and the rules of its anchors.
func removedAtTheEnd(t *testing.T) Paths {
	t.Helper()
	ctx := context.Background()
	dir, err := os.MkdirTemp("/private/tmp", "tt")
	if err != nil {
		t.Fatal(err)
	}
	p := testPaths(dir)
	t.Cleanup(func() {
		// A run that the test just ended keeps its slot until the helper saw that no process
		// of its group is left (it looks every second), and Uninstall refuses a busy helper.
		for range 100 {
			if st, err := Status(ctx, p.Socket); err != nil || len(st.Uses) == 0 {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if err := Uninstall(ctx, p, func(s string) { t.Log("uninstall: " + s) }); err != nil {
			t.Errorf("Uninstall: %v", err)
		}
		if log, err := os.ReadFile(p.Log); err == nil {
			t.Logf("the test helper's log:\n%s", log)
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
		if loaded(ctx, p.Label) {
			t.Error("launchd still has the test helper")
		}
		for n := 1; n <= p.Slots; n++ {
			if o, ok := out(t, "/usr/bin/dscl", ".", "-read", "/Groups/_tubetest"+strconv.Itoa(n)); ok {
				t.Errorf("the group _tubetest%d is left: %s", n, o)
			}
			if r := anchorRules(t, p.AnchorPrefix+strconv.Itoa(n)); len(r) > 0 {
				t.Errorf("the anchor of slot %d has rules: %v", n, r)
			}
		}
	})
	return p
}

// TestInstallErrorsAsRoot: the plist cannot be written, and a file that root cannot remove.
func TestInstallErrorsAsRoot(t *testing.T) {
	needRootForTest(t)
	ctx := context.Background()
	t.Run("the plist cannot be written", func(t *testing.T) {
		p := removedAtTheEnd(t)
		p.Plist = filepath.Join(filepath.Dir(p.Dir), "missing", "test.plist")
		wantRoute(t, Install(ctx, p, testVersion, func(s string) { t.Log("install: " + s) }), "Install.HelperPlistWriteFailed")
	})
	t.Run("a file cannot be removed", func(t *testing.T) {
		p, _ := install(t)
		stuck := filepath.Join(p.Dir, "stuck")
		if err := os.WriteFile(stuck, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		// Not even root removes a file that is flagged immutable for its owner.
		if err := unix.Chflags(stuck, unix.UF_IMMUTABLE); err != nil {
			t.Fatal(err)
		}
		err := Uninstall(ctx, p, func(s string) { t.Log("uninstall: " + s) })
		if cerr := unix.Chflags(stuck, 0); cerr != nil {
			t.Fatal(cerr)
		}
		if e := wantRoute(t, err, "Uninstall.HelperRemoveFailed"); e.Metadata["path"] != p.Dir {
			t.Errorf("metadata %v", e.Metadata)
		}
	})
}

// rootConn is a connection to the test helper.
func rootConn(t *testing.T, p Paths) *net.UnixConn {
	t.Helper()
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: p.Socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// waitFor waits up to ten seconds until ok.
func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 100 {
		if ok() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("never: %s", what)
}

// TestTheInstalledHelper installs the test helper and runs a slot on it: the files, the groups
// and the launchers of the install; a device and its rules; the refusal of a launcher with
// another group and the admission of one with the slot's; the rules of a run that is over and
// the device gone after the connection closed; pf's token given back; and the removal.
func TestTheInstalledHelper(t *testing.T) {
	needRootForTest(t)
	statusBefore := pfStatus(t)
	t.Logf("pf is %s before the test", statusBefore)
	p, slots := install(t)
	ctx := context.Background()

	// The install.
	for _, s := range slots {
		st, err := os.Stat(s.Launcher)
		if err != nil {
			t.Fatal(err)
		}
		sys := st.Sys().(*syscall.Stat_t)
		if st.Mode()&os.ModeSetgid == 0 || st.Mode().Perm() != 0o555 || sys.Uid != 0 || sys.Gid != s.GID {
			t.Errorf("the launcher %s is %v, %d:%d", s.Launcher, st.Mode(), sys.Uid, sys.Gid)
		}
		if o, ok := out(t, "/usr/bin/dscl", ".", "-read", "/Groups/"+s.Group, "PrimaryGroupID"); !ok || !strings.HasSuffix(o, " "+strconv.FormatUint(uint64(s.GID), 10)) {
			t.Errorf("the group %s: %s", s.Group, o)
		}
	}
	if st, err := os.Stat(p.Socket); err != nil || st.Mode().Perm() != 0o666 {
		t.Errorf("the socket: %v, %v", st, err)
	}
	if st, err := os.Stat(p.Log); err != nil || st.Mode().Perm() != 0o644 {
		t.Errorf("the log: %v, %v", st, err)
	}
	for n := 1; n <= p.Slots; n++ {
		want := []string{"block drop out quick proto tcp all group = " + strconv.FormatUint(uint64(slots[n-1].GID), 10),
			"block drop out quick proto udp all group = " + strconv.FormatUint(uint64(slots[n-1].GID), 10)}
		if got := anchorRules(t, p.AnchorPrefix+strconv.Itoa(n)); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("slot %d starts with %q", n, got)
		}
	}
	st, err := Status(ctx, p.Socket)
	if err != nil || st.Version != testVersion || len(st.Uses) != 0 {
		t.Fatalf("status %+v, %v", st, err)
	}

	// A run.
	tube := rootConn(t, p)
	hello(t, tube)
	opened, fd := readOpened(t, tube)
	if opened.Slot != 1 || opened.GID != slots[0].GID || opened.Launcher != slots[0].Launcher {
		t.Errorf("opened %+v", opened)
	}
	if o, ok := out(t, "/sbin/ifconfig", opened.Device); !ok {
		t.Fatalf("the device %s: %s", opened.Device, o)
	}
	if pfStatus(t) != "Enabled" {
		t.Error("pf is not on during a run")
	}
	n := helperwire.Network{Addrs: []netip.Prefix{netip.MustParsePrefix("10.200.0.2/24"), netip.MustParsePrefix("fd00:7475:6265::2/64")}, MTU: 1400}
	configure(t, tube, n, 0)
	if o, _ := out(t, "/sbin/ifconfig", opened.Device); !strings.Contains(o, "inet 10.200.0.2") || !strings.Contains(o, "fd00:7475:6265::2") || !strings.Contains(o, "mtu 1400") {
		t.Errorf("the device after configure:\n%s", o)
	}
	rules := anchorRules(t, p.AnchorPrefix+"1")
	t.Logf("the rules of a connected run:\n%s", strings.Join(rules, "\n"))
	loaded, err := helperwire.Rules(helperwire.Slot{N: 1, GID: slots[0].GID}, n, opened.Device, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !sameRules(strings.Join(rules, "\n"), loaded, slots[0].GID) {
		t.Errorf("pf has other rules than the helper loaded")
	}
	configure(t, tube, n, 50123)
	if rules := anchorRules(t, p.AnchorPrefix+"1"); !strings.Contains(strings.Join(rules, "\n"), "port = 50123") {
		t.Errorf("no rule of tube-socks: %q", rules)
	}

	// The launchers: one of another group is refused, one of the slot's group is let in.
	token, _ := ask(t, tube, helperwire.Message{Type: helperwire.TypeToken})
	m, _ := ask(t, rootConn(t, p), helperwire.Message{Type: helperwire.TypeAdmit, Slot: 1, Token: token.Token})
	if m.Type != helperwire.TypeFailed || m.Meta["why"] != "another group" {
		t.Errorf("a launcher of group 0: %+v", m)
	}
	if err := unix.Setegid(int(slots[0].GID)); err != nil {
		t.Fatal(err)
	}
	launcher, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: p.Socket, Net: "unix"})
	if gerr := unix.Setegid(0); gerr != nil {
		t.Fatal(gerr)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = launcher.Close() })
	m, _ = ask(t, launcher, helperwire.Message{Type: helperwire.TypeAdmit, Slot: 1, Token: token.Token})
	mustBe(t, m, helperwire.TypeAdmitted)

	// The end of the run.
	if err := unix.Close(fd); err != nil {
		t.Fatal(err)
	}
	if err := tube.Close(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the slot is free", func() bool {
		st, err := Status(ctx, p.Socket)
		return err == nil && len(st.Uses) == 0
	})
	if got := anchorRules(t, p.AnchorPrefix+"1"); len(got) != 2 || !strings.HasPrefix(got[0], "block drop out quick proto tcp all group = ") {
		t.Errorf("after the run the slot has %q", got)
	}
	waitFor(t, "the device is gone", func() bool { _, ok := out(t, "/sbin/ifconfig", opened.Device); return !ok })
	waitFor(t, "pf's token is given back", func() bool {
		log, err := os.ReadFile(p.Log)
		return err == nil && strings.Contains(string(log), "gave back the token of pf")
	})
	if got := pfStatus(t); got != statusBefore {
		t.Errorf("pf is %s after the run, %s before", got, statusBefore)
	}
}

// readOpened opens a slot and returns its descriptor, which the caller closes.
func readOpened(t *testing.T, c *net.UnixConn) (helperwire.Message, int) {
	t.Helper()
	if err := helperwire.Write(c, helperwire.Message{Type: helperwire.TypeOpen}, -1); err != nil {
		t.Fatal(err)
	}
	m, fd := readKeep(t, c)
	mustBe(t, m, helperwire.TypeOpened)
	if fd < 0 {
		t.Fatal("no descriptor of the device")
	}
	return m, fd
}

// TestTheWatchdog: the slot's anchor flushed by someone else kills the group's processes at
// once, loads the rules again and tells the run (§19.10).
func TestTheWatchdog(t *testing.T) {
	needRootForTest(t)
	p, slots := install(t)
	tube := rootConn(t, p)
	hello(t, tube)
	opened, fd := readOpened(t, tube)
	t.Cleanup(func() { _ = unix.Close(fd) })
	n := helperwire.Network{Addrs: []netip.Prefix{netip.MustParsePrefix("10.200.0.2/24")}, MTU: 1500}
	configure(t, tube, n, 0)
	// A process of the slot's group, as the launcher makes them.
	sleeper := exec.Command("/bin/sleep", "60")
	sleeper.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 0, Gid: slots[0].GID}}
	if err := sleeper.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- sleeper.Wait() }()
	t.Cleanup(func() { _ = sleeper.Process.Kill() })
	time.Sleep(2 * time.Second)
	select {
	case err := <-ended:
		t.Fatalf("the process ended while the rules were there: %v", err)
	default:
	}
	anchor := p.AnchorPrefix + "1"
	if o, ok := out(t, "/sbin/pfctl", "-a", anchor, "-F", "all"); !ok {
		t.Fatalf("flushing the anchor: %s", o)
	}
	if err := tube.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	m, _, err := helperwire.Read(tube)
	if err != nil {
		t.Fatal(err)
	}
	if m.Type != helperwire.TypeBroken || m.Reason != "the rules of the slot were changed" {
		t.Errorf("the helper said %+v", m)
	}
	select {
	case err := <-ended:
		if ws, ok := sleeper.ProcessState.Sys().(syscall.WaitStatus); !ok || ws.Signal() != syscall.SIGKILL {
			t.Errorf("the process ended with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the process of the group was not killed")
	}
	loaded, err := helperwire.Rules(helperwire.Slot{N: 1, GID: slots[0].GID}, n, opened.Device, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !sameRules(strings.Join(anchorRules(t, anchor), "\n"), loaded, slots[0].GID) {
		t.Error("the rules were not loaded again")
	}
}

// TestRealMachineAsRoot: the errors of what the helper does to the machine, as root.
func TestRealMachineAsRoot(t *testing.T) {
	needRootForTest(t)
	ctx := context.Background()
	var m RealMachine
	anchor := "com.apple/tubetest.9"
	t.Cleanup(func() {
		if err := m.FlushRules(ctx, anchor); err != nil {
			t.Error(err)
		}
	})
	wantRoute(t, m.LoadRules(ctx, anchor, "this is not a rule of pf\n"), "RealMachine.LoadRules.HelperRulesLoadFailed")
	if r, err := m.Rules(ctx, anchor); err != nil || r != "" {
		t.Errorf("after refused rules the anchor has %q, %v", r, err)
	}
	n := helperwire.Network{Addrs: []netip.Prefix{netip.MustParsePrefix("10.200.0.2/24")}, MTU: 1500}
	wantRoute(t, m.SetAddresses(ctx, "utun65000", nil, n), "RealMachine.SetAddresses.HelperAddressFailed")
	// A token that pf never gave.
	if err := m.GivePF(ctx, "18446744073709551"); err != nil {
		wantRoute(t, err, "RealMachine.GivePF.HelperPFGiveFailed")
	} else {
		t.Log("pfctl -X took a token that it never gave")
	}
	fd, name, err := m.OpenDevice()
	if err != nil {
		t.Fatal(err)
	}
	if !validDevice(name) {
		t.Errorf("the device is %q", name)
	}
	if err := unix.Close(fd); err != nil {
		t.Fatal(err)
	}
}
