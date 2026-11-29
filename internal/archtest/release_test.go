// SPDX-License-Identifier: GPL-2.0-only

//go:build tube_release

package archtest

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// archiveNames are the names of the files in a .tar.gz.
func archiveNames(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	r := tar.NewReader(gz)
	var names []string
	for {
		h, err := r.Next()
		if err == io.EOF {
			return names
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, h.Name)
	}
}

func TestReleaseBuild(t *testing.T) {
	// The Linux VM of scripts/linux-vm-tests.sh runs cross-built tests and has no Go.
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go is not installed")
	}
	root := moduleRoot(t)
	dist := t.TempDir()
	cmd := exec.Command(filepath.Join(root, "scripts", "build-release.sh"), "--version", "9.9.9", "--dist", dist)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build-release.sh: %v\n%s", err, out)
	}
	out := filepath.Join(dist, "9.9.9")
	targets := []string{"linux-amd64", "linux-arm64", "darwin-arm64", "darwin-amd64"}
	for _, target := range targets {
		path := filepath.Join(out, "tube-9.9.9-"+target+".tar.gz")
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s: %v", target, err)
			continue
		}
		// gtube is for Linux only: the archives of macOS do not have it.
		want := []string{"LICENSE", "NOTICE", "README.md", "tube"}
		if strings.HasPrefix(target, "linux-") {
			want = []string{"LICENSE", "NOTICE", "README.md", "gtube", "tube"}
		}
		if names := archiveNames(t, path); !slices.Equal(names, want) {
			t.Errorf("the archive of %s has %q, want %q", target, names, want)
		}
	}
	// sha256sum, or shasum -a 256 on macOS, checks the sums.
	check := exec.Command("sha256sum", "-c", "SHA256SUMS")
	if _, err := exec.LookPath("sha256sum"); err != nil {
		check = exec.Command("shasum", "-a", "256", "-c", "SHA256SUMS")
	}
	check.Dir = out
	got, err := check.CombinedOutput()
	if err != nil {
		t.Errorf("%s: %v\n%s", check.Args[0], err, got)
	}
	if n := strings.Count(string(got), ": OK\n"); n != len(targets) {
		t.Errorf("%d archives checked, want %d:\n%s", n, len(targets), got)
	}
	native := runtime.GOOS + "-" + runtime.GOARCH
	if !slices.Contains(targets, native) {
		t.Skip("no archive runs on " + native)
	}
	unpacked := t.TempDir()
	untar := exec.Command("tar", "-xzf", filepath.Join(out, "tube-9.9.9-"+native+".tar.gz"), "-C", unpacked)
	if got, err := untar.CombinedOutput(); err != nil {
		t.Fatalf("tar: %v\n%s", err, got)
	}
	version, err := exec.Command(filepath.Join(unpacked, "tube"), "--version").Output()
	if err != nil {
		t.Fatalf("tube --version: %v", err)
	}
	if got := strings.TrimSpace(string(version)); got != "tube 9.9.9" {
		t.Errorf("tube --version printed %q", got)
	}
	if runtime.GOOS == "linux" {
		// gtube prints its version without a display.
		version, err := exec.Command(filepath.Join(unpacked, "gtube"), "--version").Output()
		if err != nil {
			t.Fatalf("gtube --version: %v", err)
		}
		if got := strings.TrimSpace(string(version)); got != "gtube 9.9.9" {
			t.Errorf("gtube --version printed %q", got)
		}
	}
	// The same version builds the same archives: the times and owners are fixed.
	again := t.TempDir()
	cmd = exec.Command(filepath.Join(root, "scripts", "build-release.sh"), "--version", "9.9.9", "--dist", again)
	cmd.Dir = root
	if got, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build-release.sh again: %v\n%s", err, got)
	}
	first, err := os.ReadFile(filepath.Join(out, "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(filepath.Join(again, "9.9.9", "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Errorf("two builds differ:\n%s\n%s", first, second)
	}
}

func TestReleaseRefusesAMistake(t *testing.T) {
	root := moduleRoot(t)
	for _, args := range [][]string{{"--version"}, {"--nope"}, {"--version", "a b"}} {
		cmd := exec.Command(filepath.Join(root, "scripts", "build-release.sh"), args...)
		cmd.Dir = root
		err := cmd.Run()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 64 {
			t.Errorf("%q: %v", args, err)
		}
	}
}
