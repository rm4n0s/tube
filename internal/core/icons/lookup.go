// SPDX-License-Identifier: GPL-2.0-only

package icons

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/tube/internal/core/deskapps"
)

// TagIconLookupCancelled is the Tag of the error that Lookup returns when its context has ended.
const TagIconLookupCancelled = "IconLookupCancelled"

// Format is the file format of a Source.
type Format string

// The formats that Lookup returns. The value is the file's extension.
const (
	// FormatSVG is a scalable vector image (.svg).
	FormatSVG Format = "svg"
	// FormatPNG is a PNG image (.png).
	FormatPNG Format = "png"
	// FormatXPM is an X pixmap (.xpm), the last resort: Compose cannot draw it.
	FormatXPM Format = "xpm"
)

// Source is the file that Lookup chose for an icon. The zero Source is no icon.
type Source struct {
	// Path is the absolute path of the image file.
	Path string
	// Format is the file's format.
	Format Format
	// Size is the image's size in real pixels (the directory's Size times its Scale). It is 0
	// for a scalable icon and for an icon whose size is not known: an absolute path and an
	// icon without a theme.
	Size int
}

// Found says whether the source is an icon.
func (s Source) Found() bool {
	return s.Path != ""
}

// defaultTheme is the theme that every lookup ends with, and the theme in use when no setting
// names one.
const defaultTheme = "hicolor"

// Lookup finds the image file for the Icon value of an application (docs/SPEC.md §21.5).
//
// An absolute value is the file itself when it exists; its format is its extension. Anything
// else is the name of an icon (a .svg, .png or .xpm at its end is dropped, as many desktops do)
// that is looked up in the theme themeName, the themes that it inherits from, and hicolor;
// then, without a theme, in the base folders and the pixmaps folders of dirs. An .xpm file is
// used only when no SVG and no PNG is anywhere.
//
// This is "the largest first", not the Icon Theme Specification's "closest to a size": the icon
// is the source of a launcher's icon, so the best file is the one with the most detail. In a
// theme that is, in this order: an SVG in a Scalable directory; then the largest size of the
// Fixed and Threshold directories (a directory of Scale 2 counts twice its Size), where an SVG
// wins over a PNG of the same size.
//
// When nothing is found the Source is the zero one, without an error: an application without an
// icon gets a letter (Compose). A file that cannot be looked at is not an icon. The only error
// is a context that has ended (TagIconLookupCancelled). Lookup keeps nothing between calls.
func Lookup(ctx context.Context, dirs deskapps.Dirs, themeName, iconValue string) (Source, error) {
	src := lookup(ctx, dirs, themeName, iconValue)
	if err := ctx.Err(); err != nil {
		return Source{}, errors.NewErr(TagIconLookupCancelled, err)
	}
	return src, nil
}

// lookup is Lookup without the error: when the context ends it stops and finds nothing.
func lookup(ctx context.Context, dirs deskapps.Dirs, themeName, iconValue string) Source {
	if filepath.IsAbs(iconValue) {
		if f, ok := formatOf(iconValue); ok && fileExists(iconValue) {
			return Source{Path: iconValue, Format: f}
		}
		return Source{}
	}
	name := stripExt(iconValue)
	if !validName(name) {
		return Source{}
	}
	if !validName(themeName) {
		themeName = defaultTheme
	}

	w := &chain{dirs: dirs, seen: map[string]bool{}}
	for pass, exts := range [][]Format{{FormatSVG, FormatPNG}, {FormatXPM}} {
		if pass == 0 {
			if src, ok := w.walk(ctx, themeName, name, exts); ok {
				return src
			}
			if src, ok := w.walk(ctx, defaultTheme, name, exts); ok {
				return src
			}
		} else {
			// The first pass found nothing, so it walked the whole chain.
			for _, th := range w.order {
				if src, ok := findInTheme(ctx, th, name, exts); ok {
					return src
				}
			}
		}
		if src, ok := findUnthemed(ctx, dirs, name, exts); ok {
			return src
		}
	}
	return Source{}
}

// chain walks a theme and its parents, loading each index.theme once.
type chain struct {
	dirs deskapps.Dirs
	seen map[string]bool
	// order holds the themes that were loaded, in the order in which they were searched.
	order []Theme
}

// walk searches the theme, then, depth first, the themes that it inherits from. A theme that
// was visited (a loop of Inherits, or hicolor reached twice) is passed over, and so is a theme
// without an index.theme.
func (w *chain) walk(ctx context.Context, theme, name string, exts []Format) (Source, bool) {
	if w.seen[theme] || ctx.Err() != nil {
		return Source{}, false
	}
	w.seen[theme] = true
	th, ok := LoadTheme(ctx, w.dirs, theme)
	if !ok {
		return Source{}, false
	}
	w.order = append(w.order, th)
	if src, ok := findInTheme(ctx, th, name, exts); ok {
		return src, true
	}
	for _, parent := range th.Inherits {
		if src, ok := w.walk(ctx, parent, name, exts); ok {
			return src, true
		}
	}
	return Source{}, false
}

// findInTheme looks for name in one theme, in every base folder that has the theme's folder.
// exts are in the order of preference at the same size.
func findInTheme(ctx context.Context, th Theme, name string, exts []Format) (Source, bool) {
	if slices.Contains(exts, FormatSVG) {
		for _, d := range th.Directories {
			if d.Type != DirScalable {
				continue
			}
			if ctx.Err() != nil {
				return Source{}, false
			}
			for _, root := range th.roots {
				if path := filepath.Join(root, d.Path, name+".svg"); fileExists(path) {
					return Source{Path: path, Format: FormatSVG}, true
				}
			}
		}
	}

	// The other directories, the largest first. A scalable directory is searched only for the
	// formats other than SVG, which the loop above tried.
	dirs := slices.Clone(th.Directories)
	sort.SliceStable(dirs, func(i, j int) bool { return dirs[i].pixels() > dirs[j].pixels() })
	for start := 0; start < len(dirs); {
		end := start
		for end < len(dirs) && dirs[end].pixels() == dirs[start].pixels() {
			end++
		}
		// Directories of the same size: the formats in the order of preference first, so an
		// SVG in any of them wins over a PNG in any of them.
		for _, ext := range exts {
			for _, d := range dirs[start:end] {
				if d.Type == DirScalable && ext == FormatSVG {
					continue
				}
				if ctx.Err() != nil {
					return Source{}, false
				}
				for _, root := range th.roots {
					if path := filepath.Join(root, d.Path, name+"."+string(ext)); fileExists(path) {
						return Source{Path: path, Format: ext, Size: d.pixels()}, true
					}
				}
			}
		}
		start = end
	}
	return Source{}, false
}

// findUnthemed looks for <folder>/<name>.<ext> in every base folder, then in every pixmaps
// folder (Icon Theme Specification, "LookupFallbackIcon").
func findUnthemed(ctx context.Context, dirs deskapps.Dirs, name string, exts []Format) (Source, bool) {
	for _, folder := range append(slices.Clone(dirs.IconBases), dirs.Pixmaps...) {
		if ctx.Err() != nil {
			return Source{}, false
		}
		for _, ext := range exts {
			if path := filepath.Join(folder, name+"."+string(ext)); fileExists(path) {
				return Source{Path: path, Format: ext}, true
			}
		}
	}
	return Source{}, false
}

// fileExists says whether path is a file, or a link to one. A path that cannot be looked at is
// not one.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// formatOf returns the format of the file called path, from its extension.
func formatOf(path string) (Format, bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".svg":
		return FormatSVG, true
	case ".png":
		return FormatPNG, true
	case ".xpm":
		return FormatXPM, true
	}
	return "", false
}

// stripExt drops a .svg, .png or .xpm at the end of an icon's name. Other dots are part of the
// name (org.gnome.Calculator).
func stripExt(name string) string {
	if _, ok := formatOf(name); ok {
		return strings.TrimSuffix(name, filepath.Ext(name))
	}
	return name
}
