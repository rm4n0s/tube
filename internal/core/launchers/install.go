// SPDX-License-Identifier: GPL-2.0-only

package launchers

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/tube/internal/core/deskapps"
	"github.com/rm4n0s/tube/internal/core/desktopentry"
	"github.com/rm4n0s/tube/internal/core/sanitize"
	"github.com/rm4n0s/tube/internal/core/storage"
)

// The Tags of the errors of Install.
const (
	// TagLauncherUnsupported is the Tag of an application that gets no launcher.
	TagLauncherUnsupported = "LauncherUnsupported"
	// TagLauncherNowhere is the Tag of a launcher that is neither in the menu nor in the
	// user's folder of programs.
	TagLauncherNowhere = "LauncherNowhere"
	// TagLauncherPathInvalid is the Tag of a path of gtube or of the application that is not
	// absolute.
	TagLauncherPathInvalid = "LauncherPathInvalid"
	// TagLauncherIconUnmarked is the Tag of an icon that does not name the launcher.
	TagLauncherIconUnmarked = "LauncherIconUnmarked"
	// TagLauncherFileExists is the Tag of a file that is in the launcher's place and that
	// gtube did not make; the metadata "path" names it.
	TagLauncherFileExists = "LauncherFileExists"
	// TagLauncherFolderFailed is the Tag of a folder of the desktop that cannot be made.
	TagLauncherFolderFailed = "LauncherFolderFailed"
	// TagLauncherModeFailed is the Tag of a file whose mode cannot be set.
	TagLauncherModeFailed = "LauncherModeFailed"
	// TagLauncherIconThemeFailed is the Tag of the user's folder of the hicolor theme whose time
	// of change cannot be set, so the desktop would not see the launcher's icon.
	TagLauncherIconThemeFailed = "LauncherIconThemeFailed"
)

// The modes of what gtube installs for the desktop (docs/SPEC.md §5): the desktop must read it,
// and none of it holds a secret.
const (
	programMode os.FileMode = 0o755
	desktopMode os.FileMode = 0o644
	folderMode  os.FileMode = 0o755
)

// markHead is how much of a file is read to see whose it is.
const markHead = 1024

// target is one file that an install writes.
type target struct {
	path string
	data []byte
	mode os.FileMode
	// desktop says that the file's folder is one of the desktop, made with folderMode when it
	// is missing; the other folder is the launcher's own, which exists.
	desktop bool
	// existed says that the file was there, and gtube's, before the install.
	existed bool
}

// ownership is whose a file is.
type ownership uint8

const (
	// missing is a path with nothing at it.
	missing ownership = iota
	// ours is a file whose first lines name the launcher.
	ours
	// foreign is anything else: a file of someone else, a link, a folder, a file that cannot
	// be read.
	foreign
)

// ownerOf says whose the file at path is, for the launcher called name (docs/SPEC.md §21.4,
// "Whose file it is"): it is gtube's when it is a regular file whose first lines have the line
// "# tube-launcher: <name>" (the program, the desktop entry) or the comment
// "<!-- tube-launcher: <name> -->" (the icon).
func ownerOf(path, name string) ownership {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return missing
	}
	if err != nil || !info.Mode().IsRegular() {
		return foreign
	}
	f, err := os.Open(path)
	if err != nil {
		return foreign
	}
	head, err := io.ReadAll(io.LimitReader(f, markHead))
	_ = f.Close() // a file that was only read loses nothing when its close fails
	if err != nil {
		return foreign
	}
	if bytes.Contains(head, []byte("\n# "+markPrefix+name+"\n")) || bytes.Contains(head, []byte("<!-- "+markPrefix+name+" -->")) {
		return ours
	}
	return foreign
}

// Install installs a launcher for an application, or installs it again over its own files (an
// update): the icon, the program, the desktop entry, and the record last, each written to a
// temporary file and renamed (docs/SPEC.md §21.4). icon is the launcher's icon as icons.Compose
// wrote it for this name; it is installed with the desktop entry. The record is returned.
//
// Before anything is written every file is looked at: one that is missing is written, one that
// is gtube's for this launcher is written over, and anything else stops the install with
// TagLauncherFileExists, which names it, and nothing is written. A folder of the desktop that is
// missing is made with mode 0755; one that exists is not changed. When a write fails, the files
// that this call made are removed. A file of the launcher's earlier install that the new one no
// longer has (a desktop entry, after "In the application menu" was turned off) is removed.
func (s *Store) Install(ctx context.Context, dirs deskapps.Dirs, app deskapps.App, icon []byte, spec Spec) (Record, error) {
	if err := CheckName(spec.Name); err != nil {
		return Record{}, err
	}
	if err := CheckMenuName(spec.MenuName); err != nil {
		return Record{}, err
	}
	switch {
	case app.Unsupported != "":
		return Record{}, errors.New(TagLauncherUnsupported, "the application gets no launcher", "app", app.ID, "reason", app.Unsupported)
	case !spec.InMenu && !spec.InBin:
		return Record{}, errors.New(TagLauncherNowhere, "a launcher is in the application menu, in the folder of programs, or in both", "launcher", spec.Name)
	case !filepath.IsAbs(spec.Gtube) || !filepath.IsAbs(app.Program):
		return Record{}, errors.New(TagLauncherPathInvalid, "the paths of gtube and of the application must be absolute",
			"gtube", sanitize.Display(spec.Gtube, 4096), "program", sanitize.Display(app.Program, 4096))
	}

	// What will be written, in the order of the writes.
	folder := s.folder(spec.Name)
	program := target{path: filepath.Join(folder, programFile), mode: storage.DirMode}
	if spec.InBin {
		program = target{path: filepath.Join(dirs.Bin, spec.Name), mode: programMode, desktop: true}
	}
	var err error
	if program.data, err = Script(spec.Name, spec.Gtube, app.Program, app.Args); err != nil {
		return Record{}, err
	}
	targets := []target{program}
	if spec.InMenu {
		if !bytes.Contains(icon[:min(len(icon), markHead)], []byte("<!-- "+markPrefix+spec.Name+" -->")) {
			return Record{}, errors.New(TagLauncherIconUnmarked, "the icon does not name the launcher in its first lines", "launcher", spec.Name)
		}
		entry, err := Entry(spec, app, program.path)
		if err != nil {
			return Record{}, err
		}
		var text bytes.Buffer
		if err := desktopentry.Write(&text, entry); err != nil {
			return Record{}, err
		}
		targets = []target{
			{path: filepath.Join(dirs.UserIcons, spec.Name+".svg"), data: icon, mode: desktopMode, desktop: true},
			program,
			{path: filepath.Join(dirs.UserApplications, spec.Name+".desktop"), data: text.Bytes(), mode: desktopMode, desktop: true},
		}
	}

	// Whose every file is, before any write.
	for i := range targets {
		switch ownerOf(targets[i].path, spec.Name) {
		case foreign:
			return Record{}, errors.New(TagLauncherFileExists, "a file that gtube did not make is in the launcher's place",
				"path", targets[i].path, "launcher", spec.Name)
		case ours:
			targets[i].existed = true
		}
	}

	old := s.read(ctx, spec.Name)
	rec := Record{
		Version:  recordVersion,
		Name:     spec.Name,
		MenuName: spec.MenuName,
		Created:  s.Now().UTC(),
		App:      RecordApp{Kind: AppDesktop, ID: app.ID, Program: app.Program, Flatpak: app.Flatpak},
		Gtube:    spec.Gtube,
		InMenu:   spec.InMenu,
		InBin:    spec.InBin,
	}
	if app.Kind == deskapps.KindProgram {
		rec.App.Kind = AppProgram
	}
	if old.Broken == "" && !old.Created.IsZero() {
		rec.Created = old.Created
	}

	if err := storage.EnsureDir(ctx, folder); err != nil {
		return Record{}, err
	}
	var written []target
	undo := func() {
		for _, t := range written {
			if !t.existed {
				_ = os.Remove(t.path) // the error that stopped the install is the one that matters
			}
		}
	}
	for _, t := range targets {
		if err := writeTarget(ctx, t); err != nil {
			undo()
			return Record{}, err
		}
		written = append(written, t)
		sum := sha256.Sum256(t.data)
		rec.Files = append(rec.Files, RecordFile{Path: t.path, SHA256: hex.EncodeToString(sum[:])})
	}
	if spec.InMenu {
		if err := touchIconTheme(dirs); err != nil {
			undo()
			return Record{}, err
		}
	}
	// The record lists the program first.
	slices.SortStableFunc(rec.Files, func(a, b RecordFile) int {
		switch {
		case a.Path == program.path:
			return -1
		case b.Path == program.path:
			return 1
		}
		return 0
	})
	if err := s.write(ctx, rec); err != nil {
		undo()
		return Record{}, err
	}

	// What the launcher had and no longer has.
	iconPath := filepath.Join(dirs.UserIcons, spec.Name+".svg")
	for _, f := range old.Files {
		kept := slices.ContainsFunc(rec.Files, func(n RecordFile) bool { return n.Path == f.Path })
		if !kept && ownerOf(f.Path, spec.Name) == ours {
			_ = os.Remove(f.Path) // a file that stays is only a file that the user can delete
			if f.Path == iconPath {
				// No desktop entry names the icon any more: a desktop that still has it in its
				// cache shows it nowhere.
				_ = touchIconTheme(dirs)
			}
		}
	}
	return rec, nil
}

// touchIconTheme sets the time of change of the user's folder of the hicolor theme to now
// (docs/SPEC.md §21.4). GTK, GNOME Shell and KDE look for new icons in a theme only when the time
// of change of its folder changes, and trust an icon-theme.cache of the folder that is not older
// than it; an icon that is written deeper (scalable/apps) changes neither, so without this a new
// launcher's icon is not found until the user logs in again. The folder exists: the icon was
// just written into it.
func touchIconTheme(dirs deskapps.Dirs) error {
	now := time.Now()
	if err := os.Chtimes(dirs.UserIconTheme, now, now); err != nil {
		return errors.NewErr(TagLauncherIconThemeFailed, err).SetMetadata("dir", dirs.UserIconTheme)
	}
	return nil
}

// writeTarget writes one file of a launcher with its mode, in a folder that it makes when the
// folder is one of the desktop and is missing.
func writeTarget(ctx context.Context, t target) error {
	if t.desktop {
		if err := makeDesktopDir(filepath.Dir(t.path)); err != nil {
			return err
		}
	}
	if err := storage.WriteFileAtomic(ctx, t.path, t.data); err != nil {
		return err
	}
	if err := os.Chmod(t.path, t.mode); err != nil {
		return errors.NewErr(TagLauncherModeFailed, err).SetMetadata("path", t.path)
	}
	return nil
}

// makeDesktopDir makes a folder of the desktop, and the folders above it that are missing, with
// mode 0755 whatever the umask is. A folder that exists is not changed (docs/SPEC.md §5).
func makeDesktopDir(dir string) error {
	var absent []string
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil || filepath.Dir(d) == d {
			break
		}
		absent = append(absent, d)
	}
	// From the outermost down. An index, not an iterator: the route of the error has no frame of
	// an iterator then.
	for i := len(absent) - 1; i >= 0; i-- {
		d := absent[i]
		err := os.Mkdir(d, folderMode)
		if err == nil {
			// The mode of Mkdir is cut by the umask.
			err = os.Chmod(d, folderMode)
		}
		if err != nil && !os.IsExist(err) {
			return errors.NewErr(TagLauncherFolderFailed, err).SetMetadata("dir", dir)
		}
	}
	return nil
}
