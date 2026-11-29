// SPDX-License-Identifier: GPL-2.0-only

package launchers

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rm4n0s/tube/internal/core/errtest"
)

func TestScriptGolden(t *testing.T) {
	tests := []struct {
		golden  string
		name    string
		program string
		args    []string
	}{
		{"firefox.sh.golden", "tube-firefox", "/usr/bin/firefox", nil},
		{"code.sh.golden", "tube-code", "/usr/share/code/code", []string{"--unity-launch"}},
		{"curl.sh.golden", "tube-curl", "/usr/bin/curl", nil},
		{"flatpak-firefox.sh.golden", "tube-firefox", flatFirefox.Program, flatFirefox.Args},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			got, err := Script(tt.name, "/home/ada/go/bin/gtube", tt.program, tt.args)
			if err != nil {
				t.Fatal(err)
			}
			golden(t, tt.golden, got)
		})
	}
}

// hostileWords are words that a shell would do something with if they were not quoted.
var hostileWords = []string{
	"two words", " spaces at the ends ", `a "double" quote`, "a 'single' quote", "''", "'", "$HOME", "${HOME}", "`id`", "$(id)",
	"100% and %f", `back\slash`, `ends with a backslash\`, "\u039a\u03b1\u03c6\u03ad\u03c2 \u65e5\u672c\u8a9e", "a;b", "a&&b", "a|b", ">out", "<in",
	"*", "?", "~", "#comment", "!history", "tab\there", "-option", "--", "", "a=b", "(sub)", "{a,b}",
}

// The launcher is run by a real shell, with a program in the place of gtube that writes down the
// words it was given: every word arrives as it is, whatever it holds.
func TestScriptGivesEveryWordAsItIs(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh to run the launcher with")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "words")
	// The stand-in of gtube: one word on each line, after a mark, so that an empty word shows.
	gtube := filepath.Join(dir, "a gtube with 'quotes' and $spaces")
	if err := os.WriteFile(gtube, []byte("#!/bin/sh\nfor w in \"$@\"; do printf 'word:%s\\n' \"$w\"; done > '"+out+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	program := "/opt/My App's \"folder\"/app $1"
	script, err := Script("tube-test", gtube, program, hostileWords)
	if err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(dir, "tube-test")
	if err := os.WriteFile(launcher, script, 0o755); err != nil {
		t.Fatal(err)
	}
	given := []string{"file one.txt", "$(touch " + filepath.Join(dir, "pwned") + ")", "", "'"}
	cmd := exec.CommandContext(t.Context(), sh, append([]string{launcher}, given...)...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir}
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the launcher failed: %v\n%s", err, output)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		got = append(got, strings.TrimPrefix(line, "word:"))
	}
	want := append(append([]string{"--", program}, hostileWords...), given...)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("gtube was given\n%q\nwant\n%q", got, want)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 3 {
		t.Errorf("the launcher made a file: %v, %v", files, err)
	}
}

func TestScriptRefuses(t *testing.T) {
	tests := []struct {
		name    string
		do      func() ([]byte, error)
		route   string
		wordKey any
	}{
		{"a name that is no launcher name", func() ([]byte, error) { return Script("Tube", "/g", "/p", nil) }, "Script->CheckName.LauncherNameInvalid", nil},
		{"a name with a line break", func() ([]byte, error) { return Script("tube\nrm -rf", "/g", "/p", nil) }, "Script->CheckName.LauncherNameInvalid", nil},
		{"a NUL in gtube's path", func() ([]byte, error) { return Script("tube-x", "/g\x00", "/p", nil) }, "Script.LauncherWordInvalid", 0},
		{"a line break in the program's path", func() ([]byte, error) { return Script("tube-x", "/g", "/p\n/q", nil) }, "Script.LauncherWordInvalid", 1},
		{"a carriage return in an argument", func() ([]byte, error) { return Script("tube-x", "/g", "/p", []string{"ok", "a\rb"}) }, "Script.LauncherWordInvalid", 3},
		{"a NUL in an argument", func() ([]byte, error) { return Script("tube-x", "/g", "/p", []string{"a\x00b"}) }, "Script.LauncherWordInvalid", 2},
		{"no gtube", func() ([]byte, error) { return Script("tube-x", "", "/p", nil) }, "Script.LauncherWordInvalid", 0},
		{"no program", func() ([]byte, error) { return Script("tube-x", "/g", "", nil) }, "Script.LauncherWordInvalid", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.do()
			meta := errtest.Route(t, err, tt.route)
			if got != nil {
				t.Errorf("a script with the error: %s", got)
			}
			if tt.wordKey != nil && meta["word"] != tt.wordKey {
				t.Errorf("metadata = %v", meta)
			}
		})
	}
}
