// SPDX-License-Identifier: GPL-2.0-only

package deskapps

import (
	"context"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rm4n0s/errors"
)

// TagScanCancelled is the Tag of the error that Scan returns when its context has ended.
const TagScanCancelled = "ScanCancelled"

// The limits of a scan (docs/SPEC.md §21.2). What is beyond them is not read.
const (
	// MaxEntries is the most desktop entries that a scan reads.
	MaxEntries = 5000
	// MaxPrograms is the most programs of PATH that a scan lists.
	MaxPrograms = 20000
)

// The marks of an application that gets no launcher (docs/SPEC.md §21.2).
const (
	// SnapNotSupported is the mark of an application of snapd.
	SnapNotSupported = "Snap applications are not supported"
	// FlatpakNotRead is the mark of an entry whose "flatpak run" has an option that gtube
	// does not know.
	FlatpakNotRead = "This entry runs Flatpak with an option that gtube does not know"
)

// Kind says where an App comes from.
type Kind uint8

const (
	// KindDesktop is an application with a desktop entry.
	KindDesktop Kind = iota
	// KindProgram is a program of PATH that no listed desktop entry runs.
	KindProgram
)

// String returns "desktop" or "program".
func (k Kind) String() string {
	if k == KindProgram {
		return "program"
	}
	return "desktop"
}

// App is something that gtube can make a launcher for: a desktop entry, or a program of PATH.
// Its texts (ID, Name, GenericName, Comment, Keywords, Categories, StartupWMClass, the names of
// its actions) and its paths are safe to draw and to log; Args and the arguments of its actions
// are as the entry has them, for the launcher, which quotes them.
type App struct {
	// ID is the desktop file ID ("firefox.desktop"), or the name of a program.
	ID string
	// Kind says whether the application has a desktop entry.
	Kind Kind
	// Name is the Name of the entry in the user's locale; for a program, its file name.
	Name string
	// GenericName is the GenericName of the entry in the user's locale.
	GenericName string
	// Comment is the Comment of the entry in the user's locale.
	Comment string
	// Keywords are the Keywords of the entry in the user's locale.
	Keywords []string
	// Categories are the Categories of the entry.
	Categories []string
	// Icon is the Icon of the entry, a name or an absolute path; empty for a program.
	Icon string
	// Program is the absolute path of the program that the application runs.
	Program string
	// ProgramName is the base name of Program.
	ProgramName string
	// Args are the arguments that the entry's Exec gives the program besides its field codes
	// ("code --unity-launch %F" has "--unity-launch").
	Args []string
	// FieldCodes is the field code of the entry's Exec that stands for the files or the
	// addresses to open: none, or one of %f, %F, %u, %U.
	FieldCodes []string
	// DesktopPath is the path of the desktop entry; empty for a program.
	DesktopPath string
	// Unsupported is why the application gets no launcher (SnapNotSupported, FlatpakNotRead),
	// or empty.
	Unsupported string
	// Flatpak is the ID of the Flatpak application ("org.mozilla.firefox") when the entry runs
	// one: Program then is flatpak itself, and Args begin with "run", its options and the
	// application. Empty for every other application.
	Flatpak string
	// NoDisplay says that the entry asks not to be shown in the menu.
	NoDisplay bool
	// Terminal says that the application wants a terminal; always true for a program.
	Terminal bool
	// StartupNotify is the entry's StartupNotify, when HasStartupNotify.
	StartupNotify bool
	// HasStartupNotify says whether the entry has a StartupNotify key that is true or false.
	HasStartupNotify bool
	// StartupWMClass is the entry's StartupWMClass.
	StartupWMClass string
	// Actions are the desktop actions of the entry, in the order of its Actions key.
	Actions []Action
}

// Action is a desktop action of an entry ([Desktop Action <id>]).
type Action struct {
	// ID is the action's identifier.
	ID string
	// Name is the Name of the action in the user's locale.
	Name string
	// Program is the program that the action runs, found as the application's own; empty when
	// it could not be found.
	Program string
	// Args are the arguments of the action's Exec besides its field codes.
	Args []string
	// FieldCodes is as App.FieldCodes, for the action's Exec.
	FieldCodes []string
	// SameProgram says that Program is the same file as the application's: only such an
	// action is copied into a launcher (docs/SPEC.md §21.4).
	SameProgram bool
}

// scan is the state of one Scan.
type scan struct {
	dirs   Dirs
	locale string
	// ids are the desktop file IDs that a folder already has, the dropped ones too.
	ids map[string]bool
	// names are the names of programs that a folder of PATH already has.
	names map[string]bool
	// entries and programs count what was read, against the limits.
	entries, programs int
}

// Scan finds every application (docs/SPEC.md §21.2): the desktop entries below the folders of
// dirs.Applications, then the programs of the folders of dirs.Path, sorted by name without case,
// then by ID. locale is the locale of the localized keys (Locale). It reads files and runs
// nothing.
//
// A file or a folder that cannot be read, or that is not an application, is left out; a folder
// that does not exist is nothing. The only error is a context that has ended, looked at before
// every folder (TagScanCancelled).
func Scan(ctx context.Context, dirs Dirs, locale string) ([]App, error) {
	s := &scan{dirs: dirs, locale: locale, ids: map[string]bool{}, names: map[string]bool{}}
	type folder struct {
		path     string
		programs bool
	}
	var folders []folder
	for _, dir := range dirs.Applications {
		folders = append(folders, folder{path: dir})
	}
	for _, dir := range dirs.Path {
		// A relative folder of PATH means another folder in every working directory: a shell
		// would use it, an application of the menu cannot know what it means.
		if filepath.IsAbs(dir) {
			folders = append(folders, folder{path: filepath.Clean(dir), programs: true})
		}
	}

	var apps, programs []App
	for _, f := range folders {
		if err := ctx.Err(); err != nil {
			return nil, errors.NewErr(TagScanCancelled, err)
		}
		if f.programs {
			programs = append(programs, s.pathFolder(ctx, f.path)...)
			continue
		}
		apps = append(apps, s.applications(ctx, f.path)...)
	}

	// A program that a listed entry runs belongs to that application. The command of Flatpak
	// and of Snap does not count: "flatpak" itself is still a program of PATH, whatever
	// applications it runs.
	run := map[string]bool{}
	for _, a := range apps {
		if a.Unsupported == "" && a.Flatpak == "" {
			run[resolved(a.Program)] = true
		}
	}
	for _, p := range programs {
		if !run[resolved(p.Program)] {
			apps = append(apps, p)
		}
	}
	sort.SliceStable(apps, func(i, j int) bool {
		a, b := strings.ToLower(apps[i].Name), strings.ToLower(apps[j].Name)
		if a != b {
			return a < b
		}
		return apps[i].ID < apps[j].ID
	})
	return apps, nil
}
