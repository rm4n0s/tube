// SPDX-License-Identifier: GPL-2.0-only

package icons

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/rm4n0s/tube/internal/core/deskapps"
	"github.com/rm4n0s/tube/internal/core/storage"
)

// The limits of an index.theme, which is a file that anything installed could write.
const (
	// maxIndexBytes is the largest index.theme that is read.
	maxIndexBytes = 1 << 20
	// maxDirectories is the most directories of a theme that are kept.
	maxDirectories = 2048
)

// DirType is the Type key of a directory in index.theme.
type DirType string

// The values of the Type key (Icon Theme Specification, "File Formats").
const (
	// DirFixed holds icons of exactly Size.
	DirFixed DirType = "Fixed"
	// DirScalable holds scalable icons that suit sizes from MinSize to MaxSize.
	DirScalable DirType = "Scalable"
	// DirThreshold holds icons of Size that suit sizes within Threshold of it. It is the
	// default when the key is missing or unknown.
	DirThreshold DirType = "Threshold"
)

// Directory is one directory of a [Theme], from its group in index.theme.
type Directory struct {
	// Path is the directory's path below the theme folder, e.g. "48x48/apps".
	Path string
	// Size is the nominal size in pixels, before Scale.
	Size int
	// Scale is the Scale key (default 1): 2 means the images are for HiDPI screens.
	Scale int
	// Type is the Type key (default [DirThreshold]).
	Type DirType
	// MinSize is the smallest size a [DirScalable] directory suits (default Size).
	MinSize int
	// MaxSize is the largest size a [DirScalable] directory suits (default Size).
	MaxSize int
	// Threshold is the range of a [DirThreshold] directory (default 2).
	Threshold int
}

// pixels is the size of the images of d in real pixels, the number "largest first"
// compares. A scalable directory counts at its MaxSize.
func (d Directory) pixels() int {
	if d.Type == DirScalable {
		return d.MaxSize * d.Scale
	}
	return d.Size * d.Scale
}

// Theme is an icon theme: its index.theme and the folders that hold its icons.
type Theme struct {
	// Name is the theme's folder name in the icon base directories.
	Name string
	// Inherits is the Inherits key: the themes to look in when this one lacks an icon.
	Inherits []string
	// Directories are the Directories and ScaledDirectories of index.theme, in its order.
	// A directory with no group in index.theme, or with no valid Size, is left out.
	Directories []Directory

	// roots are the existing <base>/<Name> folders, in the order of the base folders. The
	// directories of a theme are looked up in every one of them.
	roots []string
}

// LoadTheme loads the theme called name. Its index.theme is the first that is found in the base
// folders of dirs (dirs.IconBases); its directories are then looked up in every base folder that
// has a folder of that name, as the Icon Theme Specification says. A broken index.theme is not a
// failure: its bad lines and directory groups are passed over. ok is false when no base folder
// has an index.theme for the name that can be read (one of more than 1 MiB is not read), and
// when the context has ended.
func LoadTheme(ctx context.Context, dirs deskapps.Dirs, name string) (th Theme, ok bool) {
	if !validName(name) {
		return Theme{}, false
	}
	var roots []string
	var index []byte
	found := false
	for _, base := range dirs.IconBases {
		if ctx.Err() != nil {
			return Theme{}, false
		}
		root := filepath.Join(base, name)
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			continue
		}
		roots = append(roots, root)
		if found {
			continue
		}
		data, err := storage.ReadFile(ctx, filepath.Join(root, "index.theme"), maxIndexBytes)
		if err != nil {
			continue
		}
		index, found = data, true
	}
	if !found {
		return Theme{}, false
	}
	th = parseIndexTheme(index)
	th.Name = name
	th.roots = roots
	return th, true
}

// parseIndexTheme reads the [Icon Theme] group and the group of every directory it lists.
func parseIndexTheme(data []byte) Theme {
	f := parseINI(data)
	const group = "Icon Theme"
	var th Theme
	for _, p := range f.list(group, "Inherits") {
		if validName(p) {
			th.Inherits = append(th.Inherits, p)
		}
	}
	seen := map[string]bool{}
	names := append(f.list(group, "Directories"), f.list(group, "ScaledDirectories")...)
	for _, p := range names {
		if seen[p] || !filepath.IsLocal(p) {
			continue
		}
		seen[p] = true
		if d, ok := parseDirectory(f, p); ok && len(th.Directories) < maxDirectories {
			th.Directories = append(th.Directories, d)
		}
	}
	return th
}

// parseDirectory reads the group named path. It fails when the group is missing or has no
// valid Size; any other bad value falls back to the default of its key.
func parseDirectory(f iniFile, path string) (Directory, bool) {
	size, ok := f.intValue(path, "Size")
	if !ok || size <= 0 {
		return Directory{}, false
	}
	d := Directory{Path: path, Size: size, Scale: 1, Type: DirThreshold, MinSize: size, MaxSize: size, Threshold: 2}
	if v, ok := f.intValue(path, "Scale"); ok && v > 0 {
		d.Scale = v
	}
	if v, ok := f.get(path, "Type"); ok {
		switch DirType(v) {
		case DirFixed, DirScalable, DirThreshold:
			d.Type = DirType(v)
		}
	}
	if v, ok := f.intValue(path, "MinSize"); ok && v > 0 {
		d.MinSize = v
	}
	if v, ok := f.intValue(path, "MaxSize"); ok && v > 0 {
		d.MaxSize = v
	}
	if v, ok := f.intValue(path, "Threshold"); ok && v >= 0 {
		d.Threshold = v
	}
	return d, true
}

// validName reports whether s can be a theme or icon name: one path element.
func validName(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\x00")
}
