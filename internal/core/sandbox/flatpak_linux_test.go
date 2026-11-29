// SPDX-License-Identifier: GPL-2.0-only

package sandbox

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/tube/internal/core/errtest"
	"github.com/rm4n0s/tube/internal/core/flatpak"
	"github.com/rm4n0s/tube/internal/core/flatpak/flatpaktest"
	"github.com/rm4n0s/tube/internal/core/sandbox/sandboxtest"
)

// machineResolv stands for the machine's resolv.conf in the folder of Flatpak's helper: a
// server that is no server of a test.
const machineResolv = "nameserver 192.0.2.99\n"

// helperFolder makes a runtime folder with the folder of Flatpak's session helper in it, as the
// helper leaves it, and returns both.
func helperFolder(t *testing.T) (run, monitor string) {
	t.Helper()
	run = t.TempDir()
	monitor = filepath.Join(run, flatpakHelperDir, flatpakMonitorDir)
	if err := os.MkdirAll(monitor, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(monitor, "resolv.conf"), []byte(machineResolv), 0o644); err != nil {
		t.Fatal(err)
	}
	return run, monitor
}

// withRuntimeDir gives the keeper and the application the runtime folder.
func withRuntimeDir(run string) func(*Options) {
	return func(o *Options) { o.Env = append(o.Env, runtimeDirVar+"="+run) }
}

func TestFlatpakFolderFailures(t *testing.T) {
	t.Run("a folder that cannot be made", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		d := &dnsFiles{runtimeDir: file, flatpakApp: true}
		errtest.Route(t, d.coverFlatpak(), "dnsFiles.coverFlatpak.KeeperFlatpakFolderFailed")
	})
	t.Run("a folder that cannot be covered", func(t *testing.T) {
		// The test process has no mount namespace of its own: the kernel refuses the mount.
		run, _ := helperFolder(t)
		d := &dnsFiles{runtimeDir: run}
		errtest.Route(t, d.coverFlatpak(), "dnsFiles.coverFlatpak.KeeperFlatpakCoverFailed")
	})
	t.Run("a file where the folder would be is left alone", func(t *testing.T) {
		run := t.TempDir()
		if err := os.Mkdir(filepath.Join(run, flatpakHelperDir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(run, flatpakHelperDir, flatpakMonitorDir), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		d := &dnsFiles{runtimeDir: run, flatpakApp: true}
		if err := d.coverFlatpak(); err != nil || d.monitor != "" {
			t.Errorf("coverFlatpak = %v, monitor %q", err, d.monitor)
		}
	})
	t.Run("no runtime folder", func(t *testing.T) {
		d := &dnsFiles{flatpakApp: true}
		if err := d.coverFlatpak(); err != nil || d.monitor != "" {
			t.Errorf("coverFlatpak = %v, monitor %q", err, d.monitor)
		}
	})
}

func TestTimezone(t *testing.T) {
	zone := timezone()
	if zone == "" || strings.ContainsAny(zone, "\n\x00") || strings.HasPrefix(zone, "/") {
		t.Errorf("timezone = %q", zone)
	}
}

func TestFlatpakFolderIsCovered(t *testing.T) {
	run, monitor := helperFolder(t)
	resolv, hosts, zone := filepath.Join(monitor, "resolv.conf"), filepath.Join(monitor, "hosts"), filepath.Join(monitor, "timezone")
	r := startProbeWith(t, withRuntimeDir(run), "files", resolv, hosts, zone)
	r.configure(t, withDNS(addrs("10.9.0.1"), "tube.test"))
	// A second configure, as after a switch of the profile, rewrites the file.
	r.configure(t, withDNS(addrs("10.9.0.8"), "tube.test"))
	f := r.files(t)
	if got, want := f.Resolv[resolv], string(ResolvConf(addrs("10.9.0.8"), []string{"tube.test"})); got != want {
		t.Errorf("resolv.conf of Flatpak's helper is, inside:\n%s\nwant\n%s", got, want)
	}
	if machine, err := os.ReadFile("/etc/hosts"); err == nil && len(machine) <= maxMonitorFile && f.Resolv[hosts] != string(machine) {
		t.Errorf("hosts of Flatpak's helper is, inside:\n%s\nwant the machine's", f.Resolv[hosts])
	}
	if got := f.Resolv[zone]; got != timezone()+"\n" {
		t.Errorf("timezone of Flatpak's helper is %q inside", got)
	}
	// Outside the namespace the folder is as it was.
	entries, err := os.ReadDir(monitor)
	if err != nil || len(entries) != 1 {
		t.Fatalf("the folder outside has %v (%v), want resolv.conf alone", entries, err)
	}
	if data, err := os.ReadFile(resolv); err != nil || string(data) != machineResolv {
		t.Errorf("resolv.conf outside is %q (%v)", data, err)
	}
}

func TestFlatpakFolderIsLeftAlone(t *testing.T) {
	// No folder of the helper, and the application is not Flatpak's command: nothing is made.
	run := t.TempDir()
	r := startProbeWith(t, withRuntimeDir(run), "files")
	r.configure(t, withDNS(addrs("10.9.0.1")))
	r.files(t)
	if entries, err := os.ReadDir(run); err != nil || len(entries) != 0 {
		t.Errorf("the runtime folder has %v (%v), want nothing", entries, err)
	}
}

func TestFlatpakFolderIsMadeForFlatpak(t *testing.T) {
	// The application is called flatpak: the test binary, as the probe, under that name.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), flatpak.Program)
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	run := t.TempDir()
	monitor := filepath.Join(run, flatpakHelperDir, flatpakMonitorDir)
	resolv := filepath.Join(monitor, "resolv.conf")
	r := startSandboxWith(t, withRuntimeDir(run), link, []string{flatpak.Program, resolv}, sandboxtest.ProbeEnv("files"))
	r.configure(t, withDNS(addrs("10.9.0.1")))
	f := r.files(t)
	if got, want := f.Resolv[resolv], string(ResolvConf(addrs("10.9.0.1"), nil)); got != want {
		t.Errorf("resolv.conf of Flatpak's helper is, inside:\n%s\nwant\n%s", got, want)
	}
	// Outside: the two folders, with the modes that the helper gives them, and no file.
	for dir, mode := range map[string]os.FileMode{filepath.Dir(monitor): 0o700, monitor: 0o755} {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() || info.Mode().Perm() != mode {
			t.Errorf("%s: %v, %v; want a folder of mode %o", dir, info, err, mode)
		}
	}
	if entries, err := os.ReadDir(monitor); err != nil || len(entries) != 0 {
		t.Errorf("the folder outside has %v (%v), want nothing", entries, err)
	}
}

// startFlatpak starts a sandbox whose application is the Flatpak application of the test,
// with the options of "flatpak run" and the arguments of the application.
func startFlatpak(t *testing.T, in *flatpaktest.Installation, options []string, args ...string) running {
	t.Helper()
	argv := in.Argv(options, args...)
	return startSandboxWith(t, func(o *Options) {
		// Nothing of the test's own environment: not the machine's session bus.
		o.Env = append(slices.Clone(in.Env), "TUBE=1", "TUBE_PROFILE=test")
	}, argv[0], append([]string{flatpak.Program}, argv[1:]...))
}

// TestFlatpakApplication runs a real Flatpak application in the namespace: it has the
// namespace's links and no other, its resolv.conf is Tube's, and its lookup goes to the VPN's
// DNS server through the device, however Flatpak gives it the file.
func TestFlatpakApplication(t *testing.T) {
	tests := []struct {
		name string
		// bus gives the test a session bus that can start Flatpak's session helper.
		bus bool
		// helper starts the helper before Tube, so that its folder, with the machine's
		// resolv.conf, is there already.
		helper bool
	}{
		{"without a session bus", false, false},
		{"the session helper runs already", true, true},
		{"the session helper starts with the application", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := flatpaktest.Install(t)
			if tt.bus {
				in.StartBus(t)
			}
			if tt.helper {
				in.StartHelper(t)
			}
			r := startFlatpak(t, in, nil, "report", "tube-test.example")
			r.peer.AnswerDNS(lookupNames)
			r.configure(t, withDNS(addrs("10.9.0.1"), "tube.test"))
			st := r.run(t)
			if st.Status() != 0 {
				t.Fatalf("flatpak ended with %+v:\n%s\n%s", st, r.output(t), r.errors())
			}
			rep := flatpaktest.ParseReport(t, r.output(t))
			if want := []string{"lo", deviceName}; !slices.Equal(rep.Links, want) {
				t.Errorf("the application's links are %v, want %v", rep.Links, want)
			}
			if want := string(ResolvConf(addrs("10.9.0.1"), []string{"tube.test"})); rep.Resolv != want {
				t.Errorf("the application's resolv.conf is:\n%s%s\nwant\n%s", rep.Resolv, rep.ResolvError, want)
			}
			if !slices.Equal(rep.Addrs, []string{"192.0.2.7"}) {
				t.Errorf("the lookup gave %v (%s), want 192.0.2.7", rep.Addrs, rep.LookupError)
			}
			r.peer.WaitFor(t, time.Second, isQueryTo(netip.MustParseAddr("10.9.0.1"), "tube-test.example"))
			if tt.bus {
				// The helper ran, outside the namespace, and its folder has the machine's file.
				if _, err := os.Stat(filepath.Join(in.HelperDir(), "resolv.conf")); err != nil {
					t.Errorf("the session helper was not asked: %v", err)
				}
			}
		})
	}
}

// processesWith are the pids of the processes of this user whose command line has the token.
func processesWith(t *testing.T, token string) []int {
	t.Helper()
	entries, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == os.Getpid() {
			continue
		}
		// A process that has ended meanwhile has no file any more.
		if data, err := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline")); err == nil && strings.Contains(string(data), token) {
			pids = append(pids, pid)
		}
	}
	return pids
}

// TestFlatpakApplicationEndsWhenItIsStopped stops a Flatpak application as Tube stops any
// application, with a signal to the process that it started. With --die-with-parent, which
// Tube adds to every "flatpak run" (docs/SPEC.md §8.9), nothing of the application is left.
func TestFlatpakApplicationEndsWhenItIsStopped(t *testing.T) {
	in := flatpaktest.Install(t)
	token := "tube-flatpak-test-" + strconv.Itoa(os.Getpid())
	argv := flatpak.WithDieWithParent(in.Argv(nil, "wait", token))
	r := startSandboxWith(t, func(o *Options) {
		o.Env = append(slices.Clone(in.Env), "TUBE=1", "TUBE_PROFILE=test")
	}, argv[0], append([]string{flatpak.Program}, argv[1:]...))
	r.configure(t, network4)
	if err := r.s.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	// The application says "ready" when it runs, inside Flatpak's sandbox.
	for deadline := time.Now().Add(20 * time.Second); !strings.Contains(r.output(t), "ready"); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the application does not start:\n%s", r.errors())
		}
	}
	if len(processesWith(t, token)) == 0 {
		t.Fatal("the test does not find the processes of the application")
	}
	if err := r.s.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		left := processesWith(t, token)
		if len(left) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("processes of the application are left after Close: %v", left)
		}
	}
}
