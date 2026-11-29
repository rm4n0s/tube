// SPDX-License-Identifier: GPL-2.0-only

package launchers

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/tube/internal/core/deskapps"
	"github.com/rm4n0s/tube/internal/core/errtest"
)

func TestInstallWritesTheLauncher(t *testing.T) {
	d := newDesktop(t)
	rec := d.install(t, firefox, spec("tube-firefox", "Firefox (Tube)"))

	// The program, the desktop entry and the icon, with their modes (docs/SPEC.md §5, §21.4).
	script, err := Script("tube-firefox", "/home/ada/go/bin/gtube", "/usr/bin/firefox", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, d.bin("tube-firefox")); got != string(script) {
		t.Errorf("the program:\n%s", got)
	}
	if got, want := read(t, d.entry("tube-firefox")), entryText(t, spec("tube-firefox", "Firefox (Tube)"), firefox, d.bin("tube-firefox")); got != want {
		t.Errorf("the desktop entry:\n%s\nwant\n%s", got, want)
	}
	if got := read(t, d.icon("tube-firefox")); got != string(iconOf("tube-firefox")) {
		t.Errorf("the icon:\n%s", got)
	}
	modes := map[string]os.FileMode{
		d.bin("tube-firefox"): 0o755, d.entry("tube-firefox"): 0o644, d.icon("tube-firefox"): 0o644,
		d.dirs.Bin: 0o755, d.dirs.UserApplications: 0o755, d.dirs.UserIcons: 0o755, filepath.Dir(d.dirs.UserIcons): 0o755,
		d.folder("tube-firefox"): 0o700, filepath.Dir(d.folder("tube-firefox")): 0o700,
		filepath.Join(d.folder("tube-firefox"), "record.json"): 0o600,
	}
	for path, want := range modes {
		if got := mode(t, path); got != want {
			t.Errorf("%s has mode %o, want %o", path, got, want)
		}
	}

	// The record, as it is returned and as it is read back.
	want := Record{
		Version: 1, Name: "tube-firefox", MenuName: "Firefox (Tube)", Created: time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC),
		App:   RecordApp{Kind: AppDesktop, ID: "firefox.desktop", Program: "/usr/bin/firefox"},
		Gtube: "/home/ada/go/bin/gtube", InMenu: true, InBin: true,
	}
	if len(rec.Files) != 3 || rec.Files[0].Path != d.bin("tube-firefox") || rec.Files[1].Path != d.icon("tube-firefox") || rec.Files[2].Path != d.entry("tube-firefox") {
		t.Fatalf("the files of the record: %+v", rec.Files)
	}
	for _, f := range rec.Files {
		if len(f.SHA256) != 64 {
			t.Errorf("the hash of %s = %q", f.Path, f.SHA256)
		}
	}
	want.Files = rec.Files
	if !reflect.DeepEqual(rec, want) {
		t.Errorf("the record:\n got %+v\nwant %+v", rec, want)
	}
	list, err := d.store.List(context.Background())
	if err != nil || len(list) != 1 || !reflect.DeepEqual(list[0], want) {
		t.Errorf("List = %+v, %v", list, err)
	}
	// The record's file has the keys of docs/SPEC.md §21.4 and no other.
	var keys map[string]any
	if err := json.Unmarshal([]byte(read(t, filepath.Join(d.folder("tube-firefox"), "record.json"))), &keys); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"version", "name", "menu_name", "created", "app", "gtube", "in_menu", "in_bin", "files"} {
		if _, ok := keys[key]; !ok {
			t.Errorf("the record has no %q", key)
		}
	}
	if len(keys) != 9 || keys["created"] != "2026-11-29T10:00:00Z" {
		t.Errorf("the record's file: %v", keys)
	}
	// Nothing else was written anywhere.
	wantTree := []string{
		"config/launchers/tube-firefox/record.json", "home/.local/bin/tube-firefox",
		"home/.local/share/applications/tube-firefox.desktop", "home/.local/share/icons/hicolor/scalable/apps/tube-firefox.svg",
	}
	if got := tree(t, d.root); !reflect.DeepEqual(got, wantTree) {
		t.Errorf("the files:\n got %q\nwant %q", got, wantTree)
	}
}

// Where the launcher's files are, by the two marks of the window.
func TestInstallWhere(t *testing.T) {
	tests := []struct {
		name          string
		inMenu, inBin bool
		want          []string
		exec          string
	}{
		{"only in the folder of programs", false, true, []string{"config/launchers/tube-code/record.json", "home/.local/bin/tube-code"}, ""},
		{"only in the menu: the program is in Tube's folder", true, false, []string{
			"config/launchers/tube-code/launcher", "config/launchers/tube-code/record.json",
			"home/.local/share/applications/tube-code.desktop", "home/.local/share/icons/hicolor/scalable/apps/tube-code.svg",
		}, "config/launchers/tube-code/launcher"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newDesktop(t)
			s := spec("tube-code", "Visual Studio Code (Tube)")
			s.InMenu, s.InBin = tt.inMenu, tt.inBin
			rec := d.install(t, code, s)
			if got := tree(t, d.root); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("the files:\n got %q\nwant %q", got, tt.want)
			}
			if rec.InMenu != tt.inMenu || rec.InBin != tt.inBin || len(rec.Files) != len(tt.want)-1 {
				t.Errorf("the record: %+v", rec)
			}
			if tt.exec != "" {
				program := filepath.Join(d.root, tt.exec)
				if got := mode(t, program); got != 0o700 {
					t.Errorf("the program in Tube's folder has mode %o", got)
				}
				if entry := read(t, d.entry("tube-code")); !strings.Contains(entry, "\nExec="+program+" %F\n") {
					t.Errorf("the entry does not run the program of Tube's folder:\n%s", entry)
				}
				if script := read(t, program); !strings.Contains(script, "exec '/home/ada/go/bin/gtube' -- '/usr/share/code/code' '--unity-launch' \"$@\"\n") {
					t.Errorf("the program:\n%s", script)
				}
			}
		})
	}
}

// A program of PATH is recorded as one.
func TestInstallAProgramOfPath(t *testing.T) {
	d := newDesktop(t)
	rec := d.install(t, curl, spec("tube-curl", "curl (Tube)"))
	if rec.App != (RecordApp{Kind: AppProgram, ID: "curl", Program: "/usr/bin/curl"}) {
		t.Errorf("the application of the record: %+v", rec.App)
	}
}

// A launcher of a Flatpak application runs flatpak with the application, and its record names
// the application of Flatpak.
func TestInstallAFlatpakApplication(t *testing.T) {
	d := newDesktop(t)
	rec := d.install(t, flatFirefox, spec("tube-firefox", "Firefox (Tube)"))
	want := RecordApp{Kind: AppDesktop, ID: "org.mozilla.firefox.desktop", Program: "/usr/bin/flatpak", Flatpak: "org.mozilla.firefox"}
	if rec.App != want {
		t.Errorf("the application of the record: %+v, want %+v", rec.App, want)
	}
	golden(t, "flatpak-firefox.sh.golden", []byte(read(t, d.bin("tube-firefox"))))
	// The record is read back as it was written.
	list, err := d.store.List(context.Background())
	if err != nil || len(list) != 1 || list[0].App != want {
		t.Errorf("List = %+v, %v", list, err)
	}
}

// A folder of the desktop that exists keeps its mode, whatever it is (docs/SPEC.md §5).
func TestInstallDoesNotChangeAFolderThatExists(t *testing.T) {
	d := newDesktop(t)
	for _, dir := range []string{d.dirs.Bin, d.dirs.UserApplications} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	d.install(t, firefox, spec("tube-firefox", "Firefox (Tube)"))
	for _, dir := range []string{d.dirs.Bin, d.dirs.UserApplications} {
		if got := mode(t, dir); got != 0o700 {
			t.Errorf("%s was changed to %o", dir, got)
		}
	}
}

// gtube never writes over a file that it did not make (docs/SPEC.md §21.4): the install stops
// before anything is written, and names the file.
func TestInstallNeverWritesOverAFileOfSomeoneElse(t *testing.T) {
	otherLauncher, err := Script("tube-firefox-2", "/g", "/p", nil)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		path func(d desktop) string
		make func(t *testing.T, path string)
	}{
		{"a program of the user", desktop.binFirefox, fileWith("#!/bin/sh\necho mine\n")},
		{"a desktop entry of the user", desktop.entryFirefox, fileWith("[Desktop Entry]\nType=Application\nName=Mine\nExec=mine\n")},
		{"an icon of the user", desktop.iconFirefox, fileWith("<svg xmlns=\"http://www.w3.org/2000/svg\"/>\n")},
		{"an empty file", desktop.binFirefox, fileWith("")},
		{"the launcher of another name", desktop.binFirefox, fileWith(string(otherLauncher))},
		{"a file that names the launcher too late", desktop.binFirefox, fileWith("#!/bin/sh\n" + strings.Repeat("# filler\n", 200) + "# tube-launcher: tube-firefox\n")},
		{"a file that only mentions the name", desktop.binFirefox, fileWith("#!/bin/sh\necho '# tube-launcher: tube-firefox'\n")},
		{"a folder", desktop.entryFirefox, func(t *testing.T, path string) {
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatal(err)
			}
		}},
		{"a link to a launcher of gtube", desktop.binFirefox, func(t *testing.T, path string) {
			real := filepath.Join(filepath.Dir(path), "real")
			script, err := Script("tube-firefox", "/g", "/p", nil)
			if err != nil {
				t.Fatal(err)
			}
			fileWith(string(script))(t, real)
			if err := os.Symlink(real, path); err != nil {
				t.Fatal(err)
			}
		}},
		{"a file that cannot be read", desktop.iconFirefox, func(t *testing.T, path string) {
			fileWith(string(iconOf("tube-firefox")))(t, path)
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.name == "a file that cannot be read" && os.Getuid() == 0 {
				t.Skip("root reads every file")
			}
			d := newDesktop(t)
			path := tt.path(d)
			tt.make(t, path)
			before := tree(t, d.root)
			info, err := os.Lstat(path)
			if err != nil {
				t.Fatal(err)
			}
			_, err = d.store.Install(context.Background(), d.dirs, firefox, iconOf("tube-firefox"), spec("tube-firefox", "Firefox (Tube)"))
			meta := errtest.Route(t, err, "Store.Install.LauncherFileExists")
			if meta["path"] != path {
				t.Errorf("the error names %v, want %s", meta["path"], path)
			}
			if after := tree(t, d.root); !reflect.DeepEqual(after, before) {
				t.Errorf("something was written:\n before %q\n after  %q", before, after)
			}
			if now, err := os.Lstat(path); err != nil || now.ModTime() != info.ModTime() || now.Size() != info.Size() || now.Mode() != info.Mode() {
				t.Errorf("the file of someone else was touched: %v, %v", now, err)
			}
			if list, err := d.store.List(context.Background()); err != nil || len(list) != 0 {
				t.Errorf("a launcher is listed: %+v, %v", list, err)
			}
		})
	}
}

func (d desktop) binFirefox() string   { return d.bin("tube-firefox") }
func (d desktop) entryFirefox() string { return d.entry("tube-firefox") }
func (d desktop) iconFirefox() string  { return d.icon("tube-firefox") }

// fileWith makes a file with a content, and its folders.
func fileWith(content string) func(t *testing.T, path string) {
	return func(t *testing.T, path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// An update is an install over the launcher's own files: a new path of gtube, another menu name,
// and the files that the launcher no longer has are removed. The day it was made stays.
func TestInstallAgainIsAnUpdate(t *testing.T) {
	d := newDesktop(t)
	first := d.install(t, firefox, spec("tube-firefox", "Firefox (Tube)"))

	d.store.Now = func() time.Time { return time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) }
	s := spec("tube-firefox", "Firefox through the VPN")
	s.Gtube = "/usr/local/bin/gtube"
	second := d.install(t, firefox, s)
	if !second.Created.Equal(first.Created) || second.MenuName != "Firefox through the VPN" || second.Gtube != "/usr/local/bin/gtube" {
		t.Errorf("the record after the update: %+v", second)
	}
	if script := read(t, d.bin("tube-firefox")); !strings.Contains(script, "exec '/usr/local/bin/gtube' -- '/usr/bin/firefox'") {
		t.Errorf("the program after the update:\n%s", script)
	}
	if entry := read(t, d.entry("tube-firefox")); !strings.Contains(entry, "\nName=Firefox through the VPN\n") {
		t.Errorf("the entry after the update:\n%s", entry)
	}

	// Out of the menu: the entry and the icon go, the program stays.
	s.InMenu = false
	third := d.install(t, firefox, s)
	want := []string{"config/launchers/tube-firefox/record.json", "home/.local/bin/tube-firefox"}
	if got := tree(t, d.root); !reflect.DeepEqual(got, want) || len(third.Files) != 1 {
		t.Errorf("the files after leaving the menu: %q, %+v", got, third.Files)
	}

	// Back in the menu, out of the folder of programs: the program moves into Tube's folder.
	s.InMenu, s.InBin = true, false
	d.install(t, firefox, s)
	want = []string{
		"config/launchers/tube-firefox/launcher", "config/launchers/tube-firefox/record.json",
		"home/.local/share/applications/tube-firefox.desktop", "home/.local/share/icons/hicolor/scalable/apps/tube-firefox.svg",
	}
	if got := tree(t, d.root); !reflect.DeepEqual(got, want) {
		t.Errorf("the files after leaving the folder of programs: %q", got)
	}

	// A file of the earlier install that the user made their own is not removed by an update.
	s.InMenu, s.InBin = true, true
	d.install(t, firefox, s)
	fileWith("[Desktop Entry]\nName=Mine now\n")(t, d.entry("tube-firefox"))
	s.InMenu = false
	d.install(t, firefox, s)
	if got := read(t, d.entry("tube-firefox")); got != "[Desktop Entry]\nName=Mine now\n" {
		t.Errorf("a file that is no longer gtube's was changed: %q", got)
	}
}

func TestInstallRefuses(t *testing.T) {
	snap := firefox
	snap.Unsupported = deskapps.SnapNotSupported
	relative := firefox
	relative.Program = "firefox"
	hostile := firefox
	hostile.Args = []string{"line\nbreak"}
	badValue := firefox
	badValue.Comment = "esc\x1b"
	tests := []struct {
		name  string
		app   deskapps.App
		spec  func(s *Spec)
		icon  []byte
		route string
	}{
		{"a name that is no launcher name", firefox, func(s *Spec) { s.Name = "../evil" }, nil, "Store.Install->CheckName.LauncherNameInvalid"},
		{"a menu name that is none", firefox, func(s *Spec) { s.MenuName = "" }, nil, "Store.Install->CheckMenuName.LauncherMenuNameInvalid"},
		{"an application of Snap", snap, func(*Spec) {}, nil, "Store.Install.LauncherUnsupported"},
		{"neither in the menu nor in the folder of programs", firefox, func(s *Spec) { s.InMenu, s.InBin = false, false }, nil, "Store.Install.LauncherNowhere"},
		{"a path of gtube that is not absolute", firefox, func(s *Spec) { s.Gtube = "gtube" }, nil, "Store.Install.LauncherPathInvalid"},
		{"a program that is not absolute", relative, func(*Spec) {}, nil, "Store.Install.LauncherPathInvalid"},
		{"an argument with a line break", hostile, func(*Spec) {}, nil, "Store.Install->Script.LauncherWordInvalid"},
		{"an icon of another launcher", firefox, func(*Spec) {}, iconOf("tube-other"), "Store.Install.LauncherIconUnmarked"},
		{"no icon", firefox, func(*Spec) {}, []byte{}, "Store.Install.LauncherIconUnmarked"},
		{"a value that the entry cannot hold", badValue, func(*Spec) {}, nil, "Store.Install->Entry->"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newDesktop(t)
			s := spec("tube-firefox", "Firefox (Tube)")
			tt.spec(&s)
			icon := tt.icon
			if icon == nil {
				icon = iconOf("tube-firefox")
			}
			rec, err := d.store.Install(context.Background(), d.dirs, tt.app, icon, s)
			errtest.Route(t, err, tt.route)
			if !reflect.DeepEqual(rec, Record{}) {
				t.Errorf("a record with the error: %+v", rec)
			}
			if got := tree(t, d.root); len(got) != 0 {
				t.Errorf("something was written: %q", got)
			}
		})
	}
}

// When a write fails in the middle, the files that this install made are removed, and a file
// that was there before stays.
func TestInstallLeavesNothingAfterAFailure(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes into every folder")
	}
	t.Run("the folder of the desktop entries cannot be written", func(t *testing.T) {
		d := newDesktop(t)
		if err := os.MkdirAll(d.dirs.UserApplications, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(d.dirs.UserApplications, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(d.dirs.UserApplications, 0o755) })
		_, err := d.store.Install(context.Background(), d.dirs, firefox, iconOf("tube-firefox"), spec("tube-firefox", "Firefox (Tube)"))
		errtest.Route(t, err, "Store.Install->writeTarget->", "StorageWriteCreateFailed")
		if got := tree(t, d.root); len(got) != 0 {
			t.Errorf("files were left: %q", got)
		}
		if list, err := d.store.List(context.Background()); err != nil || len(list) != 1 || list[0].Broken != "The launcher has no record." {
			t.Errorf("List = %+v, %v", list, err)
		}
	})
	t.Run("an update that fails keeps the files of the launcher", func(t *testing.T) {
		d := newDesktop(t)
		d.install(t, firefox, spec("tube-firefox", "Firefox (Tube)"))
		before := tree(t, d.root)
		if err := os.Chmod(d.dirs.UserApplications, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(d.dirs.UserApplications, 0o755) })
		_, err := d.store.Install(context.Background(), d.dirs, firefox, iconOf("tube-firefox"), spec("tube-firefox", "Another Name"))
		errtest.Route(t, err, "Store.Install->writeTarget->", "StorageWriteCreateFailed")
		if got := tree(t, d.root); !reflect.DeepEqual(got, before) {
			t.Errorf("the files after the failed update: %q, before: %q", got, before)
		}
	})
	t.Run("a folder of the desktop cannot be made", func(t *testing.T) {
		d := newDesktop(t)
		if err := os.MkdirAll(filepath.Join(d.root, "home", ".local"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(d.root, "home", ".local"), 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(d.root, "home", ".local"), 0o755) })
		_, err := d.store.Install(context.Background(), d.dirs, firefox, iconOf("tube-firefox"), spec("tube-firefox", "Firefox (Tube)"))
		errtest.Route(t, err, "Store.Install->writeTarget->makeDesktopDir.LauncherFolderFailed")
		if got := tree(t, d.root); len(got) != 0 {
			t.Errorf("files were left: %q", got)
		}
	})
	t.Run("the time of the folder of the icon theme cannot be set", func(t *testing.T) {
		d := newDesktop(t)
		// A folder that is not there: the icon itself is written into UserIcons.
		d.dirs.UserIconTheme = filepath.Join(d.root, "no-such-folder")
		_, err := d.store.Install(context.Background(), d.dirs, firefox, iconOf("tube-firefox"), spec("tube-firefox", "Firefox (Tube)"))
		errtest.Route(t, err, "Store.Install->touchIconTheme.LauncherIconThemeFailed")
		if got := tree(t, d.root); len(got) != 0 {
			t.Errorf("files were left: %q", got)
		}
	})
	t.Run("the record cannot be written", func(t *testing.T) {
		d := newDesktop(t)
		d.store.Now = func() time.Time { return time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) }
		_, err := d.store.Install(context.Background(), d.dirs, firefox, iconOf("tube-firefox"), spec("tube-firefox", "Firefox (Tube)"))
		errtest.Route(t, err, "Store.Install->Store.write.LauncherRecordEncodeFailed")
		if got := tree(t, d.root); len(got) != 0 {
			t.Errorf("files were left: %q", got)
		}
	})
	t.Run("a context that has ended", func(t *testing.T) {
		d := newDesktop(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := d.store.Install(ctx, d.dirs, firefox, iconOf("tube-firefox"), spec("tube-firefox", "Firefox (Tube)"))
		errtest.Route(t, err, "Store.Install->", "StorageEnsureCancelled")
		if got := tree(t, d.root); len(got) != 0 {
			t.Errorf("files were left: %q", got)
		}
	})
}

// The desktops look into the user's folder of the hicolor theme again only when its time of
// change changes, so every install and remove of an icon sets it (docs/SPEC.md §21.4); what has no
// icon leaves it.
func TestInstallAndRemoveTouchTheIconTheme(t *testing.T) {
	binOnly := spec("tube-firefox", "Firefox (Tube)")
	binOnly.InMenu = false
	tests := []struct {
		name    string
		before  func(t *testing.T, d desktop) Record
		action  func(t *testing.T, d desktop, rec Record)
		touched bool
	}{
		{
			name:    "an install in the menu",
			action:  func(t *testing.T, d desktop, _ Record) { d.install(t, firefox, spec("tube-firefox", "Firefox (Tube)")) },
			touched: true,
		},
		{
			name:   "an install in the bin folder only",
			action: func(t *testing.T, d desktop, _ Record) { d.install(t, firefox, binOnly) },
		},
		{
			name: "an update that takes the launcher out of the menu",
			before: func(t *testing.T, d desktop) Record {
				return d.install(t, firefox, spec("tube-firefox", "Firefox (Tube)"))
			},
			action:  func(t *testing.T, d desktop, _ Record) { d.install(t, firefox, binOnly) },
			touched: true,
		},
		{
			name: "a remove of a launcher in the menu",
			before: func(t *testing.T, d desktop) Record {
				return d.install(t, firefox, spec("tube-firefox", "Firefox (Tube)"))
			},
			action: func(t *testing.T, d desktop, rec Record) {
				if _, err := d.store.Remove(context.Background(), d.dirs, rec); err != nil {
					t.Fatal(err)
				}
			},
			touched: true,
		},
		{
			name:   "a remove of a launcher in the bin folder only",
			before: func(t *testing.T, d desktop) Record { return d.install(t, firefox, binOnly) },
			action: func(t *testing.T, d desktop, rec Record) {
				if _, err := d.store.Remove(context.Background(), d.dirs, rec); err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newDesktop(t)
			var rec Record
			if tt.before != nil {
				rec = tt.before(t, d)
			}
			if err := os.MkdirAll(d.dirs.UserIcons, 0o755); err != nil {
				t.Fatal(err)
			}
			old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
			if err := os.Chtimes(d.dirs.UserIconTheme, old, old); err != nil {
				t.Fatal(err)
			}
			tt.action(t, d, rec)
			info, err := os.Stat(d.dirs.UserIconTheme)
			if err != nil {
				t.Fatal(err)
			}
			if touched := !info.ModTime().Equal(old); touched != tt.touched {
				t.Errorf("the folder of the theme was touched: %v, want %v (its time: %v)", touched, tt.touched, info.ModTime())
			}
		})
	}
}
