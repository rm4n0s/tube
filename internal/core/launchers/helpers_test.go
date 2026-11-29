// SPDX-License-Identifier: GPL-2.0-only

package launchers

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/tube/internal/core/deskapps"
)

var updateGoldens = flag.Bool("update-goldens", false, "write the golden files of testdata again")

// golden compares text with testdata/<name>, or writes the file again with -update-goldens.
func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *updateGoldens {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (make it with -update-goldens)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from the golden file.\n--- want\n%s--- got\n%s", name, want, got)
	}
}

// The applications of the tests, as deskapps.Scan gives them.
var (
	firefox = deskapps.App{
		ID: "firefox.desktop", Kind: deskapps.KindDesktop, Name: "Firefox", GenericName: "Web Browser", Comment: "Browse the Web",
		Keywords: []string{"web", "browser", "internet"}, Categories: []string{"Network", "WebBrowser"}, Icon: "firefox",
		Program: "/usr/bin/firefox", ProgramName: "firefox", FieldCodes: []string{"%u"}, DesktopPath: "/usr/share/applications/firefox.desktop",
		StartupNotify: true, HasStartupNotify: true, StartupWMClass: "firefox",
		Actions: []deskapps.Action{
			{ID: "new-window", Name: "New Window", Program: "/usr/bin/firefox", Args: []string{"--new-window"}, FieldCodes: []string{"%u"}, SameProgram: true},
			{ID: "new-private-window", Name: "New Private Window", Program: "/usr/bin/firefox", Args: []string{"--private-window"}, FieldCodes: []string{"%u"}, SameProgram: true},
			{ID: "profile-manager-window", Name: "Profile Manager", Program: "/usr/bin/firefox", Args: []string{"--ProfileManager"}, SameProgram: true},
		},
	}
	code = deskapps.App{
		ID: "code.desktop", Kind: deskapps.KindDesktop, Name: "Visual Studio Code", Comment: "Code Editing. Redefined.",
		Categories: []string{"TextEditor", "Development", "IDE"}, Program: "/usr/share/code/code", ProgramName: "code",
		Args: []string{"--unity-launch"}, FieldCodes: []string{"%F"}, DesktopPath: "/usr/share/applications/code.desktop",
		StartupNotify: false, HasStartupNotify: true,
		Actions: []deskapps.Action{
			{ID: "new-empty-window", Name: "New Empty Window", Program: "/usr/share/code/code", Args: []string{"--new-window"}, FieldCodes: []string{"%F"}, SameProgram: true},
			{ID: "other", Name: "Another Program", Program: "/usr/bin/other", Args: []string{"--x"}},
			{ID: "bad id;", Name: "An Identifier That Cannot Be Written", Program: "/usr/share/code/code", SameProgram: true},
			{ID: "nameless", Program: "/usr/share/code/code", SameProgram: true},
		},
	}
	// Firefox of Flatpak, as its exported entry is read: flatpak is the program.
	flatFirefox = deskapps.App{
		ID: "org.mozilla.firefox.desktop", Kind: deskapps.KindDesktop, Name: "Firefox", GenericName: "Web Browser", Comment: "Browse the Web",
		Categories: []string{"Network", "WebBrowser"}, Icon: "org.mozilla.firefox",
		Program: "/usr/bin/flatpak", ProgramName: "flatpak", Flatpak: "org.mozilla.firefox",
		Args:       []string{"run", "--branch=stable", "--arch=x86_64", "--command=firefox", "org.mozilla.firefox"},
		FieldCodes: []string{"%u"}, DesktopPath: "/var/lib/flatpak/exports/share/applications/org.mozilla.firefox.desktop",
		StartupNotify: true, HasStartupNotify: true, StartupWMClass: "firefox",
		Actions: []deskapps.Action{
			{ID: "new-private-window", Name: "New Private Window", Program: "/usr/bin/flatpak", Args: []string{"--private-window"}, FieldCodes: []string{"%u"}, SameProgram: true},
			{ID: "shell", Name: "Another Command", Program: "/usr/bin/flatpak", Args: []string{"run", "--command=sh", "org.mozilla.firefox"}},
		},
	}
	curl = deskapps.App{ID: "curl", Kind: deskapps.KindProgram, Name: "curl", Program: "/usr/bin/curl", ProgramName: "curl", Terminal: true}
)

// desktop is a desktop of the test: a home in a temporary folder, with the folders of the
// desktop below it, and a store in a configuration folder beside it.
type desktop struct {
	root  string
	dirs  deskapps.Dirs
	store *Store
}

// newDesktop makes a desktop whose folders do not exist yet.
func newDesktop(t *testing.T) desktop {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dirs, err := deskapps.Resolve(func(name string) (string, bool) {
		if name == "HOME" {
			return filepath.Join(root, "home"), true
		}
		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}
	store := Open(filepath.Join(root, "config"))
	store.Now = func() time.Time { return time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC) }
	return desktop{root: root, dirs: dirs, store: store}
}

// The paths of a launcher's files on the desktop.
func (d desktop) bin(name string) string { return filepath.Join(d.dirs.Bin, name) }
func (d desktop) entry(name string) string {
	return filepath.Join(d.dirs.UserApplications, name+".desktop")
}
func (d desktop) icon(name string) string { return filepath.Join(d.dirs.UserIcons, name+".svg") }
func (d desktop) folder(name string) string {
	return filepath.Join(d.root, "config", "launchers", name)
}

// iconOf is an icon as icons.Compose writes it for the launcher: its first lines name it.
func iconOf(name string) []byte {
	return []byte("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 128 128\">\n  <!-- tube-launcher: " + name + " -->\n  <rect width=\"128\" height=\"128\"/>\n</svg>\n")
}

// spec is a launcher in the menu and in the folder of programs.
func spec(name, menuName string) Spec {
	return Spec{Name: name, MenuName: menuName, InMenu: true, InBin: true, Gtube: "/home/ada/go/bin/gtube"}
}

// install installs a launcher and fails the test on an error.
func (d desktop) install(t *testing.T, app deskapps.App, s Spec) Record {
	t.Helper()
	rec, err := d.store.Install(context.Background(), d.dirs, app, iconOf(s.Name), s)
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	return rec
}

// read reads a file and fails the test when it is not there.
func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// exists says whether something is at path.
func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return err == nil
}

// mode returns the permission bits of what is at path.
func mode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// tree lists every file below root, sorted, without the root.
func tree(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, strings.TrimPrefix(path, root+string(filepath.Separator)))
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return files
}
