// SPDX-License-Identifier: GPL-2.0-only

package desk

import (
	"bytes"
	"context"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/tube/internal/core/errtest"
)

// names are the names of applications.
func names(apps []App) []string {
	var out []string
	for _, a := range apps {
		out = append(out, a.Name)
	}
	return out
}

func TestScanAndSnapshot(t *testing.T) {
	d := newDesktop(t)
	before := d.desk.Snapshot()
	if !reflect.DeepEqual(before, Snapshot{Bin: "~/.local/bin", BinInPath: true}) {
		t.Errorf("the snapshot before a scan = %+v", before)
	}

	d.scan(t)
	bin := d.path("usr", "bin")
	want := Snapshot{
		Scanned: true, Bin: "~/.local/bin", BinInPath: true,
		Apps: []App{
			{ID: "boxed.desktop", Name: "Boxed", Program: "/snap/bin/boxed", ProgramName: "boxed", Unsupported: "Snap applications are not supported"},
			// A Flatpak application: its program is flatpak, and its ID of Flatpak names it.
			{ID: "org.example.Calculator.desktop", Name: "Calculator", Program: bin + "/flatpak", ProgramName: "flatpak", Flatpak: "org.example.Calculator"},
			{ID: "program/curl", Kind: KindProgram, Name: "curl", Program: bin + "/curl", ProgramName: "curl"},
			{ID: "editor.desktop", Name: "Editor", Program: bin + "/nvim", ProgramName: "nvim", Terminal: true},
			{ID: "firefox.desktop", Name: "Firefox", Program: bin + "/firefox", ProgramName: "firefox"},
			// flatpak itself is still a program of PATH, whatever applications it runs.
			{ID: "program/flatpak", Kind: KindProgram, Name: "flatpak", Program: bin + "/flatpak", ProgramName: "flatpak"},
			{ID: "hidden.desktop", Name: "Hidden Settings", Program: bin + "/settings-daemon", ProgramName: "settings-daemon", Hidden: true},
		},
	}
	if got := d.desk.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("the snapshot after the scan:\n got %+v\nwant %+v", got, want)
	}
	if d.changes != 1 {
		t.Errorf("the subscriber was called %d times, want 1", d.changes)
	}
}

func TestSnapshotOfABinFolderOutsidePath(t *testing.T) {
	d := newDesktop(t)
	d.env["PATH"] = d.path("usr", "bin")
	d.env["XDG_BIN_HOME"] = d.path("opt", "my bin")
	got := d.open(t, d.gtube()).Snapshot()
	if got.Bin != d.path("opt", "my bin") || got.BinInPath {
		t.Errorf("Bin = %q, BinInPath = %v", got.Bin, got.BinInPath)
	}
}

func TestSearch(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	tests := []struct {
		name   string
		text   string
		filter Filter
		hidden bool
		want   []string
	}{
		{"everything: the menu first, then the programs", "", FilterAll, false, []string{"Boxed", "Calculator", "Editor", "Firefox", "curl", "flatpak"}},
		{"with the hidden ones", "", FilterAll, true, []string{"Boxed", "Calculator", "Editor", "Firefox", "Hidden Settings", "curl", "flatpak"}},
		{"the applications of the menu", "", FilterMenu, false, []string{"Boxed", "Calculator", "Editor", "Firefox"}},
		{"the programs", "", FilterPrograms, false, []string{"curl", "flatpak"}},
		{"by name, without case", "FIRE", FilterAll, false, []string{"Firefox"}},
		{"by the program's name", "nvim", FilterAll, false, []string{"Editor"}},
		{"by a keyword", "browser", FilterAll, false, []string{"Firefox"}},
		{"nothing", "zzz", FilterAll, true, nil},
		{"a filter that leaves the match out", "fire", FilterPrograms, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := names(d.desk.Search(tt.text, tt.filter, tt.hidden)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Search = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestInstallUpdateAndRemove(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	ctx := context.Background()

	if name, menuName := d.desk.Defaults("firefox.desktop"); name != "tube-firefox" || menuName != "Firefox (Tube)" {
		t.Errorf("Defaults = %q, %q", name, menuName)
	}
	d.install(t, "firefox.desktop", "tube-firefox", "Firefox (Tube)")

	home := []string{"home", "ada"}
	wantFiles := []string{
		".local/bin/tube-firefox", ".local/share/applications/tube-firefox.desktop",
		".local/share/icons/hicolor/scalable/apps/tube-firefox.svg",
	}
	if got := d.tree(t, home...); !reflect.DeepEqual(got, wantFiles) {
		t.Errorf("the files of the home folder: %q", got)
	}
	if got := d.tree(t, "config"); !reflect.DeepEqual(got, []string{"launchers/tube-firefox/record.json"}) {
		t.Errorf("the files of the configuration folder: %q", got)
	}
	program := d.read(t, "home", "ada", ".local", "bin", "tube-firefox")
	if want := "exec '" + d.gtube() + "' -- '" + d.path("usr", "bin", "firefox") + "' \"$@\"\n"; !strings.HasSuffix(program, want) {
		t.Errorf("the program of the launcher:\n%s\nwant it to end with\n%s", program, want)
	}
	icon := d.read(t, "home", "ada", ".local", "share", "icons", "hicolor", "scalable", "apps", "tube-firefox.svg")
	for _, want := range []string{"<!-- tube-launcher: tube-firefox -->", "tube-badge-sky", `fill="#ff7139"`} {
		if !strings.Contains(icon, want) {
			t.Errorf("the icon has no %q", want)
		}
	}
	if strings.Contains(icon, "script") || strings.Contains(icon, "onload") {
		t.Error("the icon kept a script of the application's icon")
	}
	if record := d.read(t, "config", "launchers", "tube-firefox", "record.json"); !strings.Contains(record, `"created": "2026-11-29T10:00:00Z"`) {
		t.Errorf("the record does not have the time of the desk's clock:\n%s", record)
	}

	firefox := Launcher{Name: "tube-firefox", MenuName: "Firefox (Tube)", AppID: "firefox.desktop", Program: d.path("usr", "bin", "firefox"), InMenu: true, InBin: true}
	snap := d.desk.Snapshot()
	if !reflect.DeepEqual(snap.Launchers, []Launcher{firefox}) {
		t.Errorf("the launchers: %+v", snap.Launchers)
	}
	for _, a := range snap.Apps {
		want := []string(nil)
		if a.ID == "firefox.desktop" {
			want = []string{"tube-firefox"}
		}
		if !reflect.DeepEqual(a.Launchers, want) {
			t.Errorf("the launchers of %s: %q", a.ID, a.Launchers)
		}
	}
	if got := d.desk.Search("fire", FilterAll, false); len(got) != 1 || !reflect.DeepEqual(got[0].Launchers, []string{"tube-firefox"}) {
		t.Errorf("the search does not mark the application: %+v", got)
	}
	if d.changes != 2 {
		t.Errorf("the subscriber was called %d times, want 2", d.changes)
	}
	// The next launcher of the application gets another name.
	if name, _ := d.desk.Defaults("firefox.desktop"); name != "tube-firefox-2" {
		t.Errorf("the default name with a launcher = %q", name)
	}

	// A scan does not take the launcher for an application.
	d.scan(t)
	if got := names(d.desk.Search("", FilterAll, true)); !reflect.DeepEqual(got, []string{"Boxed", "Calculator", "Editor", "Firefox", "Hidden Settings", "curl", "flatpak"}) {
		t.Errorf("the applications after a scan with a launcher: %q", got)
	}

	// An update: the same launcher name, for the same application.
	if err := d.desk.Install(ctx, "firefox.desktop", Spec{Name: "tube-firefox", MenuName: "Fox", InBin: true}); err != nil {
		t.Fatal(err)
	}
	if got := d.tree(t, home...); !reflect.DeepEqual(got, wantFiles[:1]) {
		t.Errorf("the files after the update that left the menu: %q", got)
	}
	fox := firefox
	fox.MenuName, fox.InMenu = "Fox", false
	if got := d.desk.Snapshot().Launchers; !reflect.DeepEqual(got, []Launcher{fox}) {
		t.Errorf("the launchers after the update: %+v", got)
	}

	// A second launcher, of a program.
	d.install(t, "program/curl", "tube-curl", "curl (Tube)")
	curl := Launcher{Name: "tube-curl", MenuName: "curl (Tube)", AppID: "program/curl", Program: d.path("usr", "bin", "curl"), InMenu: true, InBin: true}
	if got := d.desk.Snapshot().Launchers; !reflect.DeepEqual(got, []Launcher{curl, fox}) {
		t.Errorf("the launchers, sorted: %+v", got)
	}

	left, err := d.desk.Remove(ctx, "tube-firefox")
	if err != nil || len(left) != 0 {
		t.Fatalf("Remove = %q, %v", left, err)
	}
	if got := d.desk.Snapshot().Launchers; !reflect.DeepEqual(got, []Launcher{curl}) {
		t.Errorf("the launchers after the remove: %+v", got)
	}
	if got := d.tree(t, home...); len(got) != 3 || got[0] != ".local/bin/tube-curl" {
		t.Errorf("the files after the remove: %q", got)
	}
}

func TestRemoveSaysWhatItLeft(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	d.install(t, "firefox.desktop", "tube-firefox", "Firefox (Tube)")
	mine := d.file(t, 0o755, "#!/bin/sh\necho mine\n", "home", "ada", ".local", "bin", "tube-firefox")
	left, err := d.desk.Remove(context.Background(), "tube-firefox")
	if err != nil || !reflect.DeepEqual(left, []string{mine}) {
		t.Errorf("Remove = %q, %v", left, err)
	}
	if got := d.tree(t, "home", "ada"); !reflect.DeepEqual(got, []string{".local/bin/tube-firefox"}) {
		t.Errorf("the files after the remove: %q", got)
	}
}

func TestInstallRefusals(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	ctx := context.Background()
	d.install(t, "firefox.desktop", "tube-firefox", "Firefox (Tube)")
	d.file(t, 0o600, "{broken", "config", "launchers", "tube-broken", "record.json")
	both := func(name, menuName string) Spec {
		return Spec{Name: name, MenuName: menuName, InMenu: true, InBin: true}
	}

	before := d.tree(t)
	tests := []struct {
		name  string
		appID string
		spec  Spec
		route string
	}{
		{"an application that is not in the list", "none.desktop", both("tube-none", "None"), "Desk.Install->state.app.DeskAppNotFound"},
		{"a program under the ID of an application of the menu", "curl", both("tube-curl", "curl"), "Desk.Install->state.app.DeskAppNotFound"},
		{"the name of another application's launcher", "program/curl", both("tube-firefox", "curl"), "Desk.Install.LauncherNameTaken"},
		{"the name of a broken launcher", "program/curl", both("tube-broken", "curl"), "Desk.Install.LauncherNameTaken"},
		{"a name that is no launcher name", "program/curl", both("Tube Curl", "curl"), "Desk.Install->CheckName.LauncherNameInvalid"},
		{"a menu name of two lines", "program/curl", both("tube-curl", "a\nb"), "Desk.Install->CheckMenuName.LauncherMenuNameInvalid"},
		{"nowhere", "program/curl", Spec{Name: "tube-curl", MenuName: "curl"}, "Desk.Install->Store.Install.LauncherNowhere"},
		{"an application of Snap", "boxed.desktop", both("tube-boxed", "Boxed"), "Desk.Install->Store.Install.LauncherUnsupported"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errtest.Route(t, d.desk.Install(ctx, tt.appID, tt.spec), tt.route)
		})
	}
	if after := d.tree(t); !reflect.DeepEqual(after, before) {
		t.Errorf("a refused install changed the files:\n got %q\nwant %q", after, before)
	}

	// A file of someone else in the launcher's place: the error names it.
	theirs := d.file(t, 0o755, "#!/bin/sh\n", "home", "ada", ".local", "bin", "tube-curl")
	meta := errtest.Route(t, d.desk.Install(ctx, "program/curl", both("tube-curl", "curl")), "Desk.Install->Store.Install.LauncherFileExists")
	if meta["path"] != theirs {
		t.Errorf("metadata = %v", meta)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := d.desk.Install(cancelled, "program/curl", both("tube-curl-2", "curl")); err == nil {
		t.Error("an install with a context that has ended succeeded")
	}
}

func TestRemoveErrors(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	ctx := context.Background()
	_, err := d.desk.Remove(ctx, "tube-none")
	meta := errtest.Route(t, err, "Desk.Remove.LauncherNotFound")
	if meta["name"] != "tube-none" {
		t.Errorf("metadata = %v", meta)
	}
	_, err = d.desk.Remove(ctx, "../x")
	errtest.Route(t, err, "Desk.Remove->CheckName.LauncherNameInvalid")
}

// The marks of the list of launchers (docs/SPEC.md §21.6).
func TestMarksOfTheLaunchers(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	d.install(t, "firefox.desktop", "tube-firefox", "Firefox (Tube)")
	d.install(t, "program/curl", "tube-curl", "curl (Tube)")
	d.file(t, 0o600, "{broken", "config", "launchers", "tube-broken", "record.json")
	// A record is a file that anyone could have changed: what it says is drawn safely.
	d.file(t, 0o600, `{"version": 1, "name": "tube-odd", "menu_name": "Odd\u001b[31m\u202e", "app": {"kind": "desktop", "id": "odd.desktop", "program": "/nowhere/odd\n"}, "gtube": "`+d.gtube()+`", "in_menu": true}`,
		"config", "launchers", "tube-odd", "record.json")

	// The application of one launcher goes away.
	if err := os.Remove(d.path("usr", "bin", "curl")); err != nil {
		t.Fatal(err)
	}
	d.scan(t)
	firefox := d.path("usr", "bin", "firefox")
	want := []Launcher{
		{Name: "tube-broken", Broken: "The launcher's record is damaged."},
		{Name: "tube-curl", MenuName: "curl (Tube)", Program: d.path("usr", "bin", "curl"), InMenu: true, InBin: true, AppMissing: true},
		{Name: "tube-firefox", MenuName: "Firefox (Tube)", AppID: "firefox.desktop", Program: firefox, InMenu: true, InBin: true},
		{Name: "tube-odd", MenuName: "Odd\ufffd[31m\ufffd", Program: "/nowhere/odd\ufffd", InMenu: true, AppMissing: true},
	}
	if got := d.desk.Snapshot().Launchers; !reflect.DeepEqual(got, want) {
		t.Errorf("the launchers:\n got %+v\nwant %+v", got, want)
	}

	// Another gtube looks at the same launchers: they run a gtube that is not this one.
	other := d.file(t, 0o755, "#!/bin/sh\n", "opt", "gtube")
	for _, l := range d.open(t, other).Snapshot().Launchers {
		if l.Broken == "" && !l.OtherGtube {
			t.Errorf("%s is not marked as made by another gtube", l.Name)
		}
	}
	// The gtube that made them is gone.
	if err := os.Remove(d.gtube()); err != nil {
		t.Fatal(err)
	}
	for _, l := range d.open(t, d.gtube()).Snapshot().Launchers {
		if l.Broken == "" && !l.OtherGtube {
			t.Errorf("%s is not marked although its gtube is gone", l.Name)
		}
	}
}

func TestIcons(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	ctx := context.Background()

	icon, err := d.desk.Icon(ctx, "firefox.desktop")
	if err != nil || !icon.Found() {
		t.Fatalf("Icon = %d bytes, %v", len(icon.SVG), err)
	}
	if !bytes.Contains(icon.SVG, []byte(`fill="#ff7139"`)) {
		t.Errorf("the picture is not the application's icon:\n%s", icon.SVG)
	}
	for _, bad := range []string{"script", "onload", "tube-badge", "tube-launcher"} {
		if bytes.Contains(icon.SVG, []byte(bad)) {
			t.Errorf("the picture of the application's own icon has %q", bad)
		}
	}
	// The picture is kept until the next scan.
	iconFile := d.path("usr", "share", "icons", "hicolor", "scalable", "apps", "firefox.svg")
	if err := os.WriteFile(iconFile, []byte(strings.ReplaceAll(firefoxIcon, "#ff7139", "#00ff00")), 0o644); err != nil {
		t.Fatal(err)
	}
	if again, err := d.desk.Icon(ctx, "firefox.desktop"); err != nil || !bytes.Equal(again.SVG, icon.SVG) {
		t.Errorf("the second Icon gave another picture (%v)", err)
	}
	d.scan(t)
	if fresh, err := d.desk.Icon(ctx, "firefox.desktop"); err != nil || !bytes.Contains(fresh.SVG, []byte("#00ff00")) {
		t.Errorf("Icon after a scan gave the old picture (%v)", err)
	}

	for _, appID := range []string{"program/curl", "editor.desktop"} {
		if icon, err := d.desk.Icon(ctx, appID); err != nil || icon.Found() {
			t.Errorf("Icon(%s) = %d bytes, %v; want none", appID, len(icon.SVG), err)
		}
	}
	_, err = d.desk.Icon(ctx, "none.desktop")
	errtest.Route(t, err, "Desk.Icon->state.app.DeskAppNotFound")
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = d.desk.Icon(cancelled, "boxed.desktop")
	errtest.Route(t, err, "Desk.Icon->Lookup.IconLookupCancelled")
}

func TestLauncherIcon(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	ctx := context.Background()

	icon, note, err := d.desk.LauncherIcon(ctx, "firefox.desktop", "tube-firefox", "Firefox (Tube)")
	if err != nil || note != "" {
		t.Fatalf("LauncherIcon = %q, %v", note, err)
	}
	for _, want := range []string{"<!-- tube-launcher: tube-firefox -->", "tube-badge-sky", `fill="#ff7139"`} {
		if !bytes.Contains(icon.SVG, []byte(want)) {
			t.Errorf("the icon has no %q", want)
		}
	}
	// It is the icon that an install writes.
	d.install(t, "firefox.desktop", "tube-firefox", "Firefox (Tube)")
	if installed := d.read(t, "home", "ada", ".local", "share", "icons", "hicolor", "scalable", "apps", "tube-firefox.svg"); installed != string(icon.SVG) {
		t.Error("the installed icon is not the one that LauncherIcon gave")
	}

	icon, note, err = d.desk.LauncherIcon(ctx, "program/curl", "tube-curl", "curl (Tube)")
	if err != nil || note != "The application has no icon, so the launcher's icon is a letter." {
		t.Errorf("LauncherIcon of a program = %q, %v", note, err)
	}
	if !bytes.Contains(icon.SVG, []byte(">C</text>")) || !bytes.Contains(icon.SVG, []byte("tube-badge-sky")) {
		t.Errorf("the icon of a program is not a letter with the badge:\n%s", icon.SVG)
	}

	_, _, err = d.desk.LauncherIcon(ctx, "none.desktop", "tube-none", "None")
	errtest.Route(t, err, "Desk.LauncherIcon->state.app.DeskAppNotFound")
	_, _, err = d.desk.LauncherIcon(ctx, "firefox.desktop", "tube--firefox", "Firefox")
	errtest.Route(t, err, "Desk.LauncherIcon->CheckName.LauncherNameInvalid")
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, _, err = d.desk.LauncherIcon(cancelled, "firefox.desktop", "tube-firefox", "Firefox")
	errtest.Route(t, err, "Desk.LauncherIcon->Desk.compose->Lookup.IconLookupCancelled")
}

func TestInstalledIcon(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	ctx := context.Background()
	d.install(t, "firefox.desktop", "tube-firefox", "Firefox (Tube)")
	if err := d.desk.Install(ctx, "program/curl", Spec{Name: "tube-curl", MenuName: "curl", InBin: true}); err != nil {
		t.Fatal(err)
	}

	icon, err := d.desk.InstalledIcon(ctx, "tube-firefox")
	if err != nil || !icon.Found() {
		t.Fatalf("InstalledIcon = %d bytes, %v", len(icon.SVG), err)
	}
	for _, want := range []string{"tube-badge-sky", `fill="#ff7139"`} {
		if !bytes.Contains(icon.SVG, []byte(want)) {
			t.Errorf("the picture of the installed icon has no %q", want)
		}
	}
	for _, name := range []string{"tube-curl", "tube-none"} {
		if icon, err := d.desk.InstalledIcon(ctx, name); err != nil || icon.Found() {
			t.Errorf("InstalledIcon(%s) = %d bytes, %v; want none", name, len(icon.SVG), err)
		}
	}
	// An icon that is gone is no icon, and no error.
	if err := os.Remove(d.path("home", "ada", ".local", "share", "icons", "hicolor", "scalable", "apps", "tube-firefox.svg")); err != nil {
		t.Fatal(err)
	}
	if icon, err := d.desk.InstalledIcon(ctx, "tube-firefox"); err != nil || icon.Found() {
		t.Errorf("InstalledIcon without its file = %d bytes, %v", len(icon.SVG), err)
	}
	_, err = d.desk.InstalledIcon(ctx, "../../etc/x")
	errtest.Route(t, err, "Desk.InstalledIcon->CheckName.LauncherNameInvalid")
}

func TestProgramIcon(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	ctx := context.Background()
	d.install(t, "firefox.desktop", "tube-firefox", "Firefox (Tube)")
	d.install(t, "firefox.desktop", "tube-browser", "Browser (Tube)")
	if err := d.desk.Install(ctx, "program/curl", Spec{Name: "tube-curl", MenuName: "curl", InBin: true}); err != nil {
		t.Fatal(err)
	}
	firefox := d.path("usr", "bin", "firefox")
	icons := []string{"home", "ada", ".local", "share", "icons", "hicolor", "scalable", "apps"}

	d.install(t, "org.example.Calculator.desktop", "tube-calculator", "Calculator (Tube)")
	flatpak := d.path("usr", "bin", "flatpak")

	// gtube that runs an application opens a desk of its own: it reads the records of Open.
	dk := d.open(t, "")
	tests := []struct {
		name    string
		program string
		args    []string
		want    bool
		// letter is the letter of the launcher's icon, for an application without an icon.
		letter string
	}{
		{"the program of two launchers", firefox, nil, true, ""},
		{"the same path, not clean", d.path("usr", "bin") + "/./firefox", nil, true, ""},
		{"a launcher that is only in the bin folder", d.path("usr", "bin", "curl"), nil, false, ""},
		{"a program without a launcher", d.path("usr", "bin", "nvim"), nil, false, ""},
		{"nothing", "", nil, false, ""},
		// flatpak is the program of every Flatpak application: its arguments say which.
		{"a Flatpak application with a launcher", flatpak, []string{"run", "--branch=stable", "--command=calc", "org.example.Calculator", "1+1"}, true, "C"},
		{"the same application, run in another way", flatpak, []string{"run", "org.example.Calculator//stable"}, true, "C"},
		{"another Flatpak application", flatpak, []string{"run", "org.example.Other"}, false, ""},
		{"a flatpak run that cannot be read", flatpak, []string{"run", "--tomorrow", "org.example.Calculator"}, false, ""},
		{"flatpak that runs no application", flatpak, []string{"list"}, false, ""},
		{"flatpak alone", flatpak, nil, false, ""},
		{"a program that is given the arguments of flatpak", firefox, []string{"run", "org.example.Calculator"}, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			icon, err := dk.ProgramIcon(ctx, tt.program, tt.args)
			if err != nil {
				t.Fatal(err)
			}
			if icon.Found() != tt.want {
				t.Fatalf("ProgramIcon(%s, %q) found %v, want %v", tt.program, tt.args, icon.Found(), tt.want)
			}
			if tt.want && !bytes.Contains(icon.SVG, []byte("tube-badge-sky")) {
				t.Error("the icon has no badge of Tube: it is not the launcher's")
			}
			// The launcher of the Flatpak application has a letter; Firefox's has its icon.
			if tt.want && (tt.letter != "") != bytes.Contains(icon.SVG, []byte("tube-letter-")) {
				t.Errorf("the icon is of another launcher (a letter icon: %v)", tt.letter == "")
			}
		})
	}

	// The first launcher by name whose icon can be read: an icon that is gone is passed over.
	if err := os.Remove(d.path(append(icons, "tube-browser.svg")...)); err != nil {
		t.Fatal(err)
	}
	if icon, err := dk.ProgramIcon(ctx, firefox, nil); err != nil || !icon.Found() {
		t.Errorf("ProgramIcon without the first launcher's icon = %d bytes, %v; want the second's", len(icon.SVG), err)
	}
	if err := os.Remove(d.path(append(icons, "tube-firefox.svg")...)); err != nil {
		t.Fatal(err)
	}
	if icon, err := dk.ProgramIcon(ctx, firefox, nil); err != nil || icon.Found() {
		t.Errorf("ProgramIcon without any icon = %d bytes, %v; want none", len(icon.SVG), err)
	}
}

func TestDefaults(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	tests := []struct {
		appID, name, menuName string
	}{
		{"firefox.desktop", "tube-firefox", "Firefox (Tube)"},
		{"program/curl", "tube-curl", "curl (Tube)"},
		{"hidden.desktop", "tube-settings-daemon", "Hidden Settings (Tube)"},
		// A Flatpak application is named by its own ID, not by flatpak.
		{"org.example.Calculator.desktop", "tube-calculator", "Calculator (Tube)"},
		{"none.desktop", "", ""},
	}
	for _, tt := range tests {
		if name, menuName := d.desk.Defaults(tt.appID); name != tt.name || menuName != tt.menuName {
			t.Errorf("Defaults(%s) = %q, %q; want %q, %q", tt.appID, name, menuName, tt.name, tt.menuName)
		}
	}
}

func TestOpenAndScanErrors(t *testing.T) {
	d := newDesktop(t)
	ctx := context.Background()

	env := d.lookup()
	without := func(name string) func(string) (string, bool) {
		return func(n string) (string, bool) {
			if n == name {
				return "", false
			}
			return env(n)
		}
	}
	_, err := Open(ctx, Options{Env: without("HOME"), Gtube: d.gtube()})
	errtest.Route(t, err, "Open->Resolve.HomeNotAbsolute")

	// A scan whose context has ended leaves the list as it was.
	d.scan(t)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	errtest.Route(t, d.desk.Scan(cancelled), "Desk.Scan->Scan.ScanCancelled")
	if got := d.desk.Snapshot(); !got.Scanned || len(got.Apps) != 7 {
		t.Errorf("the snapshot after a scan that failed: %+v", got)
	}

	// The folder of the launchers is a file.
	d.file(t, 0o600, "x", "config", "launchers")
	_, err = Open(ctx, Options{Env: env, Gtube: d.gtube()})
	errtest.Route(t, err, "Open->Store.List.LauncherListFailed")
	errtest.Route(t, d.desk.Scan(ctx), "Desk.Scan->Store.List.LauncherListFailed")
	errtest.Route(t, d.desk.Install(ctx, "program/curl", Spec{Name: "tube-curl", MenuName: "curl", InBin: true}), "Desk.Install->Store.List.LauncherListFailed")
	_, err = d.desk.Remove(ctx, "tube-curl")
	errtest.Route(t, err, "Desk.Remove->Store.List.LauncherListFailed")
}

func TestOpenTakesTheEnvironmentOfTheProcess(t *testing.T) {
	d := newDesktop(t)
	for name, value := range d.env {
		t.Setenv(name, value)
	}
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_BIN_HOME", "")
	dk, err := Open(context.Background(), Options{Gtube: d.gtube()})
	if err != nil {
		t.Fatal(err)
	}
	if err := dk.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := dk.Snapshot(); len(got.Apps) != 7 || got.Bin != "~/.local/bin" {
		t.Errorf("the snapshot: %+v", got)
	}
}

func TestSubscribe(t *testing.T) {
	d := newDesktop(t)
	var first, second int
	cancel := d.desk.Subscribe(func() { first++ })
	d.desk.Subscribe(func() { second++ })
	d.scan(t)
	cancel()
	d.install(t, "program/curl", "tube-curl", "curl (Tube)")
	if _, err := d.desk.Remove(context.Background(), "tube-curl"); err != nil {
		t.Fatal(err)
	}
	if first != 1 || second != 3 || d.changes != 3 {
		t.Errorf("the subscribers were called %d, %d and %d times; want 1, 3 and 3", first, second, d.changes)
	}
}

// The window reads snapshots and icons while a scan, an install or a remove runs.
func TestTheDeskIsSafeForSeveralGoroutines(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	ctx := context.Background()
	done := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				snap := d.desk.Snapshot()
				for _, a := range snap.Apps {
					d.desk.Defaults(a.ID)
				}
				d.desk.Search("f", FilterAll, true)
				if _, err := d.desk.Icon(ctx, "firefox.desktop"); err != nil {
					t.Errorf("Icon: %v", err)
				}
				if _, err := d.desk.InstalledIcon(ctx, "tube-firefox"); err != nil {
					t.Errorf("InstalledIcon: %v", err)
				}
			}
		}()
	}
	for range 5 {
		d.install(t, "firefox.desktop", "tube-firefox", "Firefox (Tube)")
		d.scan(t)
		if _, err := d.desk.Remove(ctx, "tube-firefox"); err != nil {
			t.Errorf("Remove: %v", err)
		}
	}
	close(done)
	wg.Wait()
	if got := d.desk.Snapshot(); len(got.Launchers) != 0 || len(got.Apps) != 7 {
		t.Errorf("the snapshot at the end: %+v", got)
	}
}

// Open runs this gtube with the application, as the launcher's program does (docs/SPEC.md
// §21.6), and does not wait for it.
func TestOpenStartsTheApplicationThroughGtube(t *testing.T) {
	d := newDesktop(t)
	out := d.path("gtube-was-run")
	// A gtube of the test: it writes its arguments, one a line, and ends.
	fake := d.file(t, 0o755, "#!/bin/sh\nprintf '%s\\n' \"$@\" > '"+out+".tmp' && mv '"+out+".tmp' '"+out+"'\n", "fake", "gtube")
	d.desk = d.open(t, fake)
	d.scan(t)

	if err := d.desk.Open(context.Background(), "firefox.desktop"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		data, err := os.ReadFile(out)
		if err == nil {
			if want := "--\n" + d.path("usr", "bin", "firefox") + "\n"; string(data) != want {
				t.Errorf("gtube was run with:\n%s\nwant\n%s", data, want)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("gtube was not run: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A Flatpak application is opened as its launcher runs it: flatpak, "run", the options and the
// application, without the marks of file forwarding.
func TestOpenStartsAFlatpakApplication(t *testing.T) {
	d := newDesktop(t)
	out := d.path("gtube-was-run")
	fake := d.file(t, 0o755, "#!/bin/sh\nprintf '%s\\n' \"$@\" > '"+out+".tmp' && mv '"+out+".tmp' '"+out+"'\n", "fake", "gtube")
	d.desk = d.open(t, fake)
	d.scan(t)
	if err := d.desk.Open(context.Background(), "org.example.Calculator.desktop"); err != nil {
		t.Fatal(err)
	}
	want := "--\n" + d.path("usr", "bin", "flatpak") + "\nrun\n--branch=stable\n--command=calc\norg.example.Calculator\n"
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		data, err := os.ReadFile(out)
		if err == nil {
			if string(data) != want {
				t.Errorf("gtube was run with:\n%s\nwant\n%s", data, want)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("gtube was not run: %v", err)
		}
	}
}

// A launcher of a Flatpak application: its program runs flatpak with the application, its
// record names the application, and it is "application not found" when a scan no longer finds
// the application's entry, although flatpak itself is still there.
func TestLauncherOfAFlatpakApplication(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	d.install(t, "org.example.Calculator.desktop", "tube-calculator", "Calculator (Tube)")
	flatpak := d.path("usr", "bin", "flatpak")
	script, err := os.ReadFile(d.path("home", "ada", ".local", "bin", "tube-calculator"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "exec '" + d.gtube() + "' -- '" + flatpak + "' 'run' '--branch=stable' '--command=calc' 'org.example.Calculator' \"$@\"\n"; !strings.HasSuffix(string(script), want) {
		t.Errorf("the launcher's program is:\n%s\nwant it to end with\n%s", script, want)
	}
	want := Launcher{
		Name: "tube-calculator", MenuName: "Calculator (Tube)", AppID: "org.example.Calculator.desktop", Program: flatpak,
		Flatpak: "org.example.Calculator", InMenu: true, InBin: true,
	}
	if got := d.desk.Snapshot().Launchers; len(got) != 1 || got[0] != want {
		t.Errorf("the launcher = %+v, want %+v", got, want)
	}
	// A desk that has not scanned yet does not know which applications there are.
	if got := d.open(t, d.gtube()).Snapshot().Launchers; len(got) != 1 || got[0].AppMissing {
		t.Errorf("before a scan the launcher = %+v", got)
	}

	// The application is removed from Flatpak: its entry is gone, flatpak is not.
	if err := os.Remove(d.path("usr", "share", "applications", "org.example.Calculator.desktop")); err != nil {
		t.Fatal(err)
	}
	d.scan(t)
	want.AppID, want.AppMissing = "", true
	if got := d.desk.Snapshot().Launchers; len(got) != 1 || got[0] != want {
		t.Errorf("after the application was removed the launcher = %+v, want %+v", got, want)
	}
	// It stays so after a launcher was installed or removed, which reads the records again.
	d.install(t, "firefox.desktop", "tube-firefox", "Firefox (Tube)")
	if got := d.desk.Snapshot().Launchers; len(got) != 2 || got[0] != want {
		t.Errorf("after another launcher was installed: %+v", got)
	}
}

func TestOpenErrors(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name  string
		desk  *Desk
		ctx   context.Context
		appID string
		route string
	}{
		{"an application that is not in the list", d.desk, context.Background(), "none.desktop", "Desk.Open->state.app.DeskAppNotFound"},
		{"an application of Snap", d.desk, context.Background(), "boxed.desktop", "Desk.Open.DeskAppUnsupported"},
		{"a context that has ended", d.desk, cancelled, "firefox.desktop", "Desk.Open.DeskOpenCancelled"},
		{"a gtube that is not there", d.open(t, d.path("nowhere", "gtube")), context.Background(), "firefox.desktop", "Desk.Open.DeskOpenFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.desk.Scan(context.Background()); err != nil {
				t.Fatal(err)
			}
			errtest.Route(t, tt.desk.Open(tt.ctx, tt.appID), tt.route)
		})
	}
}
