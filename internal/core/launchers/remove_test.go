// SPDX-License-Identifier: GPL-2.0-only

package launchers

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/rm4n0s/tube/internal/core/errtest"
)

func TestRemoveDeletesWhatGtubeMade(t *testing.T) {
	d := newDesktop(t)
	rec := d.install(t, firefox, spec("tube-firefox", "Firefox (Tube)"))
	other := d.install(t, code, spec("tube-code", "Visual Studio Code (Tube)"))
	// A file of the user beside the launcher's.
	fileWith("mine\n")(t, d.bin("mine"))

	left, err := d.store.Remove(context.Background(), d.dirs, rec)
	if err != nil || len(left) != 0 {
		t.Fatalf("Remove = %q, %v", left, err)
	}
	want := []string{
		"config/launchers/tube-code/record.json", "home/.local/bin/mine", "home/.local/bin/tube-code",
		"home/.local/share/applications/tube-code.desktop", "home/.local/share/icons/hicolor/scalable/apps/tube-code.svg",
	}
	if got := tree(t, d.root); !reflect.DeepEqual(got, want) {
		t.Errorf("the files after the remove:\n got %q\nwant %q", got, want)
	}
	if exists(t, d.folder("tube-firefox")) {
		t.Error("the launcher's folder is still there")
	}
	list, err := d.store.List(context.Background())
	if err != nil || len(list) != 1 || !reflect.DeepEqual(list[0], other) {
		t.Errorf("List = %+v, %v", list, err)
	}
	// Removing it again, with its files gone, is no error.
	if left, err := d.store.Remove(context.Background(), d.dirs, rec); err != nil || len(left) != 0 {
		t.Errorf("the second Remove = %q, %v", left, err)
	}
}

// A file that no longer has the launcher's header is the user's now: it stays, and the message
// names it (docs/SPEC.md §21.4).
func TestRemoveLeavesAFileThatIsNoLongerGtubes(t *testing.T) {
	d := newDesktop(t)
	rec := d.install(t, firefox, spec("tube-firefox", "Firefox (Tube)"))
	fileWith("#!/bin/sh\necho the user wrote this\n")(t, d.bin("tube-firefox"))
	if err := os.Remove(d.icon("tube-firefox")); err != nil {
		t.Fatal(err)
	}

	left, err := d.store.Remove(context.Background(), d.dirs, rec)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(left, []string{d.bin("tube-firefox")}) {
		t.Errorf("left = %q", left)
	}
	if got := tree(t, d.root); !reflect.DeepEqual(got, []string{"home/.local/bin/tube-firefox"}) {
		t.Errorf("the files after the remove: %q", got)
	}
}

// A record is a file that anyone could change: whatever paths it names, only a file whose first
// lines name the launcher is deleted.
func TestRemoveDeletesNothingThatARecordOnlyNames(t *testing.T) {
	d := newDesktop(t)
	rec := d.install(t, firefox, spec("tube-firefox", "Firefox (Tube)"))
	precious := filepath.Join(d.root, "home", "precious.txt")
	fileWith("the user's own file\n")(t, precious)
	otherLauncher := d.install(t, code, spec("tube-code", "Visual Studio Code (Tube)"))
	rec.Files = append(rec.Files, RecordFile{Path: precious}, RecordFile{Path: filepath.Join(d.root, "home")}, otherLauncher.Files[0])

	left, err := d.store.Remove(context.Background(), d.dirs, rec)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(left, []string{precious, filepath.Join(d.root, "home"), d.bin("tube-code")}) {
		t.Errorf("left = %q", left)
	}
	if read(t, precious) != "the user's own file\n" || !strings.Contains(read(t, d.bin("tube-code")), "tube-launcher: tube-code") {
		t.Error("a file that the record only named was changed")
	}
}

func TestListAndRemoveABrokenRecord(t *testing.T) {
	d := newDesktop(t)
	good := d.install(t, firefox, spec("tube-firefox", "Firefox (Tube)"))
	launchers := filepath.Join(d.root, "config", "launchers")
	fileWith("{not json")(t, filepath.Join(launchers, "tube-damaged", "record.json"))
	fileWith(`{"version": 2, "name": "tube-newer"}`)(t, filepath.Join(launchers, "tube-newer", "record.json"))
	fileWith(`{"version": 1, "name": "tube-other"}`)(t, filepath.Join(launchers, "tube-renamed", "record.json"))
	fileWith(strings.Repeat(" ", maxRecordBytes+1))(t, filepath.Join(launchers, "tube-large", "record.json"))
	if err := os.MkdirAll(filepath.Join(launchers, "tube-empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	// What is no launcher's folder: a file, and a folder whose name is no launcher name.
	fileWith("x")(t, filepath.Join(launchers, "a-file"))
	fileWith("x")(t, filepath.Join(launchers, "Not A Name", "record.json"))
	// A file that a broken record's launcher may have installed is not known, and stays.
	fileWith("#!/bin/sh\n# x\n# tube-launcher: tube-damaged\n")(t, d.bin("tube-damaged"))

	list, err := d.store.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []Record{
		{Name: "tube-damaged", Broken: "The launcher's record is damaged."},
		{Name: "tube-empty", Broken: "The launcher has no record."},
		good,
		{Name: "tube-large", Broken: "The launcher's record cannot be read."},
		{Name: "tube-newer", Broken: "The launcher was made by a gtube that this one does not know."},
		{Name: "tube-renamed", Broken: "The launcher's record is of another launcher."},
	}
	if !reflect.DeepEqual(list, want) {
		t.Fatalf("List:\n got %+v\nwant %+v", list, want)
	}

	// A broken launcher can only be removed: its folder, and no other file.
	for _, rec := range list {
		if rec.Broken == "" {
			continue
		}
		left, err := d.store.Remove(context.Background(), d.dirs, rec)
		if err != nil || len(left) != 0 {
			t.Errorf("Remove(%s) = %q, %v", rec.Name, left, err)
		}
		if exists(t, d.folder(rec.Name)) {
			t.Errorf("the folder of %s is still there", rec.Name)
		}
	}
	if !exists(t, d.bin("tube-damaged")) || !exists(t, d.bin("tube-firefox")) {
		t.Error("a file outside the broken launcher's folder was deleted")
	}
	if list, err := d.store.List(context.Background()); err != nil || len(list) != 1 {
		t.Errorf("List after the removes = %+v, %v", list, err)
	}
}

func TestListWithoutLaunchers(t *testing.T) {
	d := newDesktop(t)
	if list, err := d.store.List(context.Background()); err != nil || list != nil {
		t.Errorf("List = %+v, %v", list, err)
	}
	// The folder of the launchers is a file: it cannot be listed.
	fileWith("x")(t, filepath.Join(d.root, "config", "launchers"))
	_, err := d.store.List(context.Background())
	errtest.Route(t, err, "Store.List.LauncherListFailed")
}

func TestRemoveErrors(t *testing.T) {
	d := newDesktop(t)
	rec := d.install(t, firefox, spec("tube-firefox", "Firefox (Tube)"))

	_, err := d.store.Remove(context.Background(), d.dirs, Record{Name: "../../home"})
	errtest.Route(t, err, "Store.Remove->CheckName.LauncherNameInvalid")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = d.store.Remove(ctx, d.dirs, rec)
	errtest.Route(t, err, "Store.Remove.LauncherRemoveCancelled")
	if !exists(t, d.bin("tube-firefox")) {
		t.Error("a cancelled remove deleted a file")
	}

	if os.Getuid() == 0 {
		t.Skip("root deletes from every folder")
	}
	if err := os.Chmod(d.dirs.Bin, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(d.dirs.Bin, 0o755) })
	_, err = d.store.Remove(context.Background(), d.dirs, rec)
	meta := errtest.Route(t, err, "Store.Remove.LauncherRemoveFailed")
	if meta["path"] != d.bin("tube-firefox") {
		t.Errorf("metadata = %v", meta)
	}
}

func TestListStopsAtMaxLaunchers(t *testing.T) {
	d := newDesktop(t)
	launchers := filepath.Join(d.root, "config", "launchers")
	for i := range MaxLaunchers + 5 {
		if err := os.MkdirAll(filepath.Join(launchers, "tube-"+strconv.Itoa(i)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	list, err := d.store.List(context.Background())
	if err != nil || len(list) != MaxLaunchers {
		t.Errorf("List gave %d launchers, %v; want %d", len(list), err, MaxLaunchers)
	}
}
