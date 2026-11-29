// SPDX-License-Identifier: GPL-2.0-only

package launchers

import (
	"strings"
	"testing"

	"github.com/rm4n0s/tube/internal/core/deskapps"
	"github.com/rm4n0s/tube/internal/core/errtest"
)

func TestCheckName(t *testing.T) {
	good := []string{"tube-firefox", "a", "0", "tube-firefox-2", "x9-y", strings.Repeat("a", 64), "ends-"}
	for _, name := range good {
		if err := CheckName(name); err != nil {
			t.Errorf("CheckName(%q): %v", name, err)
		}
	}
	bad := []string{
		"", "-tube", "Tube", "tube firefox", "tube_firefox", "tube.firefox", "tube--firefox", "tube/firefox", "../x",
		"tübe", "tube\nfirefox", "tube\x00", strings.Repeat("a", 65), "a-->", "tube-firefox ", "$(id)", "a'b",
	}
	for _, name := range bad {
		meta := errtest.Route(t, CheckName(name), "CheckName.LauncherNameInvalid")
		if shown, _ := meta["name"].(string); strings.ContainsAny(shown, "\n\x00") {
			t.Errorf("the name in the metadata = %q", shown)
		}
	}
}

func TestDefaultName(t *testing.T) {
	tests := []struct {
		name    string
		program string
		taken   []string
		want    string
	}{
		{"a plain name", "firefox", nil, "tube-firefox"},
		{"capitals", "Firefox", nil, "tube-firefox"},
		{"other characters become one hyphen", "org.gnome.Calculator__x", nil, "tube-org-gnome-calculator-x"},
		{"hyphens of the name stay single", "my--app", nil, "tube-my-app"},
		{"nothing at the ends", ".hidden.", nil, "tube-hidden"},
		{"not ASCII", "καφές", nil, "tube-app"},
		{"an empty name", "", nil, "tube-app"},
		{"a long name is cut", strings.Repeat("a", 100), nil, "tube-" + strings.Repeat("a", 54)},
		{"a cut that ends with a hyphen", strings.Repeat("a", 53) + ".bcd", nil, "tube-" + strings.Repeat("a", 53)},
		{"taken once", "firefox", []string{"tube-firefox"}, "tube-firefox-2"},
		{"taken three times", "firefox", []string{"tube-firefox", "tube-firefox-2", "tube-firefox-3"}, "tube-firefox-4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			taken := func(name string) bool {
				for _, n := range tt.taken {
					if n == name {
						return true
					}
				}
				return false
			}
			got := DefaultName(deskapps.App{ProgramName: tt.program}, taken)
			if got != tt.want {
				t.Errorf("DefaultName = %q, want %q", got, tt.want)
			}
			if err := CheckName(got); err != nil {
				t.Errorf("the default name is no launcher name: %v", err)
			}
		})
	}
	// A Flatpak application is named by the last part of its ID, not by flatpak.
	flatpaks := []struct{ id, want string }{
		{"org.mozilla.firefox", "tube-firefox"},
		{"org.gnome.Calculator", "tube-calculator"},
		{"io.gitlab.librewolf-community", "tube-librewolf-community"},
		{"org.kde.kdenlive_2", "tube-kdenlive-2"},
	}
	for _, tt := range flatpaks {
		got := DefaultName(deskapps.App{ProgramName: "flatpak", Flatpak: tt.id}, nil)
		if got != tt.want || CheckName(got) != nil {
			t.Errorf("DefaultName of the Flatpak application %s = %q, want %q", tt.id, got, tt.want)
		}
	}
	if got := DefaultName(deskapps.App{ProgramName: "flatpak", Flatpak: "org.mozilla.firefox"}, func(n string) bool { return n == "tube-firefox" }); got != "tube-firefox-2" {
		t.Errorf("DefaultName of a Flatpak application whose name is taken = %q", got)
	}
	if got := DefaultName(deskapps.App{ProgramName: "firefox"}, nil); got != "tube-firefox" {
		t.Errorf("without a function: %q", got)
	}
	// A name that is always taken still ends as a launcher name.
	n := 0
	got := DefaultName(deskapps.App{ProgramName: strings.Repeat("a", 100)}, func(string) bool { n++; return n < 1200 })
	if err := CheckName(got); err != nil || !strings.HasSuffix(got, "-1200") {
		t.Errorf("DefaultName = %q, %v", got, err)
	}
}

func TestCheckMenuName(t *testing.T) {
	good := []string{"Firefox (Tube)", "a", "Καφές 日本語", `quotes " ' and $HOME`, strings.Repeat("a", 100), strings.Repeat("日", 100)}
	for _, name := range good {
		if err := CheckMenuName(name); err != nil {
			t.Errorf("CheckMenuName(%q): %v", name, err)
		}
	}
	bad := []string{"", "   ", "\t", strings.Repeat("a", 101), "two\nlines", "esc\x1b[2J", "nul\x00", "turn\u202e", "bad\xff"}
	for _, name := range bad {
		meta := errtest.Route(t, CheckMenuName(name), "CheckMenuName.LauncherMenuNameInvalid")
		if shown, _ := meta["name"].(string); strings.ContainsAny(shown, "\n\x1b\x00") {
			t.Errorf("the name in the metadata = %q", shown)
		}
	}
}

func TestDefaultMenuName(t *testing.T) {
	tests := []struct {
		name string
		app  deskapps.App
		want string
	}{
		{"an application", deskapps.App{Name: "Firefox", ProgramName: "firefox"}, "Firefox (Tube)"},
		{"a program", deskapps.App{Name: "curl", ProgramName: "curl"}, "curl (Tube)"},
		{"without a name", deskapps.App{ProgramName: "thing"}, "thing (Tube)"},
		{"spaces around", deskapps.App{Name: "  Spaced  "}, "Spaced (Tube)"},
		{"a long name is cut", deskapps.App{Name: strings.Repeat("日", 150)}, strings.Repeat("日", 93) + " (Tube)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DefaultMenuName(tt.app)
			if got != tt.want {
				t.Errorf("DefaultMenuName = %q, want %q", got, tt.want)
			}
			if err := CheckMenuName(got); err != nil {
				t.Errorf("the default menu name is no menu name: %v", err)
			}
		})
	}
}
