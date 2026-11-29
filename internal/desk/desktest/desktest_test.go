// SPDX-License-Identifier: GPL-2.0-only

package desktest

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"reflect"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/desk"
)

// names are the names of applications.
func names(apps []desk.App) []string {
	var out []string
	for _, a := range apps {
		out = append(out, a.Name)
	}
	return out
}

// launcherNames are the names of launchers.
func launcherNames(list []desk.Launcher) []string {
	var out []string
	for _, l := range list {
		out = append(out, l.Name)
	}
	return out
}

func TestSampleIsSortedAsTheDeskSorts(t *testing.T) {
	snap := Sample().Snapshot()
	if got := names(snap.Apps); !reflect.DeepEqual(got, []string{"Boxed", "curl", "Files", "Firefox", "Htop", "Keyboard Settings", "Notes", "ping", "Thunderbird"}) {
		t.Errorf("the applications: %q", got)
	}
	if got := launcherNames(snap.Launchers); !reflect.DeepEqual(got, []string{"tube-broken", "tube-firefox", "tube-old", "tube-ping"}) {
		t.Errorf("the launchers: %q", got)
	}
	// Every launcher that an application names is there, and names the application.
	for _, a := range snap.Apps {
		for _, name := range a.Launchers {
			found := false
			for _, l := range snap.Launchers {
				found = found || (l.Name == name && l.AppID == a.ID)
			}
			if !found {
				t.Errorf("%s names the launcher %s, which is not its launcher", a.ID, name)
			}
		}
	}
	if empty := Empty().Snapshot(); !empty.Scanned || len(empty.Apps) != 0 || len(empty.Launchers) != 0 {
		t.Errorf("Empty: %+v", empty)
	}
}

func TestSearch(t *testing.T) {
	f := Sample()
	tests := []struct {
		name   string
		text   string
		filter desk.Filter
		hidden bool
		want   []string
	}{
		{"everything: the menu first", "", desk.FilterAll, false, []string{"Boxed", "Files", "Firefox", "Htop", "Notes", "Thunderbird", "curl", "ping"}},
		{"with the hidden one", "", desk.FilterMenu, true, []string{"Boxed", "Files", "Firefox", "Htop", "Keyboard Settings", "Notes", "Thunderbird"}},
		{"the programs", "", desk.FilterPrograms, false, []string{"curl", "ping"}},
		{"the ID of a Flatpak application", "org.example", desk.FilterAll, false, []string{"Boxed"}},
		{"the names that begin with the text first", "fi", desk.FilterAll, false, []string{"Files", "Firefox"}},
		{"by the program", " NAUTILUS ", desk.FilterAll, false, []string{"Files"}},
		{"in the middle of a name", "bird", desk.FilterAll, false, []string{"Thunderbird"}},
		{"nothing", "zzz", desk.FilterAll, true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := names(f.Search(tt.text, tt.filter, tt.hidden)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Search = %q, want %q", got, tt.want)
			}
		})
	}
}

// wellFormed fails the test when the picture is not XML.
func wellFormed(t *testing.T, icon desk.Icon) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(icon.SVG))
	for {
		if _, err := dec.Token(); err == io.EOF {
			return
		} else if err != nil {
			t.Fatalf("the picture is not XML: %v", err)
		}
	}
}

func TestIcons(t *testing.T) {
	f := Sample()
	ctx := context.Background()

	icon, err := f.Icon(ctx, "firefox.desktop")
	if err != nil || !bytes.Contains(icon.SVG, []byte("#ff7139")) || bytes.Contains(icon.SVG, []byte("#38bdf8")) {
		t.Errorf("Icon of Firefox = %s, %v", icon.SVG, err)
	}
	wellFormed(t, icon)
	if icon, err := f.Icon(ctx, "program/curl"); err != nil || icon.Found() {
		t.Errorf("Icon of a program = %s, %v", icon.SVG, err)
	}

	icon, note, err := f.LauncherIcon(ctx, "firefox.desktop", "tube-firefox", "Firefox (Tube)")
	if err != nil || note != "" || !bytes.Contains(icon.SVG, []byte("#ff7139")) || !bytes.Contains(icon.SVG, []byte("#38bdf8")) {
		t.Errorf("LauncherIcon of Firefox = %s, %q, %v", icon.SVG, note, err)
	}
	wellFormed(t, icon)
	icon, note, err = f.LauncherIcon(ctx, "program/curl", "tube-curl", "curl (Tube)")
	if err != nil || note != NoIconNote || !icon.Found() {
		t.Errorf("LauncherIcon of a program = %s, %q, %v", icon.SVG, note, err)
	}

	for name, want := range map[string]bool{"tube-firefox": true, "tube-old": true, "tube-ping": false, "tube-broken": false, "tube-none": false} {
		if icon, err := f.InstalledIcon(ctx, name); err != nil || icon.Found() != want {
			t.Errorf("InstalledIcon(%s) found = %v, %v; want %v", name, icon.Found(), err, want)
		}
	}
	// Only LauncherIcon is recorded.
	want := []string{"LauncherIcon(firefox.desktop, tube-firefox, Firefox (Tube))", "LauncherIcon(program/curl, tube-curl, curl (Tube))"}
	if got := f.Calls(); !reflect.DeepEqual(got, want) {
		t.Errorf("Calls = %q", got)
	}
}

func TestDefaults(t *testing.T) {
	f := Sample()
	for _, tt := range []struct{ appID, name, menuName string }{
		{"thunderbird.desktop", "tube-thunderbird", "Thunderbird (Tube)"},
		{"firefox.desktop", "tube-firefox-2", "Firefox (Tube)"},
		{"program/curl", "tube-curl", "curl (Tube)"},
		// A Flatpak application is named by the last part of its ID.
		{"org.example.Boxed.desktop", "tube-boxed", "Boxed (Tube)"},
		{"none.desktop", "", ""},
	} {
		if name, menuName := f.Defaults(tt.appID); name != tt.name || menuName != tt.menuName {
			t.Errorf("Defaults(%s) = %q, %q", tt.appID, name, menuName)
		}
	}
}

func TestInstallAndRemoveChangeTheSnapshot(t *testing.T) {
	f := Sample()
	ctx := context.Background()
	changes := 0
	cancel := f.Subscribe(func() { changes++ })

	if err := f.Install(ctx, "thunderbird.desktop", desk.Spec{Name: "tube-mail", MenuName: "Mail (Tube)", InMenu: true}); err != nil {
		t.Fatal(err)
	}
	snap := f.Snapshot()
	if got := launcherNames(snap.Launchers); !reflect.DeepEqual(got, []string{"tube-broken", "tube-firefox", "tube-mail", "tube-old", "tube-ping"}) {
		t.Errorf("the launchers after the install: %q", got)
	}
	want := desk.Launcher{Name: "tube-mail", MenuName: "Mail (Tube)", AppID: "thunderbird.desktop", Program: "/usr/bin/thunderbird", InMenu: true}
	if !reflect.DeepEqual(snap.Launchers[2], want) {
		t.Errorf("the new launcher: %+v", snap.Launchers[2])
	}
	if got := f.Search("thunder", desk.FilterAll, false); len(got) != 1 || !reflect.DeepEqual(got[0].Launchers, []string{"tube-mail"}) {
		t.Errorf("the application is not marked: %+v", got)
	}

	// An update puts the launcher in the place of the one of the same name.
	if err := f.Install(ctx, "thunderbird.desktop", desk.Spec{Name: "tube-mail", MenuName: "Post", InMenu: true, InBin: true}); err != nil {
		t.Fatal(err)
	}
	snap = f.Snapshot()
	if len(snap.Launchers) != 5 || snap.Launchers[2].MenuName != "Post" || !snap.Launchers[2].InBin {
		t.Errorf("the launchers after the update: %+v", snap.Launchers)
	}
	if got := f.Search("thunder", desk.FilterAll, false); !reflect.DeepEqual(got[0].Launchers, []string{"tube-mail"}) {
		t.Errorf("the application names its launcher twice: %+v", got[0].Launchers)
	}

	f.Change(func(f *Fake) { f.Left = []string{"/home/ada/.local/bin/tube-mail"} })
	left, err := f.Remove(ctx, "tube-mail")
	if err != nil || !reflect.DeepEqual(left, []string{"/home/ada/.local/bin/tube-mail"}) {
		t.Errorf("Remove = %q, %v", left, err)
	}
	if got := launcherNames(f.Snapshot().Launchers); !reflect.DeepEqual(got, []string{"tube-broken", "tube-firefox", "tube-old", "tube-ping"}) {
		t.Errorf("the launchers after the remove: %q", got)
	}
	if got := f.Search("thunder", desk.FilterAll, false); len(got[0].Launchers) != 0 {
		t.Errorf("the application still names the launcher: %+v", got[0].Launchers)
	}

	cancel()
	if err := f.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if changes != 3 {
		t.Errorf("the subscriber was called %d times, want 3", changes)
	}
	wantCalls := []string{
		"Install(thunderbird.desktop, tube-mail, Mail (Tube), menu)", "Install(thunderbird.desktop, tube-mail, Post, menu, bin)",
		"Remove(tube-mail)", "Scan()",
	}
	if got := f.Calls(); !reflect.DeepEqual(got, wantCalls) {
		t.Errorf("Calls = %q", got)
	}
}

func TestScanPutsNextInPlace(t *testing.T) {
	f := Empty()
	f.Snap.Scanned = false
	next := Sample().Snapshot()
	f.Next = &next
	emitted := 0
	f.Subscribe(func() { emitted++ })
	if err := f.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := f.Snapshot(); !got.Scanned || len(got.Apps) != 9 || emitted != 1 {
		t.Errorf("the snapshot after the scan: %d applications, scanned %v, %d events", len(got.Apps), got.Scanned, emitted)
	}
	// A second scan keeps what the first one found.
	if err := f.Scan(context.Background()); err != nil || len(f.Snapshot().Apps) != 9 {
		t.Errorf("the second scan: %v", err)
	}
}

func TestFailAndBlock(t *testing.T) {
	failure := &errors.Error{Tag: "LauncherFileExists"}
	ctx := context.Background()
	for _, method := range []string{"Scan", "Icon", "InstalledIcon", "LauncherIcon", "Install", "Remove"} {
		t.Run(method, func(t *testing.T) {
			run := func(ctx context.Context, f *Fake) error {
				var err error
				switch method {
				case "Scan":
					err = f.Scan(ctx)
				case "Icon":
					_, err = f.Icon(ctx, "firefox.desktop")
				case "InstalledIcon":
					_, err = f.InstalledIcon(ctx, "tube-firefox")
				case "LauncherIcon":
					_, _, err = f.LauncherIcon(ctx, "firefox.desktop", "tube-firefox", "Firefox (Tube)")
				case "Install":
					err = f.Install(ctx, "firefox.desktop", desk.Spec{Name: "tube-x", MenuName: "X", InBin: true})
				case "Remove":
					_, err = f.Remove(ctx, "tube-firefox")
				}
				return err
			}

			f := Sample()
			before := f.Snapshot()
			f.Fail = map[string]error{method: failure}
			if err := run(ctx, f); err != failure {
				t.Errorf("%s = %v, want the error of Fail", method, err)
			}
			if after := f.Snapshot(); !reflect.DeepEqual(after, before) {
				t.Errorf("a %s that failed changed the snapshot", method)
			}

			// A method that is blocked waits for the channel, or for its context.
			f = Sample()
			block := make(chan struct{})
			f.Block = map[string]chan struct{}{method: block}
			cancelled, cancel := context.WithCancel(ctx)
			done := make(chan error, 1)
			go func() { done <- run(cancelled, f) }()
			select {
			case err := <-done:
				t.Fatalf("%s did not wait: %v", method, err)
			default:
			}
			cancel()
			if err := <-done; err != context.Canceled {
				t.Errorf("%s after its context ended = %v", method, err)
			}
			close(block)
			if err := run(ctx, f); err != nil {
				t.Errorf("%s after the channel was closed = %v", method, err)
			}
		})
	}
}
