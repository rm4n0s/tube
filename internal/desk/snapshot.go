// SPDX-License-Identifier: GPL-2.0-only

package desk

import (
	"os"
	"slices"
	"strings"

	"github.com/rm4n0s/tube/internal/core/deskapps"
	"github.com/rm4n0s/tube/internal/core/launchers"
	"github.com/rm4n0s/tube/internal/core/sanitize"
)

// maxPath is the length of a path in a snapshot.
const maxPath = 1024

// Kind says where an application comes from.
type Kind uint8

const (
	// KindMenu is an application of the menu: it has a desktop entry.
	KindMenu Kind = iota
	// KindProgram is a program of PATH without a desktop entry.
	KindProgram
)

// Filter narrows the applications of a search (docs/SPEC.md §21.3).
type Filter uint8

const (
	// FilterAll keeps every application.
	FilterAll Filter = iota
	// FilterMenu keeps the applications of the menu.
	FilterMenu
	// FilterPrograms keeps the programs of PATH.
	FilterPrograms
)

// App is an application as the window shows it. Every string is safe to draw.
type App struct {
	// ID names the application for the commands of the desk: the desktop file ID
	// ("firefox.desktop"), or "program/" and the name of a program ("program/curl").
	ID   string
	Kind Kind
	// Name is the name in the user's locale; for a program, its file name.
	Name string
	// Program is the absolute path of the program that the application runs.
	Program string
	// ProgramName is the base name of Program.
	ProgramName string
	// Hidden says that the entry asks not to be shown in the menu.
	Hidden bool
	// Terminal says that an application of the menu asks for a terminal of its own.
	Terminal bool
	// Unsupported is why the application gets no launcher, or "".
	Unsupported string
	// Flatpak is the ID of the Flatpak application ("org.mozilla.firefox") when it is one:
	// Program then is flatpak itself.
	Flatpak string
	// Launchers are the names of the launchers that gtube made for it, sorted: it is "in the
	// menu" when it has one.
	Launchers []string
}

// Launcher is a launcher that gtube made, as the window shows it. Every string is safe to
// draw.
type Launcher struct {
	// Name is the launcher name, which the commands of the desk take.
	Name string
	// MenuName is the name in the menu.
	MenuName string
	// AppID is the ID of the launcher's application when the scan found it, or "": only a
	// launcher with an application can be updated.
	AppID string
	// Program is the program of the application.
	Program string
	// Flatpak is the ID of the Flatpak application that the launcher runs, or "".
	Flatpak string
	// InMenu and InBin say where the launcher is.
	InMenu, InBin bool
	// AppMissing says that the program of the application is gone, or that a Flatpak
	// application is no longer installed ("application not found").
	AppMissing bool
	// OtherGtube says that the launcher runs a gtube that is not this program, or one that is
	// gone ("made by another gtube").
	OtherGtube bool
	// Broken says why the launcher's record cannot be used, or is "": such a launcher has
	// only its Name and can only be removed.
	Broken string
}

// Snapshot is what the menu window draws from (docs/SPEC.md §21.6).
type Snapshot struct {
	// Scanned says that a scan has ended: before it, Apps is empty because nothing was looked
	// for yet.
	Scanned bool
	// Apps are all the applications, the hidden ones too, sorted by name.
	Apps []App
	// Launchers are the launchers that gtube made, sorted by launcher name.
	Launchers []Launcher
	// Bin is the user's folder of programs as the window shows it ("~/.local/bin").
	Bin string
	// BinInPath says whether that folder is one of the folders of PATH.
	BinInPath bool
}

// Icon is a picture that the window draws: the text of an SVG that is safe to draw, or nothing.
type Icon struct {
	SVG []byte
}

// Found says whether there is a picture.
func (i Icon) Found() bool { return len(i.SVG) > 0 }

// Spec is what the user chose for a launcher (docs/SPEC.md §21.6).
type Spec struct {
	// Name is the launcher name.
	Name string
	// MenuName is the name in the menu.
	MenuName string
	// InMenu puts the launcher in the application menu.
	InMenu bool
	// InBin puts the launcher's program in the user's folder of programs.
	InBin bool
}

// appKey names the application of a record or of the scan: its kind and its ID.
type appKey struct {
	kind string
	id   string
}

// programPrefix begins the ID of a program of PATH in the snapshots and the commands of the
// desk. A desktop file ID has no "/" (docs/SPEC.md §21.2), so no program has the ID of an
// application of the menu, whatever its file is called.
const programPrefix = "program/"

// appID is the ID of the application in the snapshots and the commands of the desk.
func (k appKey) appID() string {
	if k.kind == launchers.AppProgram {
		return programPrefix + k.id
	}
	return k.id
}

// keyOf is the key of a scanned application.
func keyOf(a deskapps.App) appKey {
	if a.Kind == deskapps.KindProgram {
		return appKey{launchers.AppProgram, a.ID}
	}
	return appKey{launchers.AppDesktop, a.ID}
}

// keyOfRecord is the key of a record's application.
func keyOfRecord(r launchers.Record) appKey { return appKey{r.App.Kind, r.App.ID} }

// state is what the desk knows; a new one replaces the old one, and none is changed after that.
type state struct {
	scanned bool
	apps    []deskapps.App
	// theme is the name of the user's icon theme, read by the scan.
	theme   string
	records []launchers.Record
	// marks are the marks of the launchers, by launcher name.
	marks map[string]marks
}

// marks are what the files of the machine say about a launcher.
type marks struct {
	appMissing bool
	otherGtube bool
}

// launchersOf are the names of the launchers of every application.
func (s *state) launchersOf() map[appKey][]string {
	out := map[appKey][]string{}
	for _, r := range s.records {
		if r.Broken == "" {
			out[keyOfRecord(r)] = append(out[keyOfRecord(r)], r.Name)
		}
	}
	return out
}

// appsOf are applications as the window shows them; nil for none.
func appsOf(list []deskapps.App, names map[appKey][]string) []App {
	if len(list) == 0 {
		return nil
	}
	out := make([]App, 0, len(list))
	for _, a := range list {
		kind := KindMenu
		if a.Kind == deskapps.KindProgram {
			kind = KindProgram
		}
		out = append(out, App{
			ID: keyOf(a).appID(), Kind: kind, Name: a.Name, Program: a.Program, ProgramName: a.ProgramName,
			Hidden: a.NoDisplay, Terminal: kind == KindMenu && a.Terminal, Unsupported: a.Unsupported, Flatpak: a.Flatpak,
			Launchers: slices.Clone(names[keyOf(a)]),
		})
	}
	return out
}

// Snapshot returns what the window draws from. It reads memory only.
func (d *Desk) Snapshot() Snapshot {
	s := d.current()
	snap := Snapshot{Scanned: s.scanned, Bin: d.shownBin(), BinInPath: d.dirs.BinInPath()}
	snap.Apps = appsOf(s.apps, s.launchersOf())
	found := map[appKey]bool{}
	for _, a := range s.apps {
		found[keyOf(a)] = true
	}
	for _, r := range s.records {
		if r.Broken != "" {
			snap.Launchers = append(snap.Launchers, Launcher{Name: r.Name, Broken: sanitize.Display(r.Broken, maxPath)})
			continue
		}
		l := Launcher{
			Name: r.Name, MenuName: sanitize.Display(r.MenuName, launchers.MaxMenuNameLen), Program: sanitize.Display(r.App.Program, maxPath),
			Flatpak: sanitize.Display(r.App.Flatpak, maxPath),
			InMenu:  r.InMenu, InBin: r.InBin, AppMissing: s.marks[r.Name].appMissing, OtherGtube: s.marks[r.Name].otherGtube,
		}
		if found[keyOfRecord(r)] {
			l.AppID = keyOfRecord(r).appID()
		}
		snap.Launchers = append(snap.Launchers, l)
	}
	return snap
}

// Search gives the applications that the list of the window shows (docs/SPEC.md §21.3), with
// their marks. It reads memory only.
func (d *Desk) Search(text string, filter Filter, hidden bool) []App {
	s := d.current()
	f := deskapps.FilterAll
	switch filter {
	case FilterMenu:
		f = deskapps.FilterMenu
	case FilterPrograms:
		f = deskapps.FilterPrograms
	}
	return appsOf(deskapps.Search(s.apps, text, f, hidden), s.launchersOf())
}

// shownBin is the user's folder of programs as the window shows it: with "~" for the home
// folder.
func (d *Desk) shownBin() string {
	bin := d.dirs.Bin
	if rest, ok := strings.CutPrefix(bin, d.home+string(os.PathSeparator)); ok && d.home != "" {
		bin = "~" + string(os.PathSeparator) + rest
	}
	return sanitize.Display(bin, maxPath)
}
