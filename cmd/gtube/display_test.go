// SPDX-License-Identifier: GPL-2.0-only

//go:build linux && tube_display

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/rm4n0s/tube/internal/core/storage/storagetest"
	"github.com/rm4n0s/tube/internal/gui"
)

// headless skips the test unless it runs inside scripts/headless.sh: a test never opens a
// window on the desktop of the user. It returns the socket of the headless compositor as a
// path: storagetest.Isolate gives the test a runtime folder of its own, in which the name of
// the socket alone would not be found.
func headless(t *testing.T) (waylandDisplay string) {
	t.Helper()
	if os.Getenv("TUBE_HEADLESS") != "1" || os.Getenv("SWAYSOCK") == "" {
		t.Skip("run it inside the headless compositor: scripts/headless.sh -- go test -tags tube_display ./cmd/gtube/...")
	}
	return filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), os.Getenv("WAYLAND_DISPLAY"))
}

// buildGtube builds the program into a folder of the test.
func buildGtube(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "gtube")
	out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// hasWindow says whether the compositor has a window of gtube.
func hasWindow(t *testing.T) bool {
	t.Helper()
	out, err := exec.Command("swaymsg", "-t", "get_tree").Output()
	if err != nil {
		t.Fatalf("swaymsg: %v", err)
	}
	return bytes.Contains(out, []byte(`"app_id": "`+gui.AppID+`"`))
}

// waitFor polls until done says so, for at most the time given.
func waitFor(t *testing.T, what string, limit time.Duration, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not happen within %v", what, limit)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestTheWindowOpensAndEndsOnASignal(t *testing.T) {
	display := headless(t)
	bin := buildGtube(t)
	tests := []struct {
		name string
		args []string
		sig  syscall.Signal
		// wantStatus is 130 with an application: nothing ran (docs/SPEC.md §20.1).
		wantStatus int
	}{
		{"SIGTERM, with an application", []string{"ping", "-c", "1", "127.0.0.1"}, syscall.SIGTERM, statusInterrupted},
		{"SIGHUP, alone", nil, syscall.SIGHUP, statusOK},
		{"SIGINT, alone", nil, syscall.SIGINT, statusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storagetest.Isolate(t)
			var errOut bytes.Buffer
			cmd := exec.Command(bin, tt.args...)
			cmd.Env = append(os.Environ(), "GLUTTER_RENDERER=soft", "GLUTTER_BACKEND=wayland", "WAYLAND_DISPLAY="+display)
			if len(tt.args) == 0 {
				// gtube alone looks for the programs of PATH: the test gives it an empty one, so
				// that it lists nothing of the machine.
				cmd.Env = append(cmd.Env, "PATH="+t.TempDir())
			}
			cmd.Stderr = &errOut
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			exited := make(chan error, 1)
			ended := make(chan struct{})
			go func() {
				exited <- cmd.Wait()
				close(ended)
			}()
			t.Cleanup(func() {
				// Only when the test failed before the program ended: its whole group.
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			})
			waitFor(t, "the window", 15*time.Second, func() bool {
				select {
				case <-ended:
					t.Fatalf("gtube ended before it had a window; standard error: %s", errOut.String())
				default:
				}
				return hasWindow(t)
			})

			if err := cmd.Process.Signal(tt.sig); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-exited:
				if got := cmd.ProcessState.ExitCode(); got != tt.wantStatus {
					t.Errorf("gtube ended with status %d (%v), want %d; standard error: %s", got, err, tt.wantStatus, errOut.String())
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("gtube did not end within five seconds of %v", tt.sig)
			}
			waitFor(t, "the window to go", 5*time.Second, func() bool { return !hasWindow(t) })
			if text := strings.TrimSpace(errOut.String()); text != "" {
				t.Errorf("gtube wrote on standard error: %s", text)
			}
		})
	}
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

// shot takes a picture of the output of the headless compositor. The folders of the test are
// isolated, so the compositor is named by the path of its socket.
func shot(display, path string) ([]byte, error) {
	cmd := exec.Command("grim", path)
	cmd.Env = append(os.Environ(), "WAYLAND_DISPLAY="+display)
	return cmd.CombinedOutput()
}
