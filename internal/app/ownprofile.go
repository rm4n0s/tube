// SPDX-License-Identifier: GPL-2.0-only

package app

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/rm4n0s/tube/internal/core/flatpak"
	"github.com/rm4n0s/tube/internal/core/sandbox"
	"github.com/rm4n0s/tube/internal/core/sanitize"
	"github.com/rm4n0s/tube/internal/core/storage"
)

// ownProfilePrograms are the programs that get a profile of their own from Tube (docs/SPEC.md
// §8.7): started a second time on a profile that is already open, they hand the start over to
// the program that runs, which is outside the VPN, and no setting of theirs stops that. On
// another profile they start by themselves, inside the namespace.
var ownProfilePrograms = []string{"firefox", "thunderbird"}

// ownProfileProgram says whether the application is one of ownProfilePrograms, and which: the
// name of its file is the program's ("firefox"), or begins with it and a "-" ("firefox-esr").
func ownProfileProgram(argv0 string) (string, bool) {
	base := strings.ToLower(filepath.Base(argv0))
	for _, name := range ownProfilePrograms {
		if base == name || strings.HasPrefix(base, name+"-") {
			return name, true
		}
	}
	return "", false
}

// choosesProfile says whether the arguments choose a profile themselves: -P, --profile or
// --ProfileManager, with one "-" or two, in any case, also as "--profile=...".
func choosesProfile(args []string) bool {
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		option, _, _ := strings.Cut(strings.ToLower(strings.TrimLeft(arg, "-")), "=")
		switch option {
		case "p", "profile", "profilemanager":
			return true
		}
	}
	return false
}

// ownProfile is how one of ownProfilePrograms is started on a profile that Tube keeps.
type ownProfile struct {
	// name is the program, as ownProfilePrograms has it.
	name string
	// folder is the name of the profile's folder in the state folder.
	folder string
	// argv is the command line that runs the program on the profile of the folder dir.
	argv func(dir string) []string
}

// flatpakOwnProfile are the Flatpak applications that are ownProfilePrograms, by their ID in
// lower case (Flathub has org.mozilla.firefox and org.mozilla.Thunderbird, Fedora
// org.mozilla.Firefox).
var flatpakOwnProfile = map[string]string{
	"org.mozilla.firefox":     "firefox",
	"org.mozilla.thunderbird": "thunderbird",
}

// ownProfileOf says whether the command line starts one of ownProfilePrograms on no profile
// that the user chose, and how it is started on Tube's then (docs/SPEC.md §8.7, §8.9).
//
// The program itself gets "--no-remote --profile <folder>" after its name. As a Flatpak
// application ("flatpak run org.mozilla.firefox"), it gets them after the application, and
// "flatpak run" gets "--filesystem=<folder>", without which the application could not see the
// folder; the folder is another one than the program's own, since the two are not the same
// build. A "flatpak run" that names another command of the application (--command=bash) is
// left as it is.
func ownProfileOf(argv []string) (ownProfile, bool) {
	if run, ok := flatpak.ParseRun(argv); ok {
		name, ok := flatpakOwnProfile[strings.ToLower(run.ID())]
		if !ok || choosesProfile(run.Args) {
			return ownProfile{}, false
		}
		if command, ok := run.Value("command"); ok {
			if program, ok := ownProfileProgram(command); !ok || program != name {
				return ownProfile{}, false
			}
		}
		return ownProfile{name: name, folder: "flatpak-" + name + "-profile", argv: func(dir string) []string {
			run.Options = append([]string{"--filesystem=" + dir}, run.Options...)
			run.Args = append([]string{"--no-remote", "--profile", dir}, run.Args...)
			return run.Argv()
		}}, true
	}
	name, ok := ownProfileProgram(argv[0])
	if !ok || choosesProfile(argv[1:]) {
		return ownProfile{}, false
	}
	return ownProfile{name: name, folder: name + "-profile", argv: func(dir string) []string {
		return append([]string{argv[0], "--no-remote", "--profile", dir}, argv[1:]...)
	}}, true
}

// applicationName is the name of the application in the lines and the windows of a run: the
// name of its file, or, for a "flatpak run", the ID of the Flatpak application.
func applicationName(argv []string) string {
	if run, ok := flatpak.ParseRun(argv); ok {
		return sanitize.Display(run.ID(), maxNameInError)
	}
	return sanitize.Display(filepath.Base(argv[0]), maxNameInError)
}

// TargetName is how a window names the application that a target runs (Snapshot.Target): its
// first word, as the user gave it, or, for a "flatpak run", the ID of the Flatpak application,
// since flatpak is the first word of them all. It is "" without a target.
func TargetName(target []string) string {
	if len(target) == 0 {
		return ""
	}
	if run, ok := flatpak.ParseRun(target); ok {
		return run.ID()
	}
	return target[0]
}

// startArgs is how the application is started: its argv, a line for the user about it or "",
// and the folder of Tube's own profile that it runs on, or "".
type startArgs struct {
	argv       []string
	note       string
	ownProfile string
}

// applicationArgv is how the application is started. Firefox and Thunderbird get "--no-remote
// --profile <Tube's own folder>" after their name, unless the user's arguments choose a
// profile (ownProfileOf). When the folder cannot be made the application is not started: on
// the user's profile it could open outside the VPN. A "flatpak run" gets --die-with-parent:
// without it the application would live on when Tube stops the flatpak that it started
// (docs/SPEC.md §8.9).
func (a *App) applicationArgv(ctx context.Context) (startArgs, error) {
	argv := flatpak.WithDieWithParent(a.opts.Argv)
	own, ok := ownProfileOf(argv)
	if !ok {
		return startArgs{argv: argv}, nil
	}
	dir := filepath.Join(a.dirs.State, own.folder)
	if err := storage.EnsureDir(ctx, dir); err != nil {
		return startArgs{}, err
	}
	return startArgs{
		argv:       own.argv(dir),
		note:       own.name + " runs on a profile of its own, which Tube keeps: it is apart from a " + own.name + " that is already open",
		ownProfile: dir,
	}, nil
}

// notes are the lines of a session about how the application is started: the note of its
// profile, and on macOS the line about the names of programs that do not use the proxy
// (docs/SPEC.md §19.9), which Firefox and Thunderbird on Tube's own profile do use.
func (sa startArgs) notes() []string {
	var out []string
	if sa.note != "" {
		out = append(out, sa.note)
	}
	if n := sandbox.NamesNote(sa.ownProfile != ""); n != "" {
		out = append(out, n)
	}
	return out
}

// sandboxOptions are o with what every run gives the sandbox: Tube's version, which the macOS
// helper must have too (§19.3), and the folder of Tube's own profile, where tube-socks' user.js
// goes (§19.9).
func (sa startArgs) sandboxOptions(o sandbox.Options) sandbox.Options {
	o.Version = Version()
	o.OwnProfile = sa.ownProfile
	return o
}
