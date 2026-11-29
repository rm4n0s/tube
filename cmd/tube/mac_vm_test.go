// SPDX-License-Identifier: GPL-2.0-only

//go:build darwin && tube_mac_root && tube_mac_vm

// The test of Tube on macOS against a real OpenVPN server (docs/SPEC.md §19.13, step 8.7): the
// server runs in the Linux VM of UTM, on the Mac's private network, never on the internet.
// scripts/mac-vm-server.sh start sets it up: TestMacVMPrepare, run as the user, makes the keys
// and the profile, and the script starts openvpn, a DNS server and an HTTP server in the VM.
// Then scripts/mac-root.sh --vm <folder> runs TestMacVMAsRoot with sudo: it installs the test
// helper and runs the real program, `tube --profile test`, as the user, with this test binary as
// the application.

package main

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/core/profiles"
	"github.com/rm4n0s/tube/internal/core/profiles/profilestest"
	"github.com/rm4n0s/tube/internal/core/storage"
)

// The environment that scripts/mac-vm-server.sh and scripts/mac-root.sh --vm give the tests.
const (
	// vmPrepareVar is the folder where TestMacVMPrepare writes the server's keys (in
	// "server") and the client's profile, test.ovpn, whose remote is vmRemoteVar.
	vmPrepareVar = "TUBE_VM_PREPARE"
	vmRemoteVar  = "TUBE_VM_REMOTE"
	// vmDirVar is that folder for TestMacVMAsRoot, and vmTubeVar the program that it runs: a
	// tube built with the tag tube_mac_root (so it asks the test helper) and the version of
	// the test helper.
	vmDirVar  = "TUBE_VM_DIR"
	vmTubeVar = "TUBE_VM_TUBE"
	// vmGuestVar is the VM's address, vmHostVar the Mac's address as the VM sees it, and
	// vmHTTPVar the port of the VM's HTTP server, which answers "from <the client's address>".
	vmGuestVar = "TUBE_VM_GUEST"
	vmHostVar  = "TUBE_VM_HOST"
	vmHTTPVar  = "TUBE_VM_HTTP"
)

// The tunnel of the VM's server (the defaults of vpntest): the server is 10.8.0.1, and runs
// the DNS server that knows vmName; the only client gets 10.8.0.2.
const (
	vmServer = "10.8.0.1"
	vmClient = "10.8.0.2"
	vmName   = "tube-vm-test.example"
)

// TestMacVMPrepare makes the keys of the VM's server and the client's profile.
func TestMacVMPrepare(t *testing.T) {
	dir := os.Getenv(vmPrepareVar)
	if dir == "" {
		t.Skip("run by scripts/mac-vm-server.sh start")
	}
	pki := profilestest.NewPKI(t)
	for name, data := range map[string][]byte{"ca.crt": pki.CA, "server.crt": pki.ServerCert, "server.key": pki.ServerKey} {
		path := filepath.Join(dir, "server", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	profilestest.WriteProfile(t, dir, "test.ovpn", pki, profilestest.Options{Remote: os.Getenv(vmRemoteVar)})
}

// TestMacVMAsRoot runs `tube --profile test` against the VM's server, as the user who ran sudo.
// The application asks the VM's HTTP server at the server's tunnel address, at the VM's own
// address, and by a name through tube-socks: every answer must say that it came from the
// tunnel's address, so nothing of the application went to the VM outside the tunnel. The test
// itself, outside the slot's group, asks the VM's own address too, and is seen with the Mac's.
func TestMacVMAsRoot(t *testing.T) {
	vmDir, tube := os.Getenv(vmDirVar), os.Getenv(vmTubeVar)
	if os.Geteuid() != 0 || vmDir == "" {
		t.Skip("run by scripts/mac-root.sh --vm")
	}
	uid, err := strconv.Atoi(os.Getenv("SUDO_UID"))
	if err != nil {
		t.Fatalf("SUDO_UID: %v", err)
	}
	gid, err := strconv.Atoi(os.Getenv("SUDO_GID"))
	if err != nil {
		t.Fatalf("SUDO_GID: %v", err)
	}
	guest, host, port := os.Getenv(vmGuestVar), os.Getenv(vmHostVar), os.Getenv(vmHTTPVar)
	p := installRoot(t)
	defer waitFree(t, p)

	// The folders of the user's Tube, with the profile in them, owned by the user.
	base, err := os.MkdirTemp("/private/tmp", "tv")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(base); err != nil {
			t.Error(err)
		}
	})
	if err := os.Chmod(base, 0o755); err != nil {
		t.Fatal(err)
	}
	dirs := map[string]string{}
	for _, name := range []string{"home", "config", "state", "run"} {
		dirs[name] = filepath.Join(base, name)
		if err := os.Mkdir(dirs[name], storage.DirMode); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	store := profiles.NewStore(dirs["config"], clock.System())
	if _, err := store.Add(ctx, filepath.Join(vmDir, "test.ovpn"), "test", profiles.AddOptions{}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	for _, name := range []string{"home", "config", "state", "run"} {
		if err := filepath.WalkDir(dirs[name], func(path string, _ fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			return os.Lchown(path, uid, gid)
		}); err != nil {
			t.Fatal(err)
		}
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	runCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, tube, "--profile", "test", exe)
	cmd.Env = []string{
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "HOME=" + dirs["home"], "TMPDIR=" + dirs["run"],
		storage.EnvConfigDir + "=" + dirs["config"], storage.EnvStateDir + "=" + dirs["state"],
		"XDG_RUNTIME_DIR=" + dirs["run"],
		rootAppVar + "=vm",
		rootVMVar + "=" + vmServer + ":" + port + " " + guest + ":" + port + " " + vmName + ":" + port,
	}
	cmd.Dir = dirs["home"]
	cmd.WaitDelay = 10 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// The status says how it ended.
	_ = cmd.Run()
	status := cmd.ProcessState.ExitCode()
	t.Logf("tube's standard error:\n%s", stderr.String())
	if status != 0 || !strings.Contains(stderr.String(), "tube: connected to test") {
		t.Fatalf("status %d; the application wrote:\n%s", status, stdout.String())
	}
	want := "tunnel: from " + vmClient + "\ndirect: from " + vmClient + "\nname: from " + vmClient + "\n"
	if got := stdout.String(); got != want {
		t.Errorf("the application wrote:\n%s\nwant:\n%s", got, want)
	}

	// The test is not in the slot's group: it reaches the VM directly, with the Mac's address.
	if body, err := httpGet(guest+":"+port, false); err != nil || body != "from "+host {
		t.Errorf("the test, outside the group: %q, %v; want %q", body, err, "from "+host)
	}
}
