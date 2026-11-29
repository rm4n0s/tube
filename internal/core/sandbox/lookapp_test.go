// SPDX-License-Identifier: GPL-2.0-only

package sandbox

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFindApp: an application that is not in PATH is looked for as macOS keeps it, in the
// folders in turn (docs/SPEC.md §19.8), in folders of the test.
func TestFindApp(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	put := func(dir, bundle, name string, mode os.FileMode) string {
		t.Helper()
		path := filepath.Join(dir, bundle, "Contents", "MacOS", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	firefox := put(second, "Firefox.app", "firefox", 0o700)
	put(first, "Thunderbird.app", "thunderbird", 0o600) // not executable
	bird := put(second, "Thunderbird.app", "thunderbird", 0o700)
	put(first, "Écrire.app", "écrire", 0o700)
	if err := os.MkdirAll(filepath.Join(first, "Folder.app", "Contents", "MacOS", "folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	dirs := []string{first, second}
	tests := []struct {
		name string
		want string
	}{
		{"firefox", firefox},
		{"thunderbird", bird},
		{"écrire", filepath.Join(first, "Écrire.app", "Contents", "MacOS", "écrire")},
		{"folder", ""},
		{"chrome", ""},
		{"", ""},
		{"..", ""},
		{"../firefox", ""},
	}
	for _, tt := range tests {
		got, ok := findApp(tt.name, dirs)
		if got != tt.want || ok != (tt.want != "") {
			t.Errorf("findApp(%q) = %q, %v; want %q", tt.name, got, ok, tt.want)
		}
	}
	if got, ok := findApp("firefox", nil); ok {
		t.Errorf("without folders: %q", got)
	}

	// lookPath takes PATH first, then the folders.
	t.Setenv("PATH", t.TempDir())
	if got, err := lookPath("firefox", dirs); err != nil || got != firefox {
		t.Errorf("lookPath(firefox) = %q, %v", got, err)
	}
	if _, err := lookPath("chrome", dirs); err == nil {
		t.Error("lookPath(chrome) found it")
	}
}

// TestICMPPrograms: the names that D40 refuses, wherever they are.
func TestICMPPrograms(t *testing.T) {
	for _, p := range []string{"ping", "/sbin/ping", "/sbin/ping6", "/usr/sbin/traceroute", "traceroute6", "/usr/local/bin/mtr"} {
		if !isICMPProgram(p) {
			t.Errorf("%s is not refused", p)
		}
	}
	for _, p := range []string{"/usr/bin/curl", "pinger", "/sbin/ping/x", "mtr-packet"} {
		if isICMPProgram(p) {
			t.Errorf("%s is refused", p)
		}
	}
}
