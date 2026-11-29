// SPDX-License-Identifier: GPL-2.0-only

//go:build linux && tube_server && tube_display

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/core/profiles"
	"github.com/rm4n0s/tube/internal/core/storage/storagetest"
	"github.com/rm4n0s/tube/internal/core/vpn/vpntest"
	"github.com/rm4n0s/tube/internal/gui/guitest/wlpointer"
)

// The row of the first profile in gtube's window, which fills the output of the headless
// compositor (scripts/headless.sh): the place of the double click.
const (
	firstRowX = 300
	firstRowY = 90
)

// lockedBuffer is a buffer that the program writes while the test reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// commandLines are the command lines of the other processes, their arguments joined by a space.
func commandLines() []string {
	var lines []string
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	self := strconv.Itoa(os.Getpid())
	for _, e := range entries {
		if e.Name() == self {
			continue
		}
		cmdline, err := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline"))
		if err == nil && len(cmdline) > 0 {
			lines = append(lines, strings.Join(strings.Split(strings.TrimRight(string(cmdline), "\x00"), "\x00"), " "))
		}
	}
	return lines
}

// running counts the processes whose program is the one named: by its name, or by its path.
func running(program string) int {
	n := 0
	for _, line := range commandLines() {
		if arg0, _, _ := strings.Cut(line, " "); arg0 == program || filepath.Base(arg0) == program {
			n++
		}
	}
	return n
}

// mentioning counts the processes whose command line has the text.
func mentioning(text string) int {
	n := 0
	for _, line := range commandLines() {
		if strings.Contains(line, text) {
			n++
		}
	}
	return n
}

// shot takes a picture of the output of the headless compositor. The folders of the test are
// isolated, so the compositor is named by the path of its socket.
func shot(display, path string) ([]byte, error) {
	cmd := exec.Command("grim", path)
	cmd.Env = append(os.Environ(), "WAYLAND_DISPLAY="+display)
	return cmd.CombinedOutput()
}

// outputSize is the size of the output of the headless compositor.
func outputSize(t *testing.T) (width, height int) {
	t.Helper()
	out, err := exec.Command("swaymsg", "-t", "get_outputs").Output()
	if err != nil {
		t.Fatalf("swaymsg: %v", err)
	}
	var outputs []struct {
		Mode struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"current_mode"`
	}
	if err := json.Unmarshal(out, &outputs); err != nil || len(outputs) != 1 || outputs[0].Mode.Width == 0 {
		t.Fatalf("the outputs of the compositor are %s (%v)", out, err)
	}
	return outputs[0].Mode.Width, outputs[0].Mode.Height
}

// TestGtubeRunsAnApplicationThroughTheVPN is gtube end to end: the real program, in a window of
// the headless compositor, against an OpenVPN server on the loopback of the private namespace.
// The profile is selected with a double click; ping reaches the server's address inside the
// tunnel, which nothing reaches outside it; gtube ends with ping, with its status, and leaves
// no process (docs/SPEC.md §20.1, §20.6). It runs under scripts/vpn-ns.sh and
// scripts/headless.sh together.
func TestGtubeRunsAnApplicationThroughTheVPN(t *testing.T) {
	display := headless(t)
	if _, err := exec.LookPath("ping"); err != nil {
		t.Skip("ping is not installed")
	}
	bin := buildGtube(t)
	server := vpntest.StartServer(t, vpntest.ServerOptions{})
	dirs := storagetest.Isolate(t)
	store := profiles.NewStore(dirs.Config, clock.System())
	if _, err := store.Add(context.Background(), server.ProfilePath(), "test", profiles.AddOptions{}); err != nil {
		t.Fatal(err)
	}

	// Five pings, a second apart: long enough to look at the run screen, short enough for a test.
	target := server.TunnelAddr().String()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var errOut lockedBuffer
	cmd := exec.CommandContext(ctx, bin, "ping", "-c", "5", "-W", "2", target)
	cmd.Env = append(os.Environ(), "GLUTTER_RENDERER=soft", "GLUTTER_BACKEND=wayland", "WAYLAND_DISPLAY="+display)
	cmd.Stderr = &errOut
	cmd.WaitDelay = 10 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		// The status says how it ended.
		_ = cmd.Wait()
		close(ended)
	}()
	t.Cleanup(func() {
		// Only when the test failed before the program ended: its whole group.
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-ended
	})
	hasEnded := func() bool {
		select {
		case <-ended:
			return true
		default:
			return false
		}
	}
	waitFor(t, "the window", 20*time.Second, func() bool {
		if hasEnded() {
			t.Fatalf("gtube ended before it had a window; standard error: %s", errOut.String())
		}
		return hasWindow(t)
	})

	// The compositor has no input device: the test gives it a virtual pointer, whose clicks the
	// window gets as those of a mouse.
	width, height := outputSize(t)
	pointer, err := wlpointer.Open(ctx, display, width, height)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := pointer.Close(); err != nil {
			t.Error(err)
		}
	}()
	// The double click on the profile connects and runs ping. The window may still be reading
	// the profiles when it comes: it is repeated until ping runs.
	pinging := func() bool { return running("ping") > 0 }
	t.Cleanup(func() {
		// What a failure needs to be understood: the log of Tube, and the server's.
		if t.Failed() {
			log, _ := os.ReadFile(filepath.Join(dirs.State, "tube.log"))
			t.Logf("the log of Tube:\n%s\nthe server's log:\n%s", log, server.Log())
		}
	})
	waitFor(t, "ping to run through the VPN", 40*time.Second, func() bool {
		if hasEnded() {
			t.Fatalf("gtube ended before ping ran; standard error: %s\nthe server's log:\n%s", errOut.String(), server.Log())
		}
		if pinging() {
			return true
		}
		if err := pointer.DoubleClick(firstRowX, firstRowY); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		return pinging()
	})
	// The proof of the step is a picture of the run screen while ping runs.
	if dir := os.Getenv("TUBE_PROOF_DIR"); dir != "" {
		time.Sleep(1500 * time.Millisecond)
		if out, err := shot(display, filepath.Join(dir, "9.6-run.png")); err != nil {
			t.Errorf("grim: %v\n%s", err, out)
		}
	}

	select {
	case <-ended:
	case <-time.After(30 * time.Second):
		t.Fatalf("gtube did not end with ping; standard error: %s", errOut.String())
	}
	if got := cmd.ProcessState.ExitCode(); got != 0 {
		t.Errorf("gtube ended with status %d, want ping's 0; standard error: %s\nthe server's log:\n%s", got, errOut.String(), server.Log())
	}
	if text := strings.TrimSpace(errOut.String()); text != "" {
		t.Errorf("gtube wrote on standard error: %s", text)
	}
	waitFor(t, "the window to go", 5*time.Second, func() bool { return !hasWindow(t) })
	// Nothing of the run is left: no gtube, no keeper of the namespace, no ping.
	waitFor(t, "the processes of the run to end", 5*time.Second, func() bool {
		return mentioning(bin) == 0 && running("ping") == 0 && running("tube-keeper") == 0
	})
	// The log has the run, and no line of the windows that failed.
	log, err := os.ReadFile(filepath.Join(dirs.State, "tube.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), `"msg":"tube ended"`) {
		t.Errorf("the log does not have the end of the run:\n%s", log)
	}
}
