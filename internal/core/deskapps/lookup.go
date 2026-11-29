// SPDX-License-Identifier: GPL-2.0-only

package deskapps

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/rm4n0s/tube/internal/core/sanitize"
)

// maxPath is the longest path that a scan keeps.
const maxPath = 4096

// isExecutable says whether path, following links, is a regular file with an execute bit.
func isExecutable(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

// lookPath returns the first executable regular file called name in the absolute folders of
// dirs.Path, in order, following links, as a shell finds a program. name is a bare file name.
// Nothing is run.
func lookPath(name string, dirs Dirs) (string, bool) {
	if name == "" || name == "." || name == ".." || strings.ContainsRune(name, filepath.Separator) {
		return "", false
	}
	for _, dir := range dirs.Path {
		if !filepath.IsAbs(dir) {
			continue
		}
		if p := filepath.Join(dir, name); isExecutable(p) {
			return p, true
		}
	}
	return "", false
}

// resolved returns path with its links followed, or path cleaned when they cannot be.
func resolved(path string) string {
	if p, err := filepath.EvalSymlinks(path); err == nil {
		return p
	}
	return filepath.Clean(path)
}

// plain says whether a text of the machine (a path, a file's name, the name of an icon) can be
// kept as it is: it is what sanitize.Display would show, so it has no control character, no
// character that turns the text around and no invalid UTF-8, and it is not too long. A text
// that is not plain is not shown changed: what has it is left out.
func plain(text string) bool {
	return text == sanitize.Display(text, maxPath)
}
