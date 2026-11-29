// SPDX-License-Identifier: GPL-2.0-only

// Package desktest has a fake of desk.Desktop with fixed applications, launchers and icons, for
// the tests of gtube's menu window.
package desktest

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/rm4n0s/tube/internal/desk"
)

// NoIconNote is the note of LauncherIcon for an application without an icon.
const NoIconNote = "The application has no icon, so the launcher's icon is a letter."

// Fake is a desk.Desktop with fixed content, for the tests of the menu window. A method with no
// entry in Fail succeeds. Install and Remove change the launchers of Snap as the desk would, Scan
// puts Next in the place of Snap when there is one, and each of them calls the subscribers. It
// is safe for several goroutines.
type Fake struct {
	// Snap is what Snapshot returns, and what Search looks in.
	Snap desk.Snapshot
	// Next, when it is set, is the snapshot after the next Scan.
	Next *desk.Snapshot
	// Colors are the colors of the icons of the applications, by application ID ("#ff7139"). An
	// application without one has no icon: its launcher's icon is a letter.
	Colors map[string]string
	// Fail maps a method's name to the error it returns.
	Fail map[string]error
	// Block maps a method's name to a channel: the method waits for it to be closed, or for its
	// context to end.
	Block map[string]chan struct{}
	// Left is what Remove says it left.
	Left []string

	mu      sync.Mutex
	calls   []string
	subs    map[int]func()
	nextSub int
}

var _ desk.Desktop = (*Fake)(nil)

// Sample has nine applications (seven of the menu, one of them hidden, one that wants a terminal,
// one of Flatpak, one of Snap, which gets no launcher; two programs) and four launchers: one of
// Firefox, one whose application is gone, one of a program that another gtube made, and a broken
// one.
func Sample() *Fake {
	return &Fake{
		Snap: desk.Snapshot{
			Scanned: true, Bin: "~/.local/bin", BinInPath: true,
			Apps: []desk.App{
				{ID: "org.example.Boxed.desktop", Name: "Boxed", Program: "/usr/bin/flatpak", ProgramName: "flatpak", Flatpak: "org.example.Boxed"},
				{ID: "program/curl", Kind: desk.KindProgram, Name: "curl", Program: "/usr/bin/curl", ProgramName: "curl"},
				{ID: "org.gnome.Nautilus.desktop", Name: "Files", Program: "/usr/bin/nautilus", ProgramName: "nautilus"},
				{ID: "firefox.desktop", Name: "Firefox", Program: "/usr/bin/firefox", ProgramName: "firefox", Launchers: []string{"tube-firefox"}},
				{ID: "htop.desktop", Name: "Htop", Program: "/usr/bin/htop", ProgramName: "htop", Terminal: true},
				{ID: "keyboard.desktop", Name: "Keyboard Settings", Program: "/usr/bin/keyboard-settings", ProgramName: "keyboard-settings", Hidden: true},
				{ID: "notes_notes.desktop", Name: "Notes", Program: "/snap/bin/notes", ProgramName: "notes", Unsupported: "Snap applications are not supported"},
				{ID: "program/ping", Kind: desk.KindProgram, Name: "ping", Program: "/usr/bin/ping", ProgramName: "ping", Launchers: []string{"tube-ping"}},
				{ID: "thunderbird.desktop", Name: "Thunderbird", Program: "/usr/bin/thunderbird", ProgramName: "thunderbird"},
			},
			Launchers: []desk.Launcher{
				{Name: "tube-broken", Broken: "The launcher's record is damaged."},
				{Name: "tube-firefox", MenuName: "Firefox (Tube)", AppID: "firefox.desktop", Program: "/usr/bin/firefox", InMenu: true, InBin: true},
				{Name: "tube-old", MenuName: "Old Editor (Tube)", Program: "/opt/old/editor", InMenu: true, AppMissing: true},
				{Name: "tube-ping", MenuName: "ping (Tube)", AppID: "program/ping", Program: "/usr/bin/ping", InBin: true, OtherGtube: true},
			},
		},
		Colors: map[string]string{
			"org.example.Boxed.desktop": "#7c3aed", "org.gnome.Nautilus.desktop": "#2563eb", "firefox.desktop": "#ff7139",
			"keyboard.desktop": "#64748b", "thunderbird.desktop": "#0e7490",
		},
	}
}

// Empty is a desktop without applications and launchers, scanned.
func Empty() *Fake {
	return &Fake{Snap: desk.Snapshot{Scanned: true, Bin: "~/.local/bin", BinInPath: true}}
}

// Picture is the icon of the fake for a color: a rounded square, and Tube's place over the lower
// right corner when badge is set.
func Picture(color string, badge bool) desk.Icon {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="128" height="128" viewBox="0 0 128 128">`)
	b.WriteString(`<rect x="8" y="8" width="112" height="112" rx="24" fill="` + color + `"/>`)
	if badge {
		b.WriteString(`<circle cx="99" cy="99" r="29" fill="#ffffff"/><circle cx="99" cy="99" r="25" fill="#38bdf8"/>`)
	}
	b.WriteString("</svg>\n")
	return desk.Icon{SVG: []byte(b.String())}
}

// letterColor is the color of a launcher's icon for an application without an icon.
const letterColor = "#15803d"

// Calls are the calls of Scan, LauncherIcon, Install, Remove and Open so far, in order, such as
// "Install(firefox.desktop, tube-firefox, Firefox (Tube), menu, bin)". What only reads memory,
// and the icons of the lists, are not recorded.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// Change changes the fake while the window may be reading it: fn runs with the fake locked. fn
// must not call a method of the fake.
func (f *Fake) Change(fn func(f *Fake)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

// Emit calls the subscribers.
func (f *Fake) Emit() {
	f.mu.Lock()
	subs := make([]func(), 0, len(f.subs))
	for _, s := range f.subs {
		subs = append(subs, s)
	}
	f.mu.Unlock()
	for _, s := range subs {
		s()
	}
}

// wait waits when Block says so, and returns the error of Fail.
func (f *Fake) wait(ctx context.Context, name string) error {
	f.mu.Lock()
	block := f.Block[name]
	err := f.Fail[name]
	f.mu.Unlock()
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return err
}

// call records a call, then waits and fails as wait does.
func (f *Fake) call(ctx context.Context, name string, args ...any) error {
	text := make([]string, len(args))
	for i, a := range args {
		text[i] = fmt.Sprint(a)
	}
	f.mu.Lock()
	f.calls = append(f.calls, name+"("+strings.Join(text, ", ")+")")
	f.mu.Unlock()
	return f.wait(ctx, name)
}

// Scan records the call, marks the snapshot as scanned, and puts Next in its place when there
// is one.
func (f *Fake) Scan(ctx context.Context) error {
	if err := f.call(ctx, "Scan"); err != nil {
		return err
	}
	f.mu.Lock()
	if f.Next != nil {
		f.Snap, f.Next = *f.Next, nil
	}
	f.Snap.Scanned = true
	f.mu.Unlock()
	f.Emit()
	return nil
}

// Snapshot returns a copy of Snap.
func (f *Fake) Snapshot() desk.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	snap := f.Snap
	snap.Apps = slices.Clone(f.Snap.Apps)
	snap.Launchers = slices.Clone(f.Snap.Launchers)
	return snap
}

// Search looks in the applications of Snap as the desk does (docs/SPEC.md §21.3): by the name,
// the program's name, the program's path and the ID of a Flatpak application, without case; the names that begin with the text
// first; without a text the applications of the menu before the programs.
func (f *Fake) Search(text string, filter desk.Filter, hidden bool) []desk.App {
	text = strings.ToLower(strings.TrimSpace(text))
	f.mu.Lock()
	defer f.mu.Unlock()
	var first, rest []desk.App
	for _, a := range f.Snap.Apps {
		switch {
		case a.Hidden && !hidden,
			filter == desk.FilterMenu && a.Kind != desk.KindMenu,
			filter == desk.FilterPrograms && a.Kind != desk.KindProgram:
			continue
		}
		name := strings.ToLower(a.Name)
		switch {
		case text == "" && a.Kind == desk.KindMenu, text != "" && strings.HasPrefix(name, text):
			first = append(first, a)
		case text == "", strings.Contains(name, text), strings.Contains(strings.ToLower(a.Program), text), strings.Contains(strings.ToLower(a.Flatpak), text):
			rest = append(rest, a)
		}
	}
	return append(first, rest...)
}

// app is the application of Snap with an ID. The caller holds the lock.
func (f *Fake) app(appID string) (desk.App, bool) {
	for _, a := range f.Snap.Apps {
		if a.ID == appID {
			return a, true
		}
	}
	return desk.App{}, false
}

// Icon is the icon of an application that has a color, without the badge.
func (f *Fake) Icon(ctx context.Context, appID string) (desk.Icon, error) {
	if err := f.wait(ctx, "Icon"); err != nil {
		return desk.Icon{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if color, ok := f.Colors[appID]; ok {
		return Picture(color, false), nil
	}
	return desk.Icon{}, nil
}

// InstalledIcon is the icon of a launcher of Snap that is in the menu: its application's icon,
// or the letter's color, with the badge.
func (f *Fake) InstalledIcon(ctx context.Context, name string) (desk.Icon, error) {
	if err := f.wait(ctx, "InstalledIcon"); err != nil {
		return desk.Icon{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, l := range f.Snap.Launchers {
		if l.Name != name || l.Broken != "" || !l.InMenu {
			continue
		}
		if color, ok := f.Colors[l.AppID]; ok {
			return Picture(color, true), nil
		}
		return Picture(letterColor, true), nil
	}
	return desk.Icon{}, nil
}

// LauncherIcon records the call and gives the application's icon with the badge; for an
// application without a color, the letter's color with the badge and NoIconNote.
func (f *Fake) LauncherIcon(ctx context.Context, appID, name, menuName string) (icon desk.Icon, note string, err error) {
	if err := f.call(ctx, "LauncherIcon", appID, name, menuName); err != nil {
		return desk.Icon{}, "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if color, ok := f.Colors[appID]; ok {
		return Picture(color, true), "", nil
	}
	return Picture(letterColor, true), NoIconNote, nil
}

// Defaults are "tube-" and the program's name (for a Flatpak application, the last part of its
// ID), with "-2", "-3" when a launcher of Snap has the name, and the application's name with
// " (Tube)".
func (f *Fake) Defaults(appID string) (name, menuName string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.app(appID)
	if !ok {
		return "", ""
	}
	taken := func(name string) bool {
		return slices.ContainsFunc(f.Snap.Launchers, func(l desk.Launcher) bool { return l.Name == name })
	}
	base := "tube-" + a.ProgramName
	if a.Flatpak != "" {
		base = "tube-" + strings.ToLower(a.Flatpak[strings.LastIndexByte(a.Flatpak, '.')+1:])
	}
	name = base
	for n := 2; taken(name); n++ {
		name = base + "-" + strconv.Itoa(n)
	}
	return name, a.Name + " (Tube)"
}

// Install records the call and puts the launcher into Snap, in the place of one of the same
// name.
func (f *Fake) Install(ctx context.Context, appID string, spec desk.Spec) error {
	where := []any{appID, spec.Name, spec.MenuName}
	if spec.InMenu {
		where = append(where, "menu")
	}
	if spec.InBin {
		where = append(where, "bin")
	}
	if err := f.call(ctx, "Install", where...); err != nil {
		return err
	}
	f.mu.Lock()
	a, _ := f.app(appID)
	f.dropLauncher(spec.Name)
	f.Snap.Launchers = append(f.Snap.Launchers, desk.Launcher{
		Name: spec.Name, MenuName: spec.MenuName, AppID: a.ID, Program: a.Program, InMenu: spec.InMenu, InBin: spec.InBin,
	})
	sort.Slice(f.Snap.Launchers, func(i, j int) bool { return f.Snap.Launchers[i].Name < f.Snap.Launchers[j].Name })
	for i := range f.Snap.Apps {
		if f.Snap.Apps[i].ID == appID {
			names := append(slices.Clone(f.Snap.Apps[i].Launchers), spec.Name)
			sort.Strings(names)
			f.Snap.Apps[i].Launchers = names
		}
	}
	f.mu.Unlock()
	f.Emit()
	return nil
}

// dropLauncher takes a launcher out of Snap. The caller holds the lock.
func (f *Fake) dropLauncher(name string) {
	f.Snap.Launchers = slices.DeleteFunc(slices.Clone(f.Snap.Launchers), func(l desk.Launcher) bool { return l.Name == name })
	for i := range f.Snap.Apps {
		if slices.Contains(f.Snap.Apps[i].Launchers, name) {
			f.Snap.Apps[i].Launchers = slices.DeleteFunc(slices.Clone(f.Snap.Apps[i].Launchers), func(n string) bool { return n == name })
		}
	}
}

// Remove records the call, takes the launcher out of Snap and returns Left.
func (f *Fake) Remove(ctx context.Context, name string) (left []string, err error) {
	if err := f.call(ctx, "Remove", name); err != nil {
		return nil, err
	}
	f.mu.Lock()
	f.dropLauncher(name)
	left = slices.Clone(f.Left)
	f.mu.Unlock()
	f.Emit()
	return left, nil
}

// Open records the call; it starts nothing.
func (f *Fake) Open(ctx context.Context, appID string) error {
	return f.call(ctx, "Open", appID)
}

// Subscribe registers fn for Emit.
func (f *Fake) Subscribe(fn func()) (cancel func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.subs == nil {
		f.subs = map[int]func(){}
	}
	f.nextSub++
	id := f.nextSub
	f.subs[id] = fn
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.subs, id)
	}
}
