// SPDX-License-Identifier: GPL-2.0-only

package icons

import (
	"context"
	"path/filepath"

	"github.com/rm4n0s/tube/internal/core/deskapps"
	"github.com/rm4n0s/tube/internal/core/storage"
)

// CurrentTheme returns the name of the user's icon theme. It reads, in this order and
// without running anything: gtk-icon-theme-name in the [Settings] group of
// <ConfigHome>/gtk-4.0/settings.ini and of <ConfigHome>/gtk-3.0/settings.ini, then Theme
// in the [Icons] group of <ConfigHome>/kdeglobals. When none names a theme, it is
// "hicolor". A file that cannot be read is skipped, and a cancelled ctx gives "hicolor".
func CurrentTheme(ctx context.Context, dirs deskapps.Dirs) string {
	sources := []struct{ file, group, key string }{
		{filepath.Join("gtk-4.0", "settings.ini"), "Settings", "gtk-icon-theme-name"},
		{filepath.Join("gtk-3.0", "settings.ini"), "Settings", "gtk-icon-theme-name"},
		{"kdeglobals", "Icons", "Theme"},
	}
	for _, s := range sources {
		if ctx.Err() != nil {
			return defaultTheme
		}
		data, err := storage.ReadFile(ctx, filepath.Join(dirs.ConfigHome, s.file), maxIndexBytes)
		if err != nil {
			continue
		}
		if v, ok := parseINI(data).get(s.group, s.key); ok && validName(v) {
			return v
		}
	}
	return defaultTheme
}
