// SPDX-License-Identifier: GPL-2.0-only

package desktopentry

import (
	"path/filepath"
	"strings"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/tube/internal/core/sanitize"
)

// The Tags of the errors of FileID.
const (
	TagApplicationsDirUnrelated = "ApplicationsDirUnrelated"
	TagNotInApplicationsDir     = "NotInApplicationsDir"
)

// maxShownPath is how much of a path an error's metadata holds.
const maxShownPath = 1024

// FileID returns the desktop file ID of the file at path, which must be inside
// appsDir, an "applications" folder of the data directories: the path below appsDir
// with each '/' turned into '-', so kde/foo.desktop is kde-foo.desktop. Neither path
// is resolved against the file system. A path that is appsDir itself, is outside it,
// or cannot be made relative to it is an error. The paths in the metadata are safe to log:
// a file below an applications folder has whatever name its author chose.
func FileID(appsDir, path string) (string, error) {
	rel, err := filepath.Rel(appsDir, path)
	if err != nil {
		// The cause is not kept: its text is the two paths as they are.
		return "", errors.New(TagApplicationsDirUnrelated, "the file's path cannot be made relative to the applications folder",
			"appsDir", sanitize.Display(appsDir, maxShownPath), "path", sanitize.Display(path, maxShownPath))
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New(TagNotInApplicationsDir, "the file is not below the applications folder",
			"appsDir", sanitize.Display(appsDir, maxShownPath), "path", sanitize.Display(path, maxShownPath))
	}
	return strings.ReplaceAll(filepath.ToSlash(rel), "/", "-"), nil
}
