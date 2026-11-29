// SPDX-License-Identifier: GPL-2.0-only

//go:build linux && tube_display

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rm4n0s/tube/internal/core/storage/storagetest"
	"github.com/rm4n0s/tube/internal/gui/guitest/wlpointer"
)

// The places of the menu window, which fills the output of the headless compositor
// (scripts/headless.sh, 1000 by 700): the row of the first application, and the button Install
// of its pane (Update, once the launcher is there).
const (
	firstAppX, firstAppY = 200, 263
	installX, installY   = 531, 432
)

// TestGtubePutsAnApplicationInTheMenu is gtube alone, end to end: the real program, in a window
// of the headless compositor, over a desktop of fixtures (scripts/testdata/desktop). A click
// selects the first application, a click on Install makes its launcher: the program, the menu
// entry, the icon with Tube's logo and the record are written into the folders of the test, and
// nowhere else (docs/SPEC.md §21.4, §21.6).
func TestGtubePutsAnApplicationInTheMenu(t *testing.T) {
	display := headless(t)
	bin := buildGtube(t)
	dirs := storagetest.Isolate(t)

	// The desktop of the test: the applications and the icons of the fixture are its data
	// folder, and the programs of the fixture, with the user's folder of programs, its PATH.
	// gtube sees nothing of the machine.
	desktop := os.Getenv("XDG_DATA_DIRS")
	if err := os.CopyFS(desktop, os.DirFS(filepath.Join("..", "..", "scripts", "testdata", "desktop"))); err != nil {
		t.Fatal(err)
	}
	home, dataHome := os.Getenv("HOME"), os.Getenv("XDG_DATA_HOME")
	userBin := filepath.Join(home, ".local", "bin")

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var errOut lockedBuffer
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = append(os.Environ(), "GLUTTER_RENDERER=soft", "GLUTTER_BACKEND=wayland", "WAYLAND_DISPLAY="+display,
		"PATH="+filepath.Join(desktop, "bin")+":"+userBin,
		// The folder of programs is the one of the home folder, which the window shows as
		// "~/.local/bin": the places of its buttons do not depend on the folder of the test.
		"XDG_BIN_HOME=")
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

	// The clicks may come while the window still looks for the applications: they are repeated
	// until the launcher is there. A second click on the row selects it again, and a second
	// click on the button, which is Update by then, installs the same launcher again.
	launcher := filepath.Join(userBin, "tube-globe")
	exists := func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	}
	waitFor(t, "the launcher", 40*time.Second, func() bool {
		if hasEnded() {
			t.Fatalf("gtube ended before it installed; standard error: %s", errOut.String())
		}
		if exists(launcher) {
			return true
		}
		if err := pointer.Click(firstAppX, firstAppY); err != nil {
			t.Fatal(err)
		}
		time.Sleep(700 * time.Millisecond)
		if err := pointer.Click(installX, installY); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		return exists(launcher)
	})
	// The record is written last: with it the install has ended.
	record := filepath.Join(dirs.Config, "launchers", "tube-globe", "record.json")
	waitFor(t, "the record", 10*time.Second, func() bool { return exists(record) })
	if dir := os.Getenv("TUBE_PROOF_DIR"); dir != "" {
		time.Sleep(1500 * time.Millisecond)
		if out, err := shot(display, filepath.Join(dir, "10.6-installed.png")); err != nil {
			t.Errorf("grim: %v\n%s", err, out)
		}
	}

	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	program := filepath.Join(desktop, "bin", "globe")
	if got, want := read(launcher), "exec '"+bin+"' -- '"+program+"' \"$@\"\n"; !strings.HasSuffix(got, want) || !strings.Contains(got, "\n# tube-launcher: tube-globe\n") {
		t.Errorf("the program of the launcher:\n%s\nwant it to end with\n%s", got, want)
	}
	if info, err := os.Stat(launcher); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("the mode of the program of the launcher: %v (%v)", info.Mode(), err)
	}
	entry := read(filepath.Join(dataHome, "applications", "tube-globe.desktop"))
	for _, want := range []string{"Name=Globe (Tube)\n", "Exec=" + launcher + " %u\n", "Icon=tube-globe\n", "X-Tube-Launcher=tube-globe\n", "Terminal=false\n"} {
		if !strings.Contains(entry, want) {
			t.Errorf("the menu entry has no %q:\n%s", want, entry)
		}
	}
	icon := read(filepath.Join(dataHome, "icons", "hicolor", "scalable", "apps", "tube-globe.svg"))
	for _, want := range []string{"<!-- tube-launcher: tube-globe -->", "tube-badge-sky", `fill="#1d4ed8"`} {
		if !strings.Contains(icon, want) {
			t.Errorf("the icon has no %q", want)
		}
	}
	if !strings.Contains(read(record), `"gtube": "`+bin+`"`) {
		t.Errorf("the record does not name the gtube that made the launcher:\n%s", read(record))
	}
	// Nothing else was written: the home folder has the program alone, and the data folder
	// the entry and the icon.
	if got := files(t, home); len(got) != 1 {
		t.Errorf("the files of the home folder: %q", got)
	}
	if got := files(t, dataHome); len(got) != 2 {
		t.Errorf("the files of the data folder: %q", got)
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatalf("gtube did not end within ten seconds of SIGTERM; standard error: %s", errOut.String())
	}
	if got := cmd.ProcessState.ExitCode(); got != statusOK {
		t.Errorf("gtube ended with status %d, want 0; standard error: %s", got, errOut.String())
	}
	if text := strings.TrimSpace(errOut.String()); text != "" {
		t.Errorf("gtube wrote on standard error: %s", text)
	}
	waitFor(t, "the window to go", 5*time.Second, func() bool { return !hasWindow(t) })
}

// files lists the files below a folder, as paths from it.
func files(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !e.IsDir() {
			out = append(out, strings.TrimPrefix(path, dir+string(os.PathSeparator)))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
