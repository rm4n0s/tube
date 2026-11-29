// SPDX-License-Identifier: GPL-2.0-only

package launchers

import (
	"context"
	"os"
	"path/filepath"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/tube/internal/core/deskapps"
)

// The Tags of the errors of Remove.
const (
	// TagLauncherRemoveCancelled is the Tag of a Remove whose context has ended.
	TagLauncherRemoveCancelled = "LauncherRemoveCancelled"
	// TagLauncherRemoveFailed is the Tag of a file or a folder of a launcher that cannot be
	// deleted.
	TagLauncherRemoveFailed = "LauncherRemoveFailed"
)

// Remove removes a launcher (docs/SPEC.md §21.4): it deletes the files of the record that are
// still gtube's for this launcher (their first lines name it), leaves a file that no longer is
// (left lists them, for the message), and then deletes the launcher's folder with its record. A
// file that is gone is no error. Of a broken record only the folder is deleted, and no other
// file. A record whose name is not a launcher name is refused (CheckName). When it deletes the
// launcher's icon it sets the time of change of the user's folder of the hicolor theme, so that
// the desktops forget the icon (touchIconTheme).
func (s *Store) Remove(ctx context.Context, dirs deskapps.Dirs, rec Record) (left []string, err error) {
	if err := CheckName(rec.Name); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, errors.NewErr(TagLauncherRemoveCancelled, err).SetMetadata("launcher", rec.Name)
	}
	var doomed []string
	if rec.Broken == "" {
		for _, f := range rec.Files {
			switch ownerOf(f.Path, rec.Name) {
			case ours:
				doomed = append(doomed, f.Path)
			case foreign:
				left = append(left, f.Path)
			}
		}
	}
	icon := false
	for _, path := range append(doomed, s.folder(rec.Name)) {
		if err := os.RemoveAll(path); err != nil {
			return left, errors.NewErr(TagLauncherRemoveFailed, err).SetMetadata("path", path, "launcher", rec.Name)
		}
		icon = icon || path == filepath.Join(dirs.UserIcons, rec.Name+".svg")
	}
	if icon {
		// The launcher is removed: a desktop that still has its icon in a cache shows it nowhere,
		// because no desktop entry names it any more.
		_ = touchIconTheme(dirs)
	}
	return left, nil
}
