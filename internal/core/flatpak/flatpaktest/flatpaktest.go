// SPDX-License-Identifier: GPL-2.0-only

// Package flatpaktest gives a test a Flatpak application of its own: a runtime without a file
// and an application that is the program of ./probe, built and installed into an installation
// that is the test's alone, with the real flatpak of the machine. Nothing of the machine's
// Flatpak is read or changed: the user's and the system's installations, the configuration and
// the runtime folder are folders of the test, and the session bus is none, or one that the
// test starts (StartBus) and that can start nothing but Flatpak's session helper.
package flatpaktest

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The names of what Install makes.
const (
	// AppID is the ID of the application.
	AppID = "io.github.rm4n0s.tube.TestApp"
	// runtimeID is the ID of its runtime, which is empty: the probe needs no library.
	runtimeID = "io.github.rm4n0s.tube.TestPlatform"
	// branch is the branch of both.
	branch = "stable"
	// remote is the name of the test's repository in its installation.
	remote = "tube-test"
	// probePackage is the program that is the application.
	probePackage = "github.com/rm4n0s/tube/internal/core/flatpak/flatpaktest/probe"
)

// stepTimeout is the most that one command of Install may take.
const stepTimeout = 2 * time.Minute

// helperPaths are where the distributions put Flatpak's session helper.
var helperPaths = []string{"/usr/libexec/flatpak-session-helper", "/usr/lib/flatpak/flatpak-session-helper", "/usr/lib/flatpak-session-helper"}

// Report is what the application prints as "report": what it sees from inside its sandbox.
type Report struct {
	// Resolv is the content of /etc/resolv.conf, and ResolvError why it cannot be read.
	Resolv      string `json:"resolv"`
	ResolvError string `json:"resolv_error"`
	// Links are the names of the network links, sorted.
	Links []string `json:"links"`
	// Args are the arguments after "report".
	Args []string `json:"args"`
	// Addrs are the addresses of the name that was the first argument, and LookupError why
	// there are none.
	Addrs       []string `json:"addrs"`
	LookupError string   `json:"lookup_error"`
}

// ParseReport reads what the application printed as "report".
func ParseReport(t testing.TB, output string) Report {
	t.Helper()
	var r Report
	if err := json.Unmarshal([]byte(output), &r); err != nil {
		t.Fatalf("flatpaktest: what the application printed is no report: %v\n%s", err, output)
	}
	return r
}

// Installation is the Flatpak of one test.
type Installation struct {
	// Flatpak is the path of the machine's flatpak.
	Flatpak string
	// RuntimeDir is the runtime folder (XDG_RUNTIME_DIR) of the test, where Flatpak's session
	// helper would make its folder. Its path is short: sockets live in it.
	RuntimeDir string
	// Env is the environment with which flatpak uses this installation and nothing of the
	// machine's: the test's own environment, with the folders replaced, and without a display
	// and a session bus (StartBus adds one).
	Env []string
}

// Install makes the application and installs it. It skips the test when flatpak is not
// installed, and fails it when a step fails.
func Install(t testing.TB) *Installation {
	t.Helper()
	path, err := exec.LookPath("flatpak")
	if err != nil {
		t.Skip("flatpak is not installed")
	}
	dir := t.TempDir()
	// A folder of its own, with a short path: a Unix socket's path has at most 108 bytes.
	run, err := os.MkdirTemp("", "tube-fp-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(run) })
	in := &Installation{Flatpak: path, RuntimeDir: run}
	in.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return strings.HasPrefix(name, "XDG_") || strings.HasPrefix(name, "FLATPAK_") || strings.HasPrefix(name, "DBUS_") ||
			name == "HOME" || name == "DISPLAY" || name == "WAYLAND_DISPLAY" || name == "LANG" || strings.HasPrefix(name, "LC_")
	})
	in.Env = append(in.Env,
		"HOME="+filepath.Join(dir, "home"),
		"XDG_DATA_HOME="+filepath.Join(dir, "data"),
		"XDG_CONFIG_HOME="+filepath.Join(dir, "config"),
		"XDG_CACHE_HOME="+filepath.Join(dir, "cache"),
		"XDG_DATA_DIRS="+filepath.Join(dir, "share"),
		"XDG_RUNTIME_DIR="+run,
		"FLATPAK_USER_DIR="+filepath.Join(dir, "flatpak-user"),
		"FLATPAK_SYSTEM_DIR="+filepath.Join(dir, "flatpak-system"),
		"FLATPAK_CONFIG_DIR="+filepath.Join(dir, "flatpak-config"),
		"FLATPAK_SYSTEM_CACHE_DIR="+filepath.Join(dir, "flatpak-cache"),
		// No bus of the machine: the system bus is one that does not exist.
		"DBUS_SYSTEM_BUS_ADDRESS=unix:path="+filepath.Join(run, "no-system-bus"),
		"LANG=C",
	)
	for _, sub := range []string{"home", "data", "config", "cache", "share", "flatpak-user", "flatpak-system", "flatpak-config", "flatpak-cache",
		"runtime/files", "runtime/usr", "app/files/bin", "app/export"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	build := exec.Command("go", "build", "-o", filepath.Join(dir, "app", "files", "bin", "probe"), probePackage)
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("flatpaktest: the probe cannot be built: %v\n%s", err, out)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	arch := strings.TrimSpace(in.run(t, dir, "--default-arch"))
	write("runtime/metadata", "[Runtime]\nname="+runtimeID+"\n")
	write("runtime/usr/README", "The runtime of a test of Tube: it has no program and no library.\n")
	platform := runtimeID + "/" + arch + "/" + branch
	write("app/metadata", "[Application]\nname="+AppID+"\nruntime="+platform+"\nsdk="+platform+"\ncommand=probe\n\n[Context]\nshared=network;\n")

	repo := filepath.Join(dir, "repo")
	in.run(t, dir, "build-export", "--no-update-summary", "--disable-sandbox", "--runtime", repo, "runtime", branch)
	in.run(t, dir, "build-export", "--no-update-summary", "--disable-sandbox", repo, "app", branch)
	in.run(t, dir, "build-update-repo", repo)
	in.run(t, dir, "--user", "remote-add", "--no-gpg-verify", remote, repo)
	in.run(t, dir, "--user", "install", "-y", "--noninteractive", remote, runtimeID+"//"+branch, AppID+"//"+branch)
	return in
}

// run runs flatpak with the installation's environment and returns what it printed; the test
// fails when it fails.
func (in *Installation) run(t testing.TB, dir string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), stepTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, in.Flatpak, args...)
	cmd.Env, cmd.Dir = in.Env, dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("flatpaktest: flatpak %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// Argv is the command line that runs the application with the arguments: "flatpak run" with
// the options, the application and the arguments. The portal of documents is not asked for:
// the test's bus has none.
func (in *Installation) Argv(options []string, args ...string) []string {
	argv := append([]string{in.Flatpak, "run", "--no-documents-portal"}, options...)
	return append(append(argv, AppID), args...)
}

// HelperDir is the folder in which Flatpak's session helper keeps its copies of the machine's
// files: what "flatpak run" binds into the sandbox when it reaches the helper.
func (in *Installation) HelperDir() string {
	return filepath.Join(in.RuntimeDir, ".flatpak-helper", "monitor")
}

// StartBus starts a session bus of the test that can start one service, Flatpak's session
// helper, and adds its address to Env. The bus, the helper and what the helper started are
// ended when the test ends. It skips the test when dbus-daemon or the helper is not installed.
func (in *Installation) StartBus(t testing.TB) {
	t.Helper()
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon is not installed")
	}
	helper := ""
	for _, path := range helperPaths {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			helper = path
			break
		}
	}
	if helper == "" {
		t.Skip("Flatpak's session helper is not installed")
	}
	services := filepath.Join(in.RuntimeDir, "services")
	if err := os.Mkdir(services, 0o755); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(in.RuntimeDir, "bus")
	files := map[string]string{
		filepath.Join(services, "org.freedesktop.Flatpak.service"): "[D-BUS Service]\nName=org.freedesktop.Flatpak\nExec=" + helper + "\n",
		filepath.Join(in.RuntimeDir, "bus.conf"): `<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN" "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig>
  <type>session</type>
  <listen>unix:path=` + socket + `</listen>
  <servicedir>` + services + `</servicedir>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>
  </policy>
</busconfig>
`,
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	in.Env = append(in.Env, "DBUS_SESSION_BUS_ADDRESS=unix:path="+socket)
	cmd := exec.Command(daemon, "--config-file="+filepath.Join(in.RuntimeDir, "bus.conf"), "--nofork")
	cmd.Env = in.Env
	// A process group of its own: the helper, and the server that the helper starts, are in
	// it, and end with it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		done := make(chan struct{})
		go func() { _ = cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
		// Whatever of the group is still there.
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
	})
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(socket); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("flatpaktest: the session bus of the test does not start")
		}
	}
}

// StartHelper starts Flatpak's session helper on the bus of the test, as the first "flatpak
// run" of a login does, and waits until it has made its folder with its copy of the machine's
// resolv.conf. StartBus comes first.
func (in *Installation) StartHelper(t testing.TB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), stepTimeout)
	defer cancel()
	// The application runs outside any namespace of Tube: it only reports and ends.
	cmd := exec.CommandContext(ctx, in.Flatpak, in.Argv(nil, "report")[1:]...)
	cmd.Env = in.Env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("flatpaktest: the application does not run: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(in.HelperDir(), "resolv.conf")); err != nil {
		t.Fatalf("flatpaktest: the session helper did not make its folder: %v", err)
	}
}
