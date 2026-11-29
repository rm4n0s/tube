// SPDX-License-Identifier: GPL-2.0-only

package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// findApp looks for an application that is not in PATH as macOS keeps it (docs/SPEC.md §19.8):
// <dir>/<Name>.app/Contents/MacOS/<name> in each folder in turn, <Name> being the name with its
// first letter in upper case. It gives the first that is a file this user can execute.
func findApp(name string, dirs []string) (string, bool) {
	r, size := utf8.DecodeRuneInString(name)
	if name == "" || strings.ContainsAny(name, "/\x00") || name == "." || name == ".." || r == utf8.RuneError {
		return "", false
	}
	bundle := string(unicode.ToUpper(r)) + name[size:] + ".app"
	for _, dir := range dirs {
		path := filepath.Join(dir, bundle, "Contents", "MacOS", name)
		if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() && unix.Access(path, unix.X_OK) == nil {
			return path, true
		}
	}
	return "", false
}

// icmpPrograms are the programs whose work is ICMP, which pf cannot pick out by a group: Tube
// refuses them on macOS (D40, docs/SPEC.md §19.12).
var icmpPrograms = []string{"ping", "ping6", "traceroute", "traceroute6", "mtr"}

// isICMPProgram says whether the application is one of icmpPrograms.
func isICMPProgram(path string) bool {
	base := filepath.Base(path)
	for _, p := range icmpPrograms {
		if base == p {
			return true
		}
	}
	return false
}
