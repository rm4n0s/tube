// SPDX-License-Identifier: GPL-2.0-only

package deskapps

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/rm4n0s/tube/internal/core/flatpak"
)

// The folders of the programs that snapd makes (docs/SPEC.md §21.2).
var snapDirs = []string{"/snap/", "/var/lib/snapd/"}

// The field codes of an Exec (Desktop Entry Specification): a launcher's entry keeps the first
// of fileCodes, and drops otherCodes, which the menu would fill with the icon, the name and the
// file of the launcher's own entry.
var (
	fileCodes  = []string{"%f", "%F", "%u", "%U"}
	otherCodes = []string{"%i", "%c", "%k"}
)

// command is an Exec value brought down to the program that it runs.
type command struct {
	// program is the absolute path of the program.
	program string
	// args are the words after the program that are not field codes.
	args []string
	// codes is the first of fileCodes among the words, or nothing.
	codes []string
	// unsupported is why the Exec gets no launcher (SnapNotSupported, FlatpakNotRead), else
	// empty.
	unsupported string
	// flatpak is the ID of the Flatpak application that the Exec runs with "flatpak run", else
	// empty. args then are "run", the options of it and the application, and after them own.
	flatpak string
	// flatpakCommand is the command of the Flatpak application that the Exec names
	// (--command), or empty for the application's own.
	flatpakCommand string
	// own are the arguments that a Flatpak application itself gets.
	own []string
}

// resolveCommand finds the program of an Exec value that was split into words (docs/SPEC.md
// §21.2): it passes over "env" with its options and assignments, then finds the program. ok is
// false when the Exec has no program that can be used.
//
// An Exec that is a "flatpak run" names a Flatpak application: its arguments lose
// --file-forwarding and the marks of it ("@@", "@@u"), because a launcher gives what it is
// started with as plain arguments, after the fixed ones. A "flatpak run" that package flatpak
// cannot read (an option that it does not know) is not supported: where its application is
// cannot be told.
func resolveCommand(words []string, dirs Dirs) (cmd command, ok bool) {
	for len(words) > 0 && filepath.Base(words[0]) == "env" {
		if words, ok = skipEnv(words[1:]); !ok {
			return command{}, false
		}
	}
	if len(words) == 0 {
		return command{}, false
	}
	name, rest := words[0], words[1:]
	program, ok := findProgram(name, dirs)
	if !ok {
		return command{}, false
	}
	cmd.program = program
	for _, word := range rest {
		switch {
		case slices.Contains(fileCodes, word):
			if cmd.codes == nil {
				cmd.codes = []string{word}
			}
		case slices.Contains(otherCodes, word):
		default:
			cmd.args = append(cmd.args, word)
		}
	}
	switch argv := append([]string{program}, cmd.args...); {
	case underSnap(program):
		cmd.unsupported = SnapNotSupported
	case flatpak.RunIndex(argv) >= 0:
		run, ok := flatpak.ParseRun(argv)
		if !ok {
			cmd.unsupported = FlatpakNotRead
			break
		}
		run = run.WithoutForwarding()
		cmd.args, cmd.own, cmd.flatpak = run.Argv()[1:], run.Args, run.ID()
		cmd.flatpakCommand, _ = run.Value("command")
	}
	return cmd, true
}

// underSnap says whether a program is one of snapd's.
func underSnap(program string) bool {
	for _, dir := range snapDirs {
		if strings.HasPrefix(program, dir) {
			return true
		}
	}
	return false
}

// skipEnv passes over the options and the NAME=value words that follow "env" and returns the
// words from the program on. ok is false for an option that it does not know and for an env
// without a program.
func skipEnv(words []string) (rest []string, ok bool) {
	i := 0
	for i < len(words) {
		w := words[i]
		switch {
		case w == "--":
			i++
			// The end of the options; NAME=value words may still follow.
			for i < len(words) && isAssignment(words[i]) {
				i++
			}
			return words[i:], i < len(words)
		case w == "-u" || w == "--unset":
			i += 2
		case w == "-i" || w == "-" || w == "-0" || w == "--ignore-environment" || w == "--null",
			strings.HasPrefix(w, "--unset="), strings.HasPrefix(w, "-u") && !strings.HasPrefix(w, "--"):
			i++
		case strings.HasPrefix(w, "-"):
			return nil, false
		case isAssignment(w):
			i++
		default:
			return words[i:], true
		}
	}
	return nil, false
}

// isAssignment says whether w is a NAME=value word of env.
func isAssignment(w string) bool {
	return strings.Index(w, "=") > 0
}

// findProgram returns the absolute path of the program that a word of Exec names. A bare name
// is looked up in PATH; an absolute path must be an executable file, but one of snapd's, which
// is taken as it is, since it gets no launcher. A relative path with a folder means nothing in
// a desktop entry. A path that cannot be shown as it is, is not used.
func findProgram(name string, dirs Dirs) (string, bool) {
	var program string
	switch {
	case filepath.IsAbs(name):
		program = filepath.Clean(name)
		if !underSnap(program) && !isExecutable(program) {
			return "", false
		}
	case strings.ContainsRune(name, filepath.Separator):
		return "", false
	default:
		found, ok := lookPath(name, dirs)
		if !ok {
			return "", false
		}
		program = found
	}
	return program, plain(program)
}

// tryExecFound says whether a TryExec value names an executable file: an absolute path, or a
// name in PATH.
func tryExecFound(value string, dirs Dirs) bool {
	if filepath.IsAbs(value) {
		return isExecutable(value)
	}
	_, ok := lookPath(value, dirs)
	return ok
}
