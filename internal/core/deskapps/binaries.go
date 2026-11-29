// SPDX-License-Identifier: GPL-2.0-only

package deskapps

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
)

// The programs of Tube itself, which are not applications (docs/SPEC.md §21.2).
var ownPrograms = map[string]bool{"tube": true, "gtube": true}

// launcherMark is in the first lines of a launcher that gtube wrote (docs/SPEC.md §21.4).
const launcherMark = "# tube-launcher: "

// launcherHead is how much of a file is read to look for launcherMark.
const launcherHead = 512

// pathFolder lists the programs of one folder of PATH as applications. A name is taken by the
// first folder that has an executable file of that name, as in a shell: a file without an
// execute bit and a folder leave the name to a later folder. Tube's own programs and the
// launchers that gtube wrote into the user's folder of programs are left out. A folder that does
// not exist or cannot be read gives nothing.
func (s *scan) pathFolder(ctx context.Context, dir string) []App {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var apps []App
	for _, e := range entries {
		if s.programs >= MaxPrograms || ctx.Err() != nil {
			break
		}
		name := e.Name()
		path := filepath.Join(dir, name)
		if s.names[name] || !isExecutable(path) {
			continue
		}
		s.names[name] = true
		if ownPrograms[name] || !plain(path) || (dir == s.dirs.Bin && isLauncher(path)) {
			continue
		}
		s.programs++
		apps = append(apps, App{
			ID:          name,
			Kind:        KindProgram,
			Name:        name,
			Program:     path,
			ProgramName: name,
			Terminal:    true,
		})
	}
	return apps
}

// isLauncher says whether the file at path is a launcher that gtube wrote: its first lines have
// launcherMark. A file that cannot be read is not one.
func isLauncher(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	head, err := io.ReadAll(io.LimitReader(f, launcherHead))
	_ = f.Close() // a file that was only read loses nothing when its close fails
	if err != nil {
		return false
	}
	return bytes.HasPrefix(head, []byte("#!")) && bytes.Contains(head, []byte("\n"+launcherMark))
}
