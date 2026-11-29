// SPDX-License-Identifier: GPL-2.0-only

package launchers

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/rm4n0s/tube/internal/core/deskapps"
	"github.com/rm4n0s/tube/internal/core/desktopentry"
	"github.com/rm4n0s/tube/internal/core/errtest"
)

// entryText writes the desktop entry of a launcher as text.
func entryText(t *testing.T, s Spec, app deskapps.App, program string) string {
	t.Helper()
	e, err := Entry(s, app, program)
	if err != nil {
		t.Fatalf("Entry: %v", err)
	}
	var b bytes.Buffer
	if err := desktopentry.Write(&b, e); err != nil {
		t.Fatalf("Write: %v", err)
	}
	return b.String()
}

func TestEntryGolden(t *testing.T) {
	tests := []struct {
		golden string
		spec   Spec
		app    deskapps.App
	}{
		{"firefox.desktop.golden", spec("tube-firefox", "Firefox (Tube)"), firefox},
		{"code.desktop.golden", spec("tube-code", "Visual Studio Code (Tube)"), code},
		{"curl.desktop.golden", spec("tube-curl", "curl (Tube)"), curl},
		{"flatpak-firefox.desktop.golden", spec("tube-firefox", "Firefox (Tube)"), flatFirefox},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			text := entryText(t, tt.spec, tt.app, "/home/ada/.local/bin/"+tt.spec.Name)
			golden(t, tt.golden, []byte(text))
			// What is never copied, whatever the application has (docs/SPEC.md §21.4).
			for _, never := range []string{"MimeType", "DBusActivatable", "Terminal=true", "TryExec", "NoDisplay", "Hidden"} {
				if strings.Contains(text, never) {
					t.Errorf("the entry has %s:\n%s", never, text)
				}
			}
		})
	}
}

// The entry never names a window class: with the application's own class the desktop showed
// the windows of the application that was started without Tube under the launcher's icon (the
// user, 2026-11-30).
func TestEntryClaimsNoWindowClass(t *testing.T) {
	tests := []struct {
		name string
		app  deskapps.App
	}{
		{"an application with a class", deskapps.App{ID: "a.desktop", Kind: deskapps.KindDesktop, StartupWMClass: "Own", ProgramName: "prog"}},
		{"an application without one", deskapps.App{ID: "org.example.App.desktop", Kind: deskapps.KindDesktop, ProgramName: "prog"}},
		{"a program", deskapps.App{ID: "prog", Kind: deskapps.KindProgram, ProgramName: "prog"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.app.Program = "/usr/bin/prog"
			text := entryText(t, spec("tube-x", "X (Tube)"), tt.app, "/b/tube-x")
			back, err := desktopentry.Parse(strings.NewReader(text))
			if err != nil {
				t.Fatalf("the entry cannot be read back: %v\n%s", err, text)
			}
			if back.Main().Has("StartupWMClass") {
				t.Errorf("the entry claims a window class:\n%s", text)
			}
		})
	}
}

// Every text of an application's entry is hostile: in the launcher's entry it is a value on its
// own line, and what is read back is what was put in (CLAUDE.md "Security").
func TestEntryKeepsHostileTextAValue(t *testing.T) {
	texts := []string{
		"two words", `a "double" and a 'single' quote`, "$HOME `id` $(id)", "100% %f %U %%", "\u039a\u03b1\u03c6\u03ad\u03c2 \u65e5\u672c\u8a9e",
		"a;b;", "[Desktop Entry]", "Exec=evil", " spaces ", `back\slash`, "#comment",
	}
	for _, text := range texts {
		app := deskapps.App{
			ID: "evil.desktop", Kind: deskapps.KindDesktop, Name: text, GenericName: text, Comment: text,
			Keywords: []string{text, "plain"}, Categories: []string{text}, StartupWMClass: text,
			Program: "/usr/bin/evil", ProgramName: "evil", FieldCodes: []string{"%U"},
			Actions: []deskapps.Action{{ID: "act", Name: text, Program: "/usr/bin/evil", Args: []string{text, "--flag=" + text}, FieldCodes: []string{"%f"}, SameProgram: true}},
		}
		program := "/home/ada/My Bin's \"dir\"/" + "tube-evil"
		file := entryText(t, spec("tube-evil", text+" (Tube)"), app, program)
		back, err := desktopentry.Parse(strings.NewReader(file))
		if err != nil {
			t.Fatalf("%q: the entry cannot be read back: %v\n%s", text, err, file)
		}
		if names := groupNames(back); !reflect.DeepEqual(names, []string{"Desktop Entry", "Desktop Action act"}) {
			t.Fatalf("%q added a group: %q", text, names)
		}
		main := back.Main()
		for key, want := range map[string]string{
			"Name": text + " (Tube)", "GenericName": text, "Comment": text, "Type": "Application",
			"Icon": "tube-evil", "Terminal": "false", deskapps.LauncherKey: "tube-evil",
		} {
			if got := main.String(key); got != want {
				t.Errorf("%q: %s = %q, want %q", text, key, got, want)
			}
		}
		if len(main.Keys()) != 11 {
			t.Errorf("%q: the main group has %d keys:\n%s", text, len(main.Keys()), file)
		}
		if got := main.Strings("Keywords"); !reflect.DeepEqual(got, []string{text, "plain"}) {
			t.Errorf("%q: Keywords = %q", text, got)
		}
		if got := main.Strings("Categories"); !reflect.DeepEqual(got, []string{text}) {
			t.Errorf("%q: Categories = %q", text, got)
		}
		args, err := desktopentry.SplitExec(main.String("Exec"))
		if err != nil || !reflect.DeepEqual(args, []string{program, "%U"}) {
			t.Errorf("%q: Exec = %q, %v", text, args, err)
		}
		action := back.Lookup("Desktop Action act")
		args, err = desktopentry.SplitExec(action.String("Exec"))
		if err != nil || !reflect.DeepEqual(args, []string{program, text, "--flag=" + text, "%f"}) {
			t.Errorf("%q: the action's Exec = %q, %v", text, args, err)
		}
		if got := action.String("Name"); got != text {
			t.Errorf("%q: the action's name = %q", text, got)
		}
	}
}

func groupNames(e *desktopentry.Entry) []string {
	var names []string
	for _, g := range e.Groups() {
		names = append(names, g.Name())
	}
	return names
}

func TestEntryRefuses(t *testing.T) {
	bad := firefox
	bad.Comment = "a comment with an escape \x1b[2J"
	badAction := firefox
	badAction.Actions = []deskapps.Action{{ID: "a", Name: "A", Program: firefox.Program, Args: []string{"nul\x00"}, SameProgram: true}}
	badCode := firefox
	badCode.FieldCodes = []string{"%x"}
	badActionCode := firefox
	badActionCode.Actions = []deskapps.Action{{ID: "a", Name: "A", Program: firefox.Program, FieldCodes: []string{"%%"}, SameProgram: true}}
	tests := []struct {
		name  string
		spec  Spec
		app   deskapps.App
		route string
	}{
		{"a name that is no launcher name", spec("Tube", "X"), firefox, "Entry->CheckName.LauncherNameInvalid"},
		{"a menu name with a line break", spec("tube-x", "two\nlines"), firefox, "Entry->CheckMenuName.LauncherMenuNameInvalid"},
		{"a value that cannot be written", spec("tube-x", "X"), bad, "Group.Set->Group.setRaw.DesktopEntryValueInvalid"},
		{"an argument of an action that cannot be written", spec("tube-x", "X"), badAction, "Group.Set->Group.setRaw.DesktopEntryValueInvalid"},
		{"a field code that is none", spec("tube-x", "X"), badCode, "Entry->JoinExec.FieldCodeNotListed"},
		{"a field code of an action that is none", spec("tube-x", "X"), badActionCode, "Entry->JoinExec.FieldCodeNotListed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := Entry(tt.spec, tt.app, "/b/"+tt.spec.Name)
			errtest.Route(t, err, tt.route)
			if e != nil {
				t.Error("an entry with the error")
			}
		})
	}
}
