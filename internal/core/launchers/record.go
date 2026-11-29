// SPDX-License-Identifier: GPL-2.0-only

package launchers

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/tube/internal/core/storage"
)

// The Tags of the errors of the records.
const (
	// TagLauncherListFailed is the Tag of a folder of launchers that cannot be read.
	TagLauncherListFailed = "LauncherListFailed"
	// TagLauncherRecordEncodeFailed is the Tag of a record that cannot be written as JSON.
	TagLauncherRecordEncodeFailed = "LauncherRecordEncodeFailed"
)

// recordVersion is the version of the record's format that this gtube writes and reads.
const recordVersion = 1

// The limits of what List reads.
const (
	// maxRecordBytes is the largest record that is read.
	maxRecordBytes = 64 << 10
	// MaxLaunchers is the most launchers that List gives.
	MaxLaunchers = 2000
)

// The names of the files of a launcher's folder in Tube's configuration.
const (
	recordFile  = "record.json"
	programFile = "launcher"
)

// The kinds of the application of a record.
const (
	// AppDesktop is an application with a desktop entry.
	AppDesktop = "desktop"
	// AppProgram is a program of PATH.
	AppProgram = "program"
)

// Record is what gtube remembers of a launcher (docs/SPEC.md §21.4):
// launchers/<name>/record.json in Tube's configuration folder. It holds no secret.
type Record struct {
	// Version is the version of the record's format.
	Version int `json:"version"`
	// Name is the launcher name.
	Name string `json:"name"`
	// MenuName is the name in the menu.
	MenuName string `json:"menu_name"`
	// Created is when the launcher was first installed.
	Created time.Time `json:"created"`
	// App is the application that the launcher runs.
	App RecordApp `json:"app"`
	// Gtube is the path of the gtube that the launcher runs.
	Gtube string `json:"gtube"`
	// InMenu says that the launcher has a desktop entry and an icon.
	InMenu bool `json:"in_menu"`
	// InBin says that the launcher's program is in the user's folder of programs.
	InBin bool `json:"in_bin"`
	// Files are the files that gtube wrote for the launcher, the program first.
	Files []RecordFile `json:"files"`
	// Broken says why the record cannot be used, for a record that List could not read; such
	// a launcher can only be removed. It is not written.
	Broken string `json:"-"`
}

// RecordApp is the application of a record.
type RecordApp struct {
	// Kind is AppDesktop or AppProgram.
	Kind string `json:"kind"`
	// ID is the desktop file ID, or the name of the program.
	ID string `json:"id"`
	// Program is the absolute path of the application's program; for a Flatpak application,
	// of flatpak.
	Program string `json:"program"`
	// Flatpak is the ID of the Flatpak application, when the launcher runs one.
	Flatpak string `json:"flatpak,omitempty"`
}

// RecordFile is one file of a launcher.
type RecordFile struct {
	// Path is the absolute path of the file.
	Path string `json:"path"`
	// SHA256 is the hash of what gtube wrote, in hexadecimal.
	SHA256 string `json:"sha256"`
}

// Store keeps the launchers of one user: their records are below one folder of Tube's
// configuration.
type Store struct {
	// dir is the folder of the launchers, launchers/ of the configuration folder.
	dir string
	// Now gives the time of a new launcher; the tests set it.
	Now func() time.Time
}

// Open returns the store whose records are in launchers/ of the configuration folder. It makes
// nothing: the folder is made when the first launcher is installed.
func Open(configDir string) *Store {
	return &Store{dir: filepath.Join(configDir, "launchers"), Now: time.Now}
}

// folder is the folder of a launcher's record.
func (s *Store) folder(name string) string {
	return filepath.Join(s.dir, name)
}

// List gives the records of every launcher, sorted by launcher name (docs/SPEC.md §21.6). A
// folder whose record cannot be read, is not a record, is of a version that this gtube does not
// know or names another launcher is given as a record with only its Name and Broken, the reason
// in a sentence for the user. A folder that is not there is no launcher. At most MaxLaunchers
// are given.
func (s *Store) List(ctx context.Context) ([]Record, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, errors.NewErr(TagLauncherListFailed, err).SetMetadata("dir", s.dir)
	}
	var records []Record
	for _, e := range entries {
		if len(records) == MaxLaunchers {
			break
		}
		if !e.IsDir() || CheckName(e.Name()) != nil {
			continue
		}
		records = append(records, s.read(ctx, e.Name()))
	}
	sort.Slice(records, func(i, j int) bool { return records[i].Name < records[j].Name })
	return records, nil
}

// read reads the record of one launcher; a record that cannot be used is a broken one.
func (s *Store) read(ctx context.Context, name string) Record {
	broken := func(reason string) Record {
		return Record{Name: name, Broken: reason}
	}
	data, err := storage.ReadFile(ctx, filepath.Join(s.folder(name), recordFile), maxRecordBytes)
	if err != nil {
		if errors.Is(err, storage.ErrNotExist) {
			return broken("The launcher has no record.")
		}
		return broken("The launcher's record cannot be read.")
	}
	var rec Record
	if err := json.Unmarshal(data, &rec); err != nil {
		return broken("The launcher's record is damaged.")
	}
	switch {
	case rec.Version != recordVersion:
		return broken("The launcher was made by a gtube that this one does not know.")
	case rec.Name != name:
		return broken("The launcher's record is of another launcher.")
	}
	return rec
}

// write writes the record of a launcher into its folder, which exists.
func (s *Store) write(ctx context.Context, rec Record) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return errors.NewErr(TagLauncherRecordEncodeFailed, err).SetMetadata("launcher", rec.Name)
	}
	return storage.WriteFileAtomic(ctx, filepath.Join(s.folder(rec.Name), recordFile), append(data, '\n'))
}
