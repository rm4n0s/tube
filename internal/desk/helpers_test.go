// SPDX-License-Identifier: GPL-2.0-only

package desk

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/core/storage"
)

// testTime is the time of the tests' clock.
var testTime = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

// fixedClock is a clock that stands still.
type fixedClock struct{ clock.Clock }

func (fixedClock) Now() time.Time { return testTime }

// The files of the desktop of the tests. Nothing here is of a real machine.
const (
	firefoxEntry = `[Desktop Entry]
Type=Application
Name=Firefox
GenericName=Web Browser
Comment=Browse the Web
Exec=firefox %u
Icon=firefox
Categories=Network;WebBrowser;
Keywords=web;browser;
StartupNotify=true
`
	editorEntry = `[Desktop Entry]
Type=Application
Name=Editor
Exec=nvim %F
Terminal=true
Icon=no-such-icon
`
	hiddenEntry = `[Desktop Entry]
Type=Application
Name=Hidden Settings
Exec=settings-daemon
NoDisplay=true
`
	// An application of Snap: it gets no launcher.
	snapEntry = `[Desktop Entry]
Type=Application
Name=Boxed
Exec=/snap/bin/boxed
`
	// A Flatpak application, as Flatpak exports its entry.
	flatpakEntry = `[Desktop Entry]
Type=Application
Name=Calculator
Exec=flatpak run --branch=stable --command=calc --file-forwarding org.example.Calculator @@u %U @@
X-Flatpak=org.example.Calculator
`
	indexTheme = `[Icon Theme]
Name=Hicolor
Directories=scalable/apps

[scalable/apps]
Size=48
Type=Scalable
MinSize=16
MaxSize=512
`
	firefoxIcon = `<svg xmlns="http://www.w3.org/2000/svg" width="48" height="48" viewBox="0 0 48 48" onload="alert(1)">
  <script>alert(2)</script>
  <circle cx="24" cy="24" r="20" fill="#ff7139"/>
</svg>
`
)

// desktop is a desktop of a test, under a temporary folder, with a desk over it.
type desktop struct {
	root string
	env  map[string]string
	desk *Desk
	// changes counts the calls of a subscriber.
	changes int
}

// file writes a file of the desktop with a mode, and the folders above it.
func (d *desktop) file(t *testing.T, mode os.FileMode, text string, rel ...string) string {
	t.Helper()
	path := filepath.Join(append([]string{d.root}, rel...)...)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

// path is a path below the root of the desktop.
func (d *desktop) path(rel ...string) string {
	return filepath.Join(append([]string{d.root}, rel...)...)
}

// gtube is the path of the gtube of the tests.
func (d *desktop) gtube() string { return d.path("usr", "bin", "gtube") }

// lookup is the environment of the desktop.
func (d *desktop) lookup() storage.Env {
	return func(name string) (string, bool) {
		v, ok := d.env[name]
		return v, ok
	}
}

// open opens a desk over the desktop, for the gtube at the given path.
func (d *desktop) open(t *testing.T, gtube string) *Desk {
	t.Helper()
	dk, err := Open(context.Background(), Options{Env: d.lookup(), Clock: fixedClock{}, Gtube: gtube})
	if err != nil {
		t.Fatal(err)
	}
	return dk
}

// newDesktop makes a desktop with five applications of the menu (Firefox with an icon, an
// editor that wants a terminal, a hidden one, one of Snap, a Flatpak one) and the programs that
// they run,
// curl, tube and gtube in a folder of PATH, and opens a desk over it. Nothing was scanned yet.
func newDesktop(t *testing.T) *desktop {
	t.Helper()
	root := t.TempDir()
	d := &desktop{root: root}
	home := filepath.Join(root, "home", "ada")
	d.env = map[string]string{
		"HOME":               home,
		"PATH":               filepath.Join(root, "usr", "bin") + ":" + filepath.Join(home, ".local", "bin"),
		"XDG_DATA_DIRS":      filepath.Join(root, "usr", "share"),
		"LANG":               "C",
		storage.EnvConfigDir: filepath.Join(root, "config"),
		storage.EnvStateDir:  filepath.Join(root, "state"),
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	d.file(t, 0o644, firefoxEntry, "usr", "share", "applications", "firefox.desktop")
	d.file(t, 0o644, editorEntry, "usr", "share", "applications", "editor.desktop")
	d.file(t, 0o644, hiddenEntry, "usr", "share", "applications", "hidden.desktop")
	d.file(t, 0o644, snapEntry, "usr", "share", "applications", "boxed.desktop")
	d.file(t, 0o644, flatpakEntry, "usr", "share", "applications", "org.example.Calculator.desktop")
	d.file(t, 0o644, indexTheme, "usr", "share", "icons", "hicolor", "index.theme")
	d.file(t, 0o644, firefoxIcon, "usr", "share", "icons", "hicolor", "scalable", "apps", "firefox.svg")
	for _, program := range []string{"firefox", "nvim", "settings-daemon", "flatpak", "curl", "tube", "gtube"} {
		d.file(t, 0o755, "#!/bin/sh\n", "usr", "bin", program)
	}
	d.desk = d.open(t, d.gtube())
	d.desk.Subscribe(func() { d.changes++ })
	return d
}

// scan scans, and fails the test on an error.
func (d *desktop) scan(t *testing.T) {
	t.Helper()
	if err := d.desk.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// install installs a launcher in the menu and in the bin folder, and fails the test on an error.
func (d *desktop) install(t *testing.T, appID, name, menuName string) {
	t.Helper()
	if err := d.desk.Install(context.Background(), appID, Spec{Name: name, MenuName: menuName, InMenu: true, InBin: true}); err != nil {
		t.Fatalf("Install(%s, %s): %v", appID, name, err)
	}
}

// read reads a file of the desktop.
func (d *desktop) read(t *testing.T, rel ...string) string {
	t.Helper()
	data, err := os.ReadFile(d.path(rel...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// tree lists the files below a folder of the desktop, as paths from it, sorted.
func (d *desktop) tree(t *testing.T, rel ...string) []string {
	t.Helper()
	base := d.path(rel...)
	var out []string
	err := filepath.WalkDir(base, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !e.IsDir() {
			r, err := filepath.Rel(base, path)
			if err != nil {
				return err
			}
			out = append(out, r)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}
