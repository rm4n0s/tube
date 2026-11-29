// SPDX-License-Identifier: GPL-2.0-only

package flatpak

import (
	"slices"
	"strings"
	"testing"
)

// words splits a command line of a test at its spaces.
func words(line string) []string { return strings.Fields(line) }

func TestParseRun(t *testing.T) {
	tests := []struct {
		name string
		argv string
		ok   bool
		// What the run has, when ok.
		options, ref, id, args string
	}{
		{"the entry that Flatpak exports", "/usr/bin/flatpak run --branch=stable --arch=x86_64 --command=firefox --file-forwarding org.mozilla.firefox @@u %u @@", true,
			"--branch=stable --arch=x86_64 --command=firefox --file-forwarding", "org.mozilla.firefox", "org.mozilla.firefox", "@@u %u @@"},
		{"no option", "flatpak run org.gnome.Calculator", true, "", "org.gnome.Calculator", "org.gnome.Calculator", ""},
		{"a reference with its branch", "flatpak run org.gnome.Calculator//stable --help", true, "", "org.gnome.Calculator//stable", "org.gnome.Calculator", "--help"},
		{"a value as the next word", "flatpak run --command sh --env FOO=bar org.test.App -c true", true,
			"--command sh --env FOO=bar", "org.test.App", "org.test.App", "-c true"},
		{"options before run", "flatpak --user -v run -d org.test.App", true, "--user -v -d", "org.test.App", "org.test.App", ""},
		{"-- ends the options", "flatpak run --sandbox -- org.test.App --branch=x", true, "--sandbox", "org.test.App", "org.test.App", "--branch=x"},
		{"an ID with a hyphen and an underscore", "flatpak run io.gitlab.librewolf-community", true, "", "io.gitlab.librewolf-community", "io.gitlab.librewolf-community", ""},
		{"another command", "flatpak list", false, "", "", "", ""},
		{"no command", "flatpak --version", false, "", "", "", ""},
		{"another program", "firefox run org.test.App", false, "", "", "", ""},
		{"no application", "flatpak run --branch=stable", false, "", "", "", ""},
		{"an option that is not known", "flatpak run --an-option-of-tomorrow org.test.App", false, "", "", "", ""},
		{"a short option that is not known", "flatpak run -x org.test.App", false, "", "", "", ""},
		{"a flag with a value", "flatpak run --sandbox=yes org.test.App", false, "", "", "", ""},
		{"an option without its value", "flatpak run --command", false, "", "", "", ""},
		{"a value before run", "flatpak --installation extra run org.test.App", false, "", "", "", ""},
		{"an application that is no ID", "flatpak run firefox", false, "", "", "", ""},
		{"an ID of two parts", "flatpak run org.firefox", false, "", "", "", ""},
		{"an ID with a slash before its parts", "flatpak run ../org.test.App", false, "", "", "", ""},
		{"nothing", "", false, "", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run, ok := ParseRun(words(tt.argv))
			if ok != tt.ok {
				t.Fatalf("ParseRun(%q) ok = %v, want %v", tt.argv, ok, tt.ok)
			}
			if !ok {
				return
			}
			if !slices.Equal(run.Options, words(tt.options)) || run.Ref != tt.ref || run.ID() != tt.id || !slices.Equal(run.Args, words(tt.args)) {
				t.Errorf("ParseRun(%q) = %+v, ID %q", tt.argv, run, run.ID())
			}
		})
	}
}

func TestRunArgv(t *testing.T) {
	tests := []struct{ argv, want string }{
		{"flatpak run org.test.App", "flatpak run org.test.App"},
		{"/usr/bin/flatpak run --branch=stable org.test.App a b", "/usr/bin/flatpak run --branch=stable org.test.App a b"},
		// The options before "run" come after it: Flatpak reads them the same.
		{"flatpak --user run -d org.test.App", "flatpak run --user -d org.test.App"},
		// "--" is not needed again: the application is the first word that is no option.
		{"flatpak run -- org.test.App -x", "flatpak run org.test.App -x"},
	}
	for _, tt := range tests {
		run, ok := ParseRun(words(tt.argv))
		if !ok {
			t.Fatalf("ParseRun(%q) is not ok", tt.argv)
		}
		if got := strings.Join(run.Argv(), " "); got != tt.want {
			t.Errorf("Argv of %q = %q, want %q", tt.argv, got, tt.want)
		}
		// What Argv gives is read the same again.
		again, ok := ParseRun(run.Argv())
		if !ok || !slices.Equal(again.Argv(), run.Argv()) {
			t.Errorf("Argv of %q is read as %+v (%v)", tt.argv, again, ok)
		}
	}
}

func TestRunValue(t *testing.T) {
	tests := []struct {
		argv, name, want string
		ok               bool
	}{
		{"flatpak run --command=firefox org.test.App", "command", "firefox", true},
		{"flatpak run --command sh org.test.App", "command", "sh", true},
		{"flatpak run --command=a --command=b org.test.App", "command", "b", true},
		{"flatpak run --command= org.test.App", "command", "", true},
		{"flatpak run --branch=stable org.test.App", "command", "", false},
		{"flatpak run org.test.App --command=x", "command", "", false},
		// The value of another option is not an option.
		{"flatpak run --env --command=x org.test.App", "command", "", false},
	}
	for _, tt := range tests {
		run, ok := ParseRun(words(tt.argv))
		if !ok {
			t.Fatalf("ParseRun(%q) is not ok", tt.argv)
		}
		if got, ok := run.Value(tt.name); got != tt.want || ok != tt.ok {
			t.Errorf("Value(%q) of %q = %q, %v; want %q, %v", tt.name, tt.argv, got, ok, tt.want, tt.ok)
		}
	}
}

func TestWithoutForwarding(t *testing.T) {
	tests := []struct{ argv, want string }{
		{"flatpak run --file-forwarding org.test.App @@u %u @@", "flatpak run org.test.App %u"},
		{"flatpak run --branch=stable --file-forwarding org.test.App --open @@ %F @@ --done", "flatpak run --branch=stable org.test.App --open %F --done"},
		// Without the option the marks are arguments like any other.
		{"flatpak run org.test.App @@ x @@", "flatpak run org.test.App @@ x @@"},
	}
	for _, tt := range tests {
		run, ok := ParseRun(words(tt.argv))
		if !ok {
			t.Fatalf("ParseRun(%q) is not ok", tt.argv)
		}
		if got := strings.Join(run.WithoutForwarding().Argv(), " "); got != tt.want {
			t.Errorf("WithoutForwarding of %q = %q, want %q", tt.argv, got, tt.want)
		}
		if got := strings.Join(run.Argv(), " "); got != strings.Join(words(tt.argv), " ") {
			t.Errorf("WithoutForwarding changed the run itself: %q", got)
		}
	}
}

func TestWithDieWithParent(t *testing.T) {
	tests := []struct{ argv, want string }{
		{"flatpak run org.test.App", "flatpak run --die-with-parent org.test.App"},
		{"/usr/bin/flatpak --user run --branch=stable org.test.App a", "/usr/bin/flatpak --user run --die-with-parent --branch=stable org.test.App a"},
		{"flatpak run --an-option-of-tomorrow org.test.App", "flatpak run --die-with-parent --an-option-of-tomorrow org.test.App"},
		{"flatpak run --branch=stable --die-with-parent org.test.App", "flatpak run --branch=stable --die-with-parent org.test.App"},
		// The application's own argument of that name is not Flatpak's option.
		{"flatpak run org.test.App --die-with-parent", "flatpak run --die-with-parent org.test.App --die-with-parent"},
		{"flatpak run -- org.test.App", "flatpak run --die-with-parent -- org.test.App"},
		{"flatpak list", "flatpak list"},
		{"flatpak", "flatpak"},
		{"ping run", "ping run"},
		{"", ""},
	}
	for _, tt := range tests {
		argv := words(tt.argv)
		before := slices.Clone(argv)
		if got := strings.Join(WithDieWithParent(argv), " "); got != tt.want {
			t.Errorf("WithDieWithParent(%q) = %q, want %q", tt.argv, got, tt.want)
		}
		if !slices.Equal(argv, before) {
			t.Errorf("WithDieWithParent changed its argument: %q", argv)
		}
	}
}

func TestRunIndex(t *testing.T) {
	tests := []struct {
		argv string
		want int
	}{
		{"flatpak run org.test.App", 1},
		{"/usr/bin/flatpak --user -v run org.test.App", 3},
		{"flatpak install run", -1},
		{"flatpak --user", -1},
		{"flatpak", -1},
		{"flatpak-spawn run x", -1},
		{"", -1},
	}
	for _, tt := range tests {
		if got := RunIndex(words(tt.argv)); got != tt.want {
			t.Errorf("RunIndex(%q) = %d, want %d", tt.argv, got, tt.want)
		}
	}
}

func TestValidID(t *testing.T) {
	valid := []string{"org.mozilla.firefox", "org.gnome.Calculator", "io.gitlab.librewolf-community", "com.github.tchx84.Flatseal", "org.kde.kdenlive_2", "_org.test.App"}
	invalid := []string{"", "firefox", "org.firefox", "org..firefox", ".org.test.App", "org.test.App.", "org.test.App/x86_64", "org.test.Ap p", "org.test.App\n", "1org.test.App",
		"org.test." + strings.Repeat("a", 250)}
	for _, id := range valid {
		if !ValidID(id) {
			t.Errorf("ValidID(%q) = false", id)
		}
	}
	for _, id := range invalid {
		if ValidID(id) {
			t.Errorf("ValidID(%q) = true", id)
		}
	}
}

func TestIsProgram(t *testing.T) {
	for path, want := range map[string]bool{"flatpak": true, "/usr/bin/flatpak": true, "/usr/bin/flatpak-spawn": false, "Flatpak": false, "": false, "/flatpak/firefox": false} {
		if got := IsProgram(path); got != want {
			t.Errorf("IsProgram(%q) = %v, want %v", path, got, want)
		}
	}
}
