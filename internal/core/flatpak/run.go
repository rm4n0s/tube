// SPDX-License-Identifier: GPL-2.0-only

// Package flatpak takes apart the command line that runs a Flatpak application, "flatpak run
// <options> <application> <arguments>" (docs/SPEC.md §8.9, §21.2). It reads words only: it
// runs nothing and reads no file, so it is the same on every system.
package flatpak

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Program is the name of the file of Flatpak's command.
const Program = "flatpak"

// runCommand is the command of Flatpak that runs an application.
const runCommand = "run"

// The options that Tube adds to, or takes out of, a "flatpak run".
const (
	// DieWithParent is the option with which the application ends when "flatpak run" ends.
	DieWithParent = "--die-with-parent"
	// FileForwarding is the option that makes "@@" and "@@u" marks of the arguments.
	FileForwarding = "--file-forwarding"
)

// The marks of --file-forwarding among the arguments of an application: the files, or the
// addresses, between a mark and the next "@@" are given to the application through the portal
// of documents.
const (
	markFiles = "@@"
	markURIs  = "@@u"
)

// maxIDLen is the longest application ID that Flatpak takes.
const maxIDLen = 255

// appID is an application ID of Flatpak: at least three parts with a period between them, each
// of letters, digits, "_" and "-" (the last part without "-" at its start is not asked here).
var appID = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*(\.[A-Za-z0-9_-]+){2,}$`)

// flags are the options of "flatpak run", and of flatpak before its command, that take no
// value. They are the ones of Flatpak 1.18.
var flags = []string{
	"devel", "log-session-bus", "log-system-bus", "log-a11y-bus", "no-a11y-bus", "a11y-bus",
	"no-session-bus", "session-bus", "no-documents-portal", "file-forwarding", "sandbox",
	"die-with-parent", "parent-expose-pids", "parent-share-pids", "clear-env", "no-desktop",
	"verbose", "ostree-verbose", "user", "system",
}

// valued are the options of "flatpak run" that take a value, which may be the next word.
var valued = []string{
	"arch", "command", "cwd", "branch", "runtime", "runtime-version", "commit", "runtime-commit",
	"parent-pid", "instance-id-fd", "app-path", "app-fd", "usr-path", "usr-fd", "bind-fd",
	"ro-bind-fd", "share", "unshare", "share-if", "socket", "nosocket", "socket-if", "device",
	"nodevice", "device-if", "allow", "disallow", "allow-if", "filesystem", "nofilesystem", "env",
	"env-fd", "unset-env", "own-name", "talk-name", "no-talk-name", "system-own-name",
	"system-talk-name", "system-no-talk-name", "a11y-own-name", "add-policy", "remove-policy",
	"usb", "nousb", "usb-list", "usb-list-file", "persist", "installation",
}

// IsProgram says whether the file of a program is called as Flatpak's command is.
func IsProgram(path string) bool {
	return filepath.Base(path) == Program
}

// ValidID says whether id can be the ID of a Flatpak application ("org.mozilla.firefox").
func ValidID(id string) bool {
	return len(id) <= maxIDLen && appID.MatchString(id)
}

// RunIndex is the place of the word "run" in the command line of Flatpak: the first word after
// the program that does not begin with "-", as Flatpak finds its command. It is -1 when argv is
// not Flatpak's, or runs another command of it.
func RunIndex(argv []string) int {
	if len(argv) == 0 || !IsProgram(argv[0]) {
		return -1
	}
	for i, word := range argv[1:] {
		if strings.HasPrefix(word, "-") {
			continue
		}
		if word == runCommand {
			return i + 1
		}
		return -1
	}
	return -1
}

// Run is a "flatpak run" taken apart.
type Run struct {
	// Program is the word that names Flatpak's command, as argv has it.
	Program string
	// Options are the options, in their order: the ones before "run" first, which Flatpak
	// gives to the command too. An option whose value is the next word has it as the next
	// item.
	Options []string
	// Ref is the application: its ID, or "ID/architecture/branch".
	Ref string
	// Args are the words after the application, which the application gets.
	Args []string
}

// ParseRun takes a command line apart. ok is false when it is not a "flatpak run" with an
// application whose ID is one of Flatpak's, and when it has an option that this package does
// not know: whether that option takes the next word cannot be told, so where the application
// is cannot be told either.
func ParseRun(argv []string) (run Run, ok bool) {
	at := RunIndex(argv)
	if at < 0 {
		return Run{}, false
	}
	run.Program = argv[0]
	run.Options = slices.Clone(argv[1:at])
	for _, word := range run.Options {
		// Before the command an option cannot have its value as the next word: that word
		// would be the command.
		if _, value, known := option(word); !known || value {
			return Run{}, false
		}
	}
	words := argv[at+1:]
	for len(words) > 0 {
		word := words[0]
		if word == "--" {
			words = words[1:]
			break
		}
		if !strings.HasPrefix(word, "-") {
			break
		}
		_, value, known := option(word)
		if !known {
			return Run{}, false
		}
		run.Options = append(run.Options, word)
		words = words[1:]
		if value {
			if len(words) == 0 {
				return Run{}, false
			}
			run.Options = append(run.Options, words[0])
			words = words[1:]
		}
	}
	if len(words) == 0 {
		return Run{}, false
	}
	run.Ref, run.Args = words[0], slices.Clone(words[1:])
	if !ValidID(run.ID()) {
		return Run{}, false
	}
	return run, true
}

// option reads a word that begins with "-". name is the option's name; value says that its
// value is the next word; known is false for an option that this package does not know.
func option(word string) (name string, value, known bool) {
	if !strings.HasPrefix(word, "--") {
		// Short options: -d, -p, -v, alone or together; none takes a value.
		short := strings.TrimPrefix(word, "-")
		if short == "" || strings.Trim(short, "dpv") != "" {
			return "", false, false
		}
		return short, false, true
	}
	name, _, hasValue := strings.Cut(strings.TrimPrefix(word, "--"), "=")
	switch {
	case slices.Contains(flags, name):
		return name, false, !hasValue
	case slices.Contains(valued, name):
		return name, !hasValue, true
	}
	return name, false, false
}

// ID is the ID of the application: the reference up to its first "/".
func (r Run) ID() string {
	id, _, _ := strings.Cut(r.Ref, "/")
	return id
}

// Value is the value of the last option of the name ("command" for --command), and whether
// there is one.
func (r Run) Value(name string) (value string, ok bool) {
	for i := 0; i < len(r.Options); i++ {
		n, v, hasValue := strings.Cut(strings.TrimPrefix(r.Options[i], "--"), "=")
		if !strings.HasPrefix(r.Options[i], "--") {
			continue
		}
		if !hasValue && slices.Contains(valued, n) && i+1 < len(r.Options) {
			// The next word is this option's value, whatever it looks like.
			i++
			v, hasValue = r.Options[i], true
		}
		if n == name && hasValue {
			value, ok = v, true
		}
	}
	return value, ok
}

// Argv is the command line of the run: the program, "run", the options, the application and
// its arguments. The options that were before "run" are after it: Flatpak reads them the same.
func (r Run) Argv() []string {
	argv := append([]string{r.Program, runCommand}, r.Options...)
	return append(append(argv, r.Ref), r.Args...)
}

// WithoutForwarding is the run without --file-forwarding and without the marks of it among the
// arguments: what was between two marks stays, as plain arguments.
func (r Run) WithoutForwarding() Run {
	if !slices.Contains(r.Options, FileForwarding) {
		return r
	}
	r.Options = slices.DeleteFunc(slices.Clone(r.Options), func(w string) bool { return w == FileForwarding })
	r.Args = slices.DeleteFunc(slices.Clone(r.Args), func(w string) bool { return w == markFiles || w == markURIs })
	return r
}

// WithDieWithParent is argv with --die-with-parent as the first option of "run", when argv is
// a "flatpak run" that does not have it; else argv as it is. It needs no more than the place of
// "run", so it works for a run that ParseRun cannot read.
func WithDieWithParent(argv []string) []string {
	at := RunIndex(argv)
	if at < 0 {
		return argv
	}
	for _, word := range argv[at+1:] {
		if word == DieWithParent {
			return argv
		}
		if !strings.HasPrefix(word, "-") || word == "--" {
			break
		}
	}
	return slices.Insert(slices.Clone(argv), at+1, DieWithParent)
}
