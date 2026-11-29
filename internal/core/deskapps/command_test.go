// SPDX-License-Identifier: GPL-2.0-only

package deskapps

import (
	"reflect"
	"testing"
)

func TestResolveCommand(t *testing.T) {
	s := newFakeSystem(t)
	prog := s.path("bin1/prog")
	tests := []struct {
		name  string
		words []string
		want  command
		ok    bool
	}{
		{name: "a bare name", words: []string{"prog"}, want: command{program: prog}, ok: true},
		{name: "an absolute path", words: []string{prog, "--x"}, want: command{program: prog, args: []string{"--x"}}, ok: true},
		{name: "an unclean absolute path", words: []string{s.path("bin1") + "//./prog"}, want: command{program: prog}, ok: true},
		{name: "env with assignments", words: []string{"env", "A=b", "C=d e", "prog", "%u"}, want: command{program: prog, codes: []string{"%u"}}, ok: true},
		{name: "env by its path", words: []string{"/usr/bin/env", "A=b", "prog"}, want: command{program: prog}, ok: true},
		{name: "env twice", words: []string{"env", "A=b", "env", "C=d", "prog"}, want: command{program: prog}, ok: true},
		{name: "the options of env", words: []string{"env", "-i", "-u", "HOME", "-uFOO", "--unset=BAR", "--unset", "BAZ", "-0", "-", "prog"}, want: command{program: prog}, ok: true},
		{name: "env with two dashes", words: []string{"env", "-i", "--", "A=b", "prog", "x"}, want: command{program: prog, args: []string{"x"}}, ok: true},
		{name: "the first file code is kept", words: []string{"prog", "%F", "a", "%u", "b"}, want: command{program: prog, args: []string{"a", "b"}, codes: []string{"%F"}}, ok: true},
		{name: "the other codes are dropped", words: []string{"prog", "%i", "%c", "%k", "x"}, want: command{program: prog, args: []string{"x"}}, ok: true},
		{name: "a code inside a word is text", words: []string{"prog", "--file=%f"}, want: command{program: prog, args: []string{"--file=%f"}}, ok: true},
		{name: "flatpak run", words: []string{"flatpak", "run", "org.example.App"},
			want: command{program: s.path("bin2/flatpak"), args: []string{"run", "org.example.App"}, flatpak: "org.example.App", own: []string{}}, ok: true},
		{name: "flatpak run as Flatpak exports it", words: []string{"/usr/bin/env", "flatpak", "run", "--branch=stable", "--command=app", "--file-forwarding", "org.example.App", "--open", "@@u", "%u", "@@"},
			want: command{program: s.path("bin2/flatpak"), args: []string{"run", "--branch=stable", "--command=app", "org.example.App", "--open"}, codes: []string{"%u"},
				flatpak: "org.example.App", flatpakCommand: "app", own: []string{"--open"}}, ok: true},
		{name: "flatpak run with an option that is not known", words: []string{"flatpak", "run", "--tomorrow", "org.example.App"},
			want: command{program: s.path("bin2/flatpak"), args: []string{"run", "--tomorrow", "org.example.App"}, unsupported: FlatpakNotRead}, ok: true},
		{name: "flatpak run without an application", words: []string{"flatpak", "run"},
			want: command{program: s.path("bin2/flatpak"), args: []string{"run"}, unsupported: FlatpakNotRead}, ok: true},
		{name: "flatpak without run", words: []string{"flatpak", "list"}, want: command{program: s.path("bin2/flatpak"), args: []string{"list"}}, ok: true},
		{name: "a program of snap", words: []string{"/snap/bin/app"}, want: command{program: "/snap/bin/app", unsupported: SnapNotSupported}, ok: true},
		{name: "a program of snapd", words: []string{"/var/lib/snapd/snap/bin/app", "%U"}, want: command{program: "/var/lib/snapd/snap/bin/app", codes: []string{"%U"}, unsupported: SnapNotSupported}, ok: true},
		{name: "no words"},
		{name: "only env", words: []string{"env"}},
		{name: "env with only assignments", words: []string{"env", "A=b"}},
		{name: "env with two dashes and nothing", words: []string{"env", "--"}},
		{name: "env with two dashes and only assignments", words: []string{"env", "--", "A=b"}},
		{name: "an option of env that is not known", words: []string{"env", "-S", "a b", "prog"}},
		{name: "a long option of env that is not known", words: []string{"env", "--chdir=/", "prog"}},
		{name: "env -u without its name", words: []string{"env", "-u"}},
		{name: "a name that is not in PATH", words: []string{"no-such-program"}},
		{name: "a relative path", words: []string{"bin1/prog"}},
		{name: "a folder", words: []string{s.path("bin1/adir")}},
		{name: "a file without an execute bit", words: []string{s.path("bin1/notexec")}},
		{name: "an empty word", words: []string{""}},
		{name: "a dot", words: []string{"."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := resolveCommand(tt.words, s.dirs)
			if ok != tt.ok || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("resolveCommand = %+v, %v; want %+v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestTryExecFound(t *testing.T) {
	s := newFakeSystem(t)
	tests := []struct {
		value string
		want  bool
	}{
		{"prog", true},
		{s.path("bin1/prog"), true},
		{"proglink", true},
		{"no-such-program", false},
		{s.path("bin1/notexec"), false},
		{"notexec", false},
		{"brokenlink", false},
		{"bin1/prog", false},
	}
	for _, tt := range tests {
		if got := tryExecFound(tt.value, s.dirs); got != tt.want {
			t.Errorf("tryExecFound(%q) = %v, want %v", tt.value, got, tt.want)
		}
	}
}

func TestIsLauncher(t *testing.T) {
	s := newFakeSystem(t)
	writeFile(t, s.path("bin3/mark-not-at-a-line"), "#!/bin/sh\necho '# tube-launcher: x'\n", 0o755)
	writeFile(t, s.path("bin3/no-shebang"), "# tube-launcher: x\n", 0o755)
	writeFile(t, s.path("bin3/mark-too-late"), "#!/bin/sh\n"+string(make([]byte, launcherHead))+"\n# tube-launcher: x\n", 0o755)
	tests := []struct {
		path string
		want bool
	}{
		{"home/.local/bin/tube-firefox", true},
		{"home/.local/bin/myscript", false},
		{"bin3/mark-not-at-a-line", false},
		{"bin3/no-shebang", false},
		{"bin3/mark-too-late", false},
		{"bin3/nothing-here", false},
		{"bin1/adir", false},
	}
	for _, tt := range tests {
		if got := isLauncher(s.path(tt.path)); got != tt.want {
			t.Errorf("isLauncher(%s) = %v, want %v", tt.path, got, tt.want)
		}
	}
}
