// SPDX-License-Identifier: GPL-2.0-only

package deskapps

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/rm4n0s/tube/internal/core/desktopentry"
	"github.com/rm4n0s/tube/internal/core/sanitize"
	"github.com/rm4n0s/tube/internal/core/storage"
)

// LauncherKey marks a desktop entry as one that gtube wrote (docs/SPEC.md §21.4): such an entry
// is a launcher, not an application.
const LauncherKey = "X-Tube-Launcher"

// The most of an entry's texts that an App keeps.
const (
	maxName    = 200
	maxComment = 500
	maxWord    = 100
	maxWords   = 50
	maxActions = 20
)

// applications reads the *.desktop files below one applications folder. An ID that an earlier
// folder has, also one that was dropped there, is not read again. A folder that does not exist
// gives nothing.
func (s *scan) applications(ctx context.Context, root string) []App {
	var found []App
	for _, path := range s.desktopFiles(ctx, root) {
		id, err := desktopentry.FileID(root, path)
		if err != nil || s.ids[id] {
			continue
		}
		s.ids[id] = true
		if !plain(path) {
			continue
		}
		if app, ok := s.loadDesktop(ctx, path, id); ok {
			found = append(found, app)
		}
	}
	return found
}

// desktopFiles lists the *.desktop files below root, with the folders below it, in the order of
// a walk (the names of a folder sorted), until the scan has read MaxEntries. A link to a file
// counts; a link to a folder is not entered. What cannot be read is passed over.
func (s *scan) desktopFiles(ctx context.Context, root string) []string {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil
	}
	var files []string
	// The separator at the end makes the walk enter a root that is a link.
	_ = filepath.WalkDir(root+string(filepath.Separator), func(path string, d fs.DirEntry, err error) error {
		switch {
		case s.entries >= MaxEntries || ctx.Err() != nil:
			return fs.SkipAll
		case err != nil:
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
		case !d.IsDir() && strings.HasSuffix(d.Name(), ".desktop"):
			s.entries++
			files = append(files, path)
		}
		return nil
	})
	return files
}

// loadDesktop makes an App of one desktop entry. ok is false for a file that is not an
// application that gtube can list: one that cannot be read or parsed or is too large, one that
// is hidden, not an application, a launcher of gtube, an entry of Tube itself, or one whose
// program is not found.
func (s *scan) loadDesktop(ctx context.Context, path, id string) (app App, ok bool) {
	data, err := storage.ReadFile(ctx, path, desktopentry.MaxFileBytes)
	if err != nil {
		return App{}, false
	}
	entry, err := desktopentry.Parse(bytes.NewReader(data))
	if err != nil {
		return App{}, false
	}
	main := entry.Main()
	switch {
	case main == nil, boolKey(main, "Hidden"), main.String("Type") != "Application", main.Has(LauncherKey):
		return App{}, false
	}
	if try := main.String("TryExec"); try != "" && !tryExecFound(try, s.dirs) {
		return App{}, false
	}
	words, err := desktopentry.SplitExec(main.String("Exec"))
	if err != nil {
		return App{}, false
	}
	cmd, ok := resolveCommand(words, s.dirs)
	if !ok || ownPrograms[filepath.Base(cmd.program)] {
		return App{}, false
	}

	app = App{
		ID:             id,
		Kind:           KindDesktop,
		Name:           sanitize.Display(main.LocaleString("Name", s.locale), maxName),
		GenericName:    sanitize.Display(main.LocaleString("GenericName", s.locale), maxName),
		Comment:        sanitize.Display(main.LocaleString("Comment", s.locale), maxComment),
		Keywords:       shownWords(main.LocaleStrings("Keywords", s.locale)),
		Categories:     shownWords(main.Strings("Categories")),
		Program:        cmd.program,
		ProgramName:    filepath.Base(cmd.program),
		Args:           cmd.args,
		FieldCodes:     cmd.codes,
		DesktopPath:    path,
		NoDisplay:      boolKey(main, "NoDisplay"),
		Terminal:       boolKey(main, "Terminal"),
		StartupWMClass: sanitize.Display(main.String("StartupWMClass"), maxName),
	}
	if icon := main.String("Icon"); plain(icon) {
		app.Icon = icon
	}
	app.Unsupported, app.Flatpak = cmd.unsupported, cmd.flatpak
	if notify, err := main.Bool("StartupNotify"); err == nil && main.Has("StartupNotify") {
		app.StartupNotify, app.HasStartupNotify = notify, true
	}
	if app.Name == "" {
		app.Name = app.ProgramName
	}
	for _, g := range entry.Actions() {
		if len(app.Actions) == maxActions {
			break
		}
		app.Actions = append(app.Actions, s.loadAction(g, cmd))
	}
	return app, true
}

// loadAction reads a [Desktop Action] group of the application whose Exec is main. An action
// whose Exec is missing or has no program that can be used is kept without a program, and
// SameProgram is false. An action of a Flatpak application runs the same program when it runs
// the same application of Flatpak with the same command; its Args then are the arguments of the
// application alone, since the application's own Args have "flatpak run" already.
func (s *scan) loadAction(g *desktopentry.Group, main command) Action {
	id, _ := g.ActionID()
	act := Action{ID: sanitize.Display(id, maxName), Name: sanitize.Display(g.LocaleString("Name", s.locale), maxName)}
	words, err := desktopentry.SplitExec(g.String("Exec"))
	if err != nil {
		return act
	}
	cmd, ok := resolveCommand(words, s.dirs)
	if !ok {
		return act
	}
	act.Program, act.Args, act.FieldCodes = cmd.program, cmd.args, cmd.codes
	act.SameProgram = resolved(cmd.program) == resolved(main.program) && main.unsupported == "" && cmd.unsupported == ""
	if main.flatpak != "" || cmd.flatpak != "" {
		act.SameProgram = act.SameProgram && cmd.flatpak == main.flatpak && cmd.flatpakCommand == main.flatpakCommand
		if act.SameProgram {
			act.Args = cmd.own
		}
	}
	return act
}

// boolKey reads a boolean key; a missing key and a value other than true and false are false.
func boolKey(g *desktopentry.Group, key string) bool {
	v, err := g.Bool(key)
	return err == nil && v
}

// shownWords makes the items of a list safe to draw: at most maxWords of them, each cut to
// maxWord characters, the empty ones left out. A list without items is nil.
func shownWords(items []string) []string {
	var out []string
	for _, item := range items {
		if len(out) == maxWords {
			break
		}
		if shown := sanitize.Display(item, maxWord); shown != "" {
			out = append(out, shown)
		}
	}
	return out
}
