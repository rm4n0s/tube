// SPDX-License-Identifier: GPL-2.0-only

//go:build darwin

package helper

import (
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/helperwire"
	"golang.org/x/sys/unix"
)

// routed is what a test reads of an error whose route it asserted.
type routed struct {
	Message  string
	Metadata map[string]any
}

// wantRoute fails unless err is an *errors.Error whose route has part, and returns its message
// and metadata.
func wantRoute(t *testing.T, err error, part string) routed {
	t.Helper()
	e, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T: %v", err, err)
	}
	if !e.HasRoute(part) {
		t.Errorf("unexpected failure path: %s (want %s)", e.Route(), part)
	}
	return routed{Message: e.Message, Metadata: e.Metadata}
}

// notRoot skips a test that must not run as root: as root, what it expects to fail would
// change the machine.
func notRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("runs only as a user: as root it would change the machine")
	}
}

// shortDir is a folder whose paths are short enough for a socket (104 bytes on macOS).
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "th")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// serving is the rig's server on a socket, until the end of the test.
func (r *rig) serving(t *testing.T) string {
	t.Helper()
	path := filepath.Join(shortDir(t), "s.sock")
	ln, err := listen(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(r.ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = r.s.Serve(ctx, ln)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return path
}

func TestNeedRoot(t *testing.T) {
	notRoot(t)
	ctx := context.Background()
	err := Install(ctx, DefaultPaths(), testVersion, func(string) { t.Error("Install said something without root") })
	e := wantRoute(t, err, "Install->needRoot.HelperInstallNeedsRoot")
	if !strings.Contains(e.Message, "sudo tube --install-helper") {
		t.Errorf("the message is %q", e.Message)
	}
	err = Uninstall(ctx, DefaultPaths(), func(string) { t.Error("Uninstall said something without root") })
	e = wantRoute(t, err, "Uninstall->needRoot.HelperInstallNeedsRoot")
	if !strings.Contains(e.Message, "sudo tube --uninstall-helper") {
		t.Errorf("the message is %q", e.Message)
	}
}

func TestCheckPfConf(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name  string
		text  string
		route string
	}{
		{"macOS's own", "scrub-anchor \"com.apple/*\"\nnat-anchor \"com.apple/*\"\nrdr-anchor \"com.apple/*\"\ndummynet-anchor \"com.apple/*\"\nanchor \"com.apple/*\"\nload anchor \"com.apple\" from \"/etc/pf.anchors/com.apple\"\n", ""},
		{"spaced", "  anchor   \"com.apple/*\"  \n", ""},
		{"without it", "scrub-anchor \"com.apple/*\"\nload anchor \"com.apple\" from \"/etc/pf.anchors/com.apple\"\n", "checkPfConf.HelperPfConfNoAnchor"},
		{"commented out", "# anchor \"com.apple/*\"\n", "checkPfConf.HelperPfConfNoAnchor"},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(dir, "pf"+string(rune('a'+i)))
			if err := os.WriteFile(path, []byte(tt.text), 0o600); err != nil {
				t.Fatal(err)
			}
			err := checkPfConf(path)
			if tt.route == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			wantRoute(t, err, tt.route)
		})
	}
	wantRoute(t, checkPfConf(filepath.Join(dir, "none")), "checkPfConf.HelperPfConfReadFailed")
}

// TestTheMachinesPfConf: the pf.conf of this Mac lets the helper's anchors in.
func TestTheMachinesPfConf(t *testing.T) {
	if err := checkPfConf("/etc/pf.conf"); err != nil {
		t.Fatal(err)
	}
}

// TestAskingTheHelper: Status, Hello and the refusal to install over runs, against a helper on
// a socket.
func TestAskingTheHelper(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	sock := r.serving(t)
	if err := checkNotBusy(ctx, sock); err != nil {
		t.Errorf("without runs: %v", err)
	}
	if err := Hello(ctx, sock, testVersion); err != nil {
		t.Fatal(err)
	}
	e := wantRoute(t, Hello(ctx, sock, "0.1.0"), "Hello->askHelper.HelperRefused")
	if e.Metadata["tag"] != helperwire.TagOtherVersion {
		t.Errorf("the helper's Tag is %v", e.Metadata["tag"])
	}
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	hello(t, c)
	if m, _ := ask(t, c, helperwire.Message{Type: helperwire.TypeOpen}); m.Type != helperwire.TypeOpened {
		t.Fatalf("open: %+v", m)
	}
	st, err := Status(ctx, sock)
	if err != nil {
		t.Fatal(err)
	}
	if st.Version != testVersion || len(st.Uses) != 1 || st.Uses[0].UID != uint32(os.Getuid()) {
		t.Errorf("status %+v", st)
	}
	e = wantRoute(t, checkNotBusy(ctx, sock), "checkNotBusy.HelperBusy")
	if !strings.Contains(e.Message, "slot 1 of uid") {
		t.Errorf("the message is %q", e.Message)
	}
	if err := checkNotBusy(ctx, sock+".none"); err != nil {
		t.Errorf("no helper is busy: %v", err)
	}
	wantRoute(t, func() error { _, err := Status(ctx, sock+".none"); return err }(), "Status->askHelper->dial.HelperNotInstalled")
}

// TestAnAnswerOfAnotherType: a helper that answers status with another message.
func TestAnAnswerOfAnotherType(t *testing.T) {
	path := filepath.Join(shortDir(t), "s.sock")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		c, err := ln.AcceptUnix()
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		if _, _, err := helperwire.Read(c); err == nil {
			_ = helperwire.Write(c, helperwire.Message{Type: helperwire.TypeWelcome}, -1)
		}
	}()
	_, err = Status(context.Background(), path)
	wantRoute(t, err, "Status->askHelper.HelperAnswerUnexpected")
}

func TestReadConfig(t *testing.T) {
	dir := t.TempDir()
	good := Config{Version: "0.9.0", Socket: "/var/run/x.sock", Log: "/var/log/x.log", AnchorPrefix: "com.apple/tube.", Slots: testSlots}
	tests := []struct {
		name   string
		change func(c *Config)
		why    string
	}{
		{"good", func(*Config) {}, ""},
		{"a relative socket", func(c *Config) { c.Socket = "x.sock" }, "absolute paths"},
		{"another anchor", func(c *Config) { c.AnchorPrefix = "tube." }, "under com.apple/"},
		{"a quote in the anchor", func(c *Config) { c.AnchorPrefix = `com.apple/t"` }, "under com.apple/"},
		{"no slot", func(c *Config) { c.Slots = nil }, "1 to 8 slots"},
		{"nine slots", func(c *Config) {
			c.Slots = nil
			for n := 1; n <= 9; n++ {
				c.Slots = append(c.Slots, SlotConfig{N: n, GID: uint32(470 + n), Launcher: "/x"})
			}
		}, "1 to 8 slots"},
		{"numbered from 2", func(c *Config) { c.Slots = []SlotConfig{{N: 2, GID: 471, Launcher: "/x"}} }, "numbered from 1"},
		{"one group twice", func(c *Config) {
			c.Slots = []SlotConfig{{N: 1, GID: 471, Launcher: "/x"}, {N: 2, GID: 471, Launcher: "/y"}}
		}, "group id of its own"},
		{"group 0", func(c *Config) { c.Slots = []SlotConfig{{N: 1, GID: 0, Launcher: "/x"}} }, "group id of its own"},
		{"a relative launcher", func(c *Config) { c.Slots = []SlotConfig{{N: 1, GID: 471, Launcher: "x"}} }, "absolute path"},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := good
			c.Slots = append([]SlotConfig(nil), good.Slots...)
			tt.change(&c)
			path := filepath.Join(dir, "c"+string(rune('a'+i))+".json")
			if err := writeConfigForTest(path, c); err != nil {
				t.Fatal(err)
			}
			got, err := readConfig(path)
			if tt.why == "" {
				if err != nil || got.Socket != c.Socket || len(got.Slots) != 2 {
					t.Fatalf("readConfig: %+v, %v", got, err)
				}
				return
			}
			e := wantRoute(t, err, "readConfig.HelperConfigInvalid")
			if !strings.Contains(e.Message, tt.why) {
				t.Errorf("the message is %q, want %q", e.Message, tt.why)
			}
		})
	}
	_, err := readConfig(filepath.Join(dir, "none.json"))
	wantRoute(t, err, "readConfig.HelperConfigReadFailed")
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = readConfig(bad)
	wantRoute(t, err, "readConfig.HelperConfigParseFailed")
}

// writeConfigForTest writes a config as a user may: writeConfig's own file is 0644.
func writeConfigForTest(path string, c Config) error {
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func TestWriteConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "helper.json")
	c := Config{Version: "0.9.0", Socket: "/var/run/x.sock", Log: "/var/log/x.log", AnchorPrefix: "com.apple/tube.", Slots: testSlots}
	if err := writeConfig(path, c); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o644 {
		t.Errorf("helper.json: %v, %v", st, err)
	}
	if got, err := readConfig(path); err != nil || got.Version != "0.9.0" || got.Slots[1] != testSlots[1] {
		t.Errorf("read back: %+v, %v", got, err)
	}
	wantRoute(t, writeConfig(filepath.Join(path, "no", "helper.json"), c), "writeConfig.HelperConfigWriteFailed")
}

func TestRunUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"--config"}, {"--other", "x"}, {"--config", "a", "b"}} {
		wantRoute(t, runHelper(context.Background(), args, testVersion), "runHelper.HelperRunUsage")
	}
	var out strings.Builder
	if status := Run(context.Background(), nil, testVersion, &out); status != 1 || !strings.Contains(out.String(), "usage: tube-helper") {
		t.Errorf("Run: %d, %q", status, out.String())
	}
	if !IsHelper([]string{"/Library/PrivilegedHelperTools/x/tube-helper"}) || IsHelper([]string{"tube"}) || IsHelper(nil) {
		t.Error("IsHelper")
	}
}

// TestPlist: the LaunchDaemon is a property list that plutil accepts, with the arguments of
// the helper.
func TestPlist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.plist")
	if err := os.WriteFile(path, plist("io.github.rm4n0s.tube.test", "/a b/tube", "/c&d/helper.json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("/usr/bin/plutil", "-lint", path).CombinedOutput(); err != nil {
		t.Fatalf("plutil: %v: %s", err, out)
	}
	out, err := exec.Command("/usr/bin/plutil", "-convert", "json", "-o", "-", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Label            string
		Program          string
		ProgramArguments []string
		RunAtLoad        bool
		KeepAlive        bool
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got.Label != "io.github.rm4n0s.tube.test" || got.Program != "/a b/tube" || !got.RunAtLoad || !got.KeepAlive ||
		strings.Join(got.ProgramArguments, "|") != "tube-helper|--config|/c&d/helper.json" {
		t.Errorf("the plist is %+v", got)
	}
}

// TestFiles: the folders, copies and launchers as a user can make them (without the owner
// root), and their failures.
func TestFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantRoute(t, makeDir(filepath.Join(file, "sub")), "makeDir.HelperDirFailed")
	wantRoute(t, copyFile(filepath.Join(dir, "none"), filepath.Join(dir, "copy"), os.Getuid(), os.Getgid(), 0o755), "copyFile.HelperCopyFailed")
	if err := copyFile(file, filepath.Join(dir, "copy"), os.Getuid(), os.Getgid(), 0o755); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(filepath.Join(dir, "copy")); err != nil || st.Mode().Perm() != 0o755 {
		t.Errorf("the copy: %v, %v", st, err)
	}
	wantRoute(t, makeLauncher(file, filepath.Join(dir, "no", "launch-1"), uint32(os.Getgid())), "makeLauncher.HelperLauncherFailed")
	if os.Geteuid() != 0 {
		// A user may give a file a group of its own: the launcher as the install makes it, but
		// for the owner root.
		launcher := filepath.Join(dir, "launch-1")
		if err := os.WriteFile(launcher, []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := makeLauncher(file, launcher, uint32(os.Getgid())); err == nil {
			t.Error("a user changed the owner of a launcher to root")
		} else {
			wantRoute(t, err, "makeLauncher.HelperLauncherFailed")
		}
	}
	wantRoute(t, func() error { _, err := listen(dir); return err }(), "listen.HelperSocketRemoveFailed")
}

// TestNoFreeGroupID: the groups' ids stay under 500, those of people.
func TestNoFreeGroupID(t *testing.T) {
	p := DefaultPaths()
	p.GroupPrefix, p.FirstGID = "_tubenosuchgroup", 500
	_, err := makeGroups(context.Background(), p, func(string) { t.Error("a group was made") })
	wantRoute(t, err, "makeGroups.HelperNoFreeGroupID")
}

// TestRealMachineAsAUser: what the helper does to the machine fails without root, with the
// errors of each, and changes nothing.
func TestRealMachineAsAUser(t *testing.T) {
	notRoot(t)
	ctx := context.Background()
	var m RealMachine
	_, _, err := m.OpenDevice()
	wantRoute(t, err, "RealMachine.OpenDevice.HelperDeviceFailed")
	anchor := "com.apple/tubetest.9"
	wantRoute(t, m.LoadRules(ctx, anchor, "block drop out quick proto tcp from any to any group 471\n"), "RealMachine.LoadRules.HelperRulesLoadFailed")
	_, err = m.Rules(ctx, anchor)
	wantRoute(t, err, "RealMachine.Rules.HelperRulesReadFailed")
	wantRoute(t, m.FlushRules(ctx, anchor), "RealMachine.FlushRules.HelperRulesFlushFailed")
	_, err = m.TakePF(ctx)
	wantRoute(t, err, "RealMachine.TakePF.HelperPFTakeFailed")
	wantRoute(t, m.GivePF(ctx, "1"), "RealMachine.GivePF.HelperPFGiveFailed")
	_, err = m.PFEnabled(ctx)
	wantRoute(t, err, "RealMachine.PFEnabled.HelperPFStatusFailed")
	n := helperwire.Network{Addrs: network4.Addrs, MTU: 1500}
	wantRoute(t, m.SetAddresses(ctx, "en0", nil, n), "RealMachine.SetAddresses.HelperDeviceNotUtun")
	wantRoute(t, m.SetAddresses(ctx, "utun65000", nil, n), "RealMachine.SetAddresses.HelperAddressFailed")
	old := helperwire.Network{Addrs: []netip.Prefix{netip.MustParsePrefix("10.7.0.2/24")}, MTU: 1500}
	wantRoute(t, m.SetAddresses(ctx, "utun65000", &old, n), "RealMachine.SetAddresses.HelperAddressDeleteFailed")
	// Signal 0 only asks whether the signal could be sent: launchd is not the user's.
	wantRoute(t, m.Kill(1, 0), "RealMachine.Kill.HelperKillFailed")
}

func TestProcesses(t *testing.T) {
	var m RealMachine
	pids, err := m.Processes(uint32(os.Getegid()))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range pids {
		found = found || p == os.Getpid()
	}
	if !found {
		t.Errorf("this process (%d) is not among those of its group: %v", os.Getpid(), pids)
	}
	// A process that is gone already is not an error.
	cmd := exec.Command("/usr/bin/true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if err := m.Kill(cmd.Process.Pid, unix.Signal(0)); err != nil {
		t.Errorf("Kill of a process that ended: %v", err)
	}
}

func TestValidDevice(t *testing.T) {
	for name, ok := range map[string]bool{"utun0": true, "utun12": true, "utun65535": true, "utun": false, "utun01": false,
		"utun65536": false, "en0": false, "utun1 ": false, "utun-1": false, "utun1;x": false, "xutun1": false} {
		if validDevice(name) != ok {
			t.Errorf("validDevice(%q) is %v", name, !ok)
		}
	}
}

// TestHelloWaits: Hello of a socket that nothing serves fails at once, not after the deadline.
func TestHelloWaits(t *testing.T) {
	start := time.Now()
	err := Hello(context.Background(), filepath.Join(shortDir(t), "none.sock"), testVersion)
	wantRoute(t, err, "Hello->askHelper->dial.HelperNotInstalled")
	if time.Since(start) > 2*time.Second {
		t.Error("Hello waited")
	}
}
