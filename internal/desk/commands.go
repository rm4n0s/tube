// SPDX-License-Identifier: GPL-2.0-only

package desk

import (
	"context"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/assets"
	"github.com/rm4n0s/tube/internal/core/deskapps"
	"github.com/rm4n0s/tube/internal/core/flatpak"
	"github.com/rm4n0s/tube/internal/core/icons"
	"github.com/rm4n0s/tube/internal/core/launchers"
	"github.com/rm4n0s/tube/internal/core/sanitize"
)

// The Tags of the errors of the desk.
const (
	// TagDeskAppNotFound is the Tag of a command for an application that the last scan did
	// not find.
	TagDeskAppNotFound = "DeskAppNotFound"
	// TagLauncherNameTaken is the Tag of an install under the name of a launcher of another
	// application, or of a broken one.
	TagLauncherNameTaken = "LauncherNameTaken"
	// TagLauncherNotFound is the Tag of a remove of a launcher that is not there.
	TagLauncherNotFound = "LauncherNotFound"
	// TagDeskAppUnsupported is the Tag of an Open of an application that gets no launcher.
	TagDeskAppUnsupported = "DeskAppUnsupported"
	// TagDeskOpenFailed is the Tag of a gtube that cannot be started for an Open.
	TagDeskOpenFailed = "DeskOpenFailed"
	// TagDeskOpenCancelled is the Tag of an Open whose context has ended before it started gtube.
	TagDeskOpenCancelled = "DeskOpenCancelled"
)

// app finds an application of the last scan by the ID that the snapshots give.
func (s *state) app(appID string) (deskapps.App, error) {
	for _, a := range s.apps {
		if keyOf(a).appID() == appID {
			return a, nil
		}
	}
	return deskapps.App{}, errors.New(TagDeskAppNotFound, "the application is not one that the last scan found", "app", sanitize.Display(appID, maxPath))
}

// Icon is the application's own icon as a picture for the list of the window, cleaned
// (docs/SPEC.md §21.5). An application without an icon that can be drawn, as every program of
// PATH, has none: the window draws a sign of its own. The pictures are kept until the next scan.
func (d *Desk) Icon(ctx context.Context, appID string) (Icon, error) {
	s := d.current()
	a, err := s.app(appID)
	if err != nil {
		return Icon{}, err
	}
	d.mu.Lock()
	kept, ok := d.pictures[appID]
	d.mu.Unlock()
	if ok {
		return kept, nil
	}
	source, err := icons.Lookup(ctx, d.dirs, s.theme, a.Icon)
	if err != nil {
		return Icon{}, err
	}
	var icon Icon
	if svg, ok := icons.Picture(ctx, source); ok {
		icon.SVG = svg
	} else if ctx.Err() != nil {
		// Nothing is known about the icon: it is not kept as "no icon".
		return Icon{}, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.st == s {
		if d.pictureBytes+len(icon.SVG) > maxIconCache {
			d.pictures, d.pictureBytes = map[string]Icon{}, 0
		}
		if _, ok := d.pictures[appID]; !ok {
			d.pictures[appID] = icon
			d.pictureBytes += len(icon.SVG)
		}
	}
	return icon, nil
}

// InstalledIcon is the icon of a launcher as it is installed, as a picture for the list of the
// launchers. A launcher that is not in the menu, or whose icon is gone or is no longer gtube's
// file, has none.
func (d *Desk) InstalledIcon(ctx context.Context, name string) (Icon, error) {
	if err := launchers.CheckName(name); err != nil {
		return Icon{}, err
	}
	for _, r := range d.current().records {
		if r.Name != name || r.Broken != "" || !r.InMenu {
			continue
		}
		// The path is the desk's own, not the record's: a record is a file that anyone could
		// have changed.
		source := icons.Source{Path: filepath.Join(d.dirs.UserIcons, name+".svg"), Format: icons.FormatSVG}
		if svg, ok := icons.Picture(ctx, source); ok {
			return Icon{SVG: svg}, nil
		}
	}
	return Icon{}, nil
}

// ProgramIcon is the icon of the launcher that runs a program, as it is installed: the icon of
// gtube's tray while that program runs through it (docs/SPEC.md §20.5). It is the icon of the
// first launcher, by name, whose record names program, that is in the menu, and whose icon can be
// read. Without such a launcher there is none, and no error. It reads the records that
// Open read, and one icon.
//
// args are the arguments that gtube runs the program with. They matter for flatpak, which is the
// program of every Flatpak application: the launcher then is one of the application that "flatpak
// run" names, and a flatpak that runs no application that can be read has no launcher.
func (d *Desk) ProgramIcon(ctx context.Context, program string, args []string) (Icon, error) {
	program = filepath.Clean(program)
	id := ""
	if flatpak.IsProgram(program) {
		run, ok := flatpak.ParseRun(append([]string{program}, args...))
		if !ok {
			return Icon{}, nil
		}
		id = run.ID()
	}
	for _, r := range d.current().records {
		if r.Broken != "" || !r.InMenu || filepath.Clean(r.App.Program) != program || r.App.Flatpak != id {
			continue
		}
		icon, err := d.InstalledIcon(ctx, r.Name)
		if err != nil || icon.Found() {
			return icon, err
		}
	}
	return Icon{}, nil
}

// LauncherIcon is the icon of a launcher as Install will write it (docs/SPEC.md §21.5): the
// application's icon, or a letter, with Tube's logo over its corner. note says why the icon is a
// letter, in a sentence for the user, or is "".
func (d *Desk) LauncherIcon(ctx context.Context, appID, name, menuName string) (icon Icon, note string, err error) {
	s := d.current()
	a, err := s.app(appID)
	if err != nil {
		return Icon{}, "", err
	}
	if err := launchers.CheckName(name); err != nil {
		return Icon{}, "", err
	}
	svg, note, err := d.compose(ctx, s, a, name, menuName)
	if err != nil {
		return Icon{}, "", err
	}
	return Icon{SVG: svg}, note, nil
}

// compose writes the icon of a launcher.
func (d *Desk) compose(ctx context.Context, s *state, a deskapps.App, name, menuName string) (svg []byte, note string, err error) {
	source, err := icons.Lookup(ctx, d.dirs, s.theme, a.Icon)
	if err != nil {
		return nil, "", err
	}
	return icons.Compose(ctx, source, assets.Badge(), name, menuName)
}

// Defaults are the launcher name and the menu name that the fields of the window start with for
// an application (docs/SPEC.md §21.1): a launcher name that no launcher has yet. For an
// application that is not known both are "". It reads memory only.
func (d *Desk) Defaults(appID string) (name, menuName string) {
	s := d.current()
	a, err := s.app(appID)
	if err != nil {
		return "", ""
	}
	taken := func(name string) bool {
		for _, r := range s.records {
			if r.Name == name {
				return true
			}
		}
		return false
	}
	return launchers.DefaultName(a, taken), launchers.DefaultMenuName(a)
}

// Install installs a launcher for an application of the last scan, or installs it again over
// its own files when the application already has a launcher of that name (an update)
// (docs/SPEC.md §21.4). A name that a launcher of another application has, or a broken one, is
// refused: no two launchers have the same name.
func (d *Desk) Install(ctx context.Context, appID string, spec Spec) error {
	d.writes.Lock()
	defer d.writes.Unlock()
	s := d.current()
	a, err := s.app(appID)
	if err != nil {
		return err
	}
	if err := launchers.CheckName(spec.Name); err != nil {
		return err
	}
	if err := launchers.CheckMenuName(spec.MenuName); err != nil {
		return err
	}
	records, err := d.store.List(ctx)
	if err != nil {
		return err
	}
	for _, r := range records {
		if r.Name == spec.Name && (r.Broken != "" || keyOfRecord(r) != keyOf(a)) {
			return errors.New(TagLauncherNameTaken, "another launcher has this name", "name", spec.Name)
		}
	}
	var icon []byte
	if spec.InMenu {
		if icon, _, err = d.compose(ctx, s, a, spec.Name, spec.MenuName); err != nil {
			return err
		}
	}
	full := launchers.Spec{Name: spec.Name, MenuName: spec.MenuName, InMenu: spec.InMenu, InBin: spec.InBin, Gtube: d.opts.Gtube}
	if _, err := d.store.Install(ctx, d.dirs, a, icon, full); err != nil {
		return err
	}
	return d.reload(ctx)
}

// Remove removes a launcher (docs/SPEC.md §21.4). left are the files that it did not delete
// because they are no longer gtube's, as paths that are safe to draw.
func (d *Desk) Remove(ctx context.Context, name string) (left []string, err error) {
	d.writes.Lock()
	defer d.writes.Unlock()
	if err := launchers.CheckName(name); err != nil {
		return nil, err
	}
	records, err := d.store.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range records {
		if r.Name != name {
			continue
		}
		paths, err := d.store.Remove(ctx, d.dirs, r)
		if err != nil {
			return nil, err
		}
		for _, p := range paths {
			left = append(left, sanitize.Display(p, maxPath))
		}
		return left, d.reload(ctx)
	}
	return nil, errors.New(TagLauncherNotFound, "there is no launcher of this name", "name", name)
}

// Open starts the application through Tube, as its launcher does (docs/SPEC.md §21.6): this
// gtube, with the application's program and the arguments of its entry, in a session of its own,
// so that it lives on when the menu window is closed and a key of the terminal does not reach it.
// The new gtube asks for the VPN in its own window; Open does not wait for it. An application that
// gets no launcher is refused.
func (d *Desk) Open(ctx context.Context, appID string) error {
	a, err := d.current().app(appID)
	if err != nil {
		return err
	}
	if a.Unsupported != "" {
		return errors.New(TagDeskAppUnsupported, "the application cannot run through Tube", "app", sanitize.Display(appID, maxPath), "reason", a.Unsupported)
	}
	if err := ctx.Err(); err != nil {
		return errors.NewErr(TagDeskOpenCancelled, err)
	}
	// The same words as the launcher's program (launchers.Script): "--" ends gtube's options.
	cmd := exec.Command(d.opts.Gtube, append([]string{"--", a.Program}, a.Args...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return errors.NewErr(TagDeskOpenFailed, err).SetMetadata("gtube", sanitize.Display(d.opts.Gtube, maxPath))
	}
	// The new gtube is on its own, as one that the menu of the desktop starts: it ends when its
	// application ends, and says in its own window what went wrong. The goroutine only reaps it,
	// so that no zombie is left while the menu window is open; it ends with that gtube.
	wait := cmd.Wait
	go func() { _ = wait() }()
	return nil
}
