// SPDX-License-Identifier: GPL-2.0-only

package deskapps

import (
	"path/filepath"
	"strings"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/tube/internal/core/storage"
)

// TagHomeNotAbsolute is the Tag of an environment whose HOME is missing or not an absolute path.
const TagHomeNotAbsolute = "HomeNotAbsolute"

// Dirs are the folders of the desktop that gtube reads and writes (docs/SPEC.md §21.2, §21.4),
// resolved once from the environment. Every path is absolute and clean, but those of Path, which
// are as PATH has them.
type Dirs struct {
	// Applications are the folders of desktop entries, in the order in which an ID is taken: the
	// user's ($XDG_DATA_HOME/applications), then <dir>/applications of each of $XDG_DATA_DIRS.
	Applications []string
	// IconBases are the folders in which an icon theme is looked for, in the order of the Icon
	// Theme Specification: $HOME/.icons, $XDG_DATA_HOME/icons, <dir>/icons of $XDG_DATA_DIRS.
	IconBases []string
	// Pixmaps are the folders of icons without a theme, <dir>/pixmaps of $XDG_DATA_DIRS.
	Pixmaps []string
	// ConfigHome is $XDG_CONFIG_HOME, else $HOME/.config: the settings files of the desktop,
	// which name the icon theme, are there.
	ConfigHome string
	// Bin is the user's folder of programs: $XDG_BIN_HOME, else $HOME/.local/bin.
	Bin string
	// UserApplications is the user's folder of desktop entries, the first of Applications.
	UserApplications string
	// UserIcons is the user's folder of scalable icons,
	// $XDG_DATA_HOME/icons/hicolor/scalable/apps.
	UserIcons string
	// UserIconTheme is the user's folder of the hicolor theme, $XDG_DATA_HOME/icons/hicolor,
	// which holds UserIcons. The desktops look into it again when its time of change changes
	// (docs/SPEC.md §21.4).
	UserIconTheme string
	// Path are the folders of PATH, in its order, without the empty ones.
	Path []string
}

// Resolve decides the folders from the environment. An XDG variable that is unset, empty or not
// an absolute path is ignored and its default is used, as the XDG Base Directory Specification
// says; the entries of XDG_DATA_DIRS that are not absolute are dropped, and when none is left the
// list is /usr/local/share and /usr/share. HOME must be an absolute path. It creates nothing.
func Resolve(env storage.Env) (Dirs, error) {
	absolute := func(name string) string {
		if dir, _ := env(name); filepath.IsAbs(dir) {
			return filepath.Clean(dir)
		}
		return ""
	}
	home := absolute("HOME")
	if home == "" {
		return Dirs{}, errors.New(TagHomeNotAbsolute, "HOME is not set or is not an absolute path, so gtube does not know the folders of the desktop")
	}
	orDefault := func(name string, elem ...string) string {
		if dir := absolute(name); dir != "" {
			return dir
		}
		return filepath.Join(append([]string{home}, elem...)...)
	}
	dataHome := orDefault("XDG_DATA_HOME", ".local", "share")

	var dataDirs []string
	value, _ := env("XDG_DATA_DIRS")
	for _, dir := range strings.Split(value, ":") {
		if filepath.IsAbs(dir) {
			dataDirs = append(dataDirs, filepath.Clean(dir))
		}
	}
	if len(dataDirs) == 0 {
		dataDirs = []string{"/usr/local/share", "/usr/share"}
	}

	d := Dirs{
		Applications:     []string{filepath.Join(dataHome, "applications")},
		IconBases:        []string{filepath.Join(home, ".icons"), filepath.Join(dataHome, "icons")},
		ConfigHome:       orDefault("XDG_CONFIG_HOME", ".config"),
		Bin:              orDefault("XDG_BIN_HOME", ".local", "bin"),
		UserApplications: filepath.Join(dataHome, "applications"),
		UserIcons:        filepath.Join(dataHome, "icons", "hicolor", "scalable", "apps"),
		UserIconTheme:    filepath.Join(dataHome, "icons", "hicolor"),
	}
	for _, dir := range dataDirs {
		d.Applications = append(d.Applications, filepath.Join(dir, "applications"))
		d.IconBases = append(d.IconBases, filepath.Join(dir, "icons"))
		d.Pixmaps = append(d.Pixmaps, filepath.Join(dir, "pixmaps"))
	}
	value, _ = env("PATH")
	for _, dir := range strings.Split(value, ":") {
		if dir != "" {
			d.Path = append(d.Path, dir)
		}
	}
	return d, nil
}

// BinInPath says whether the user's folder of programs is one of the folders of PATH. It
// compares the paths as text and follows no link.
func (d Dirs) BinInPath() bool {
	for _, dir := range d.Path {
		if filepath.Clean(dir) == d.Bin {
			return true
		}
	}
	return false
}

// Locale returns the locale in which the localized keys of a desktop entry are read: the first
// of LC_ALL, LC_MESSAGES and LANG that is not empty. "C" and "POSIX", with an encoding or not,
// mean no locale and give "".
func Locale(env storage.Env) string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		value, _ := env(name)
		if value == "" {
			continue
		}
		lang := value
		if i := strings.IndexAny(lang, ".@"); i >= 0 {
			lang = lang[:i]
		}
		if lang == "C" || lang == "POSIX" {
			return ""
		}
		return value
	}
	return ""
}
