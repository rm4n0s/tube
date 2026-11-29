// SPDX-License-Identifier: GPL-2.0-only

package deskapps

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/rm4n0s/tube/internal/core/desktopentry"
	"github.com/rm4n0s/tube/internal/core/errtest"
)

func TestScanListsTheApplications(t *testing.T) {
	_, apps := scanFake(t, "")
	got := ids(apps)
	want := []string{
		"Alpha.desktop", "alpha-two.desktop", "actions.desktop", "dup", "dupalias", "env-options.desktop", "env.desktop",
		"flatpak", "flatpak-odd.desktop", "flatpak.desktop", "full.desktop", "hidden-value.desktop", "kde-foo.desktop", "localized.desktop",
		"myscript", "no-name.desktop", "nodisplay.desktop", "notify-false.desktop", "plainbin", "runbin.desktop",
		"shadowed.desktop", "snap.desktop", "snapd.desktop", "sysapp.desktop", "tryexec-ok.desktop",
	}
	sortedGot, sortedWant := append([]string(nil), got...), append([]string(nil), want...)
	sort.Strings(sortedGot)
	sort.Strings(sortedWant)
	if !reflect.DeepEqual(sortedGot, sortedWant) {
		t.Errorf("applications:\n got %v\nwant %v", sortedGot, sortedWant)
	}

	// Sorted by name without case, then by ID: "alpha" and "Alpha" are the same name.
	for i := 1; i < len(apps); i++ {
		a, b := apps[i-1], apps[i]
		an, bn := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if an > bn || (an == bn && a.ID > b.ID) {
			t.Errorf("out of order: %q (%s) before %q (%s)", a.Name, a.ID, b.Name, b.ID)
		}
	}
	if len(got) < 2 || got[0] != "Alpha.desktop" || got[1] != "alpha-two.desktop" {
		t.Errorf("the first applications = %v", got)
	}
}

// What is left out, and why (docs/SPEC.md §21.2).
func TestScanLeavesOut(t *testing.T) {
	_, apps := scanFake(t, "")
	listed := map[string]bool{}
	for _, id := range ids(apps) {
		listed[id] = true
	}
	tests := []struct {
		id  string
		why string
	}{
		{"hideme.desktop", "Hidden=true"},
		{"link.desktop", "Type is not Application"},
		{"broken.desktop", "the file cannot be parsed, and the copy of the system under the same ID is not read"},
		{"no-group.desktop", "no [Desktop Entry] group"},
		{"noexec.desktop", "no Exec"},
		{"bad-exec.desktop", "an Exec that cannot be read"},
		{"missing-binary.desktop", "the program is not found"},
		{"relative-binary.desktop", "the program is a relative path"},
		{"abs-dir.desktop", "the program is a folder"},
		{"abs-notexec.desktop", "the program has no execute bit"},
		{"env-nothing.desktop", "env without a program"},
		{"env-bad-option.desktop", "an option of env that is not known"},
		{"tryexec-miss.desktop", "TryExec is not found"},
		{"tryexec-abs-miss.desktop", "TryExec is not executable"},
		{"tube-firefox.desktop", "a launcher that gtube wrote"},
		{"tube-terminal.desktop", "Tube's own entry"},
		{"gtube.desktop", "gtube's own entry"},
		{"tube", "Tube's own program"},
		{"gtube", "gtube's own program"},
		{"tube-firefox", "a launcher in the user's folder of programs"},
		{"prog", "a program that a listed entry runs"},
		{"envprog", "a program that a listed entry runs"},
		{"runbin", "a program that a listed entry runs"},
		{"onlybin3", "a program that a listed entry runs"},
		{"proglink", "a link to a program that a listed entry runs"},
		{"notexec", "a file without an execute bit"},
		{"adir", "a folder"},
		{"brokenlink", "a link to nothing"},
	}
	for _, tt := range tests {
		if listed[tt.id] {
			t.Errorf("%s is listed: %s", tt.id, tt.why)
		}
	}
	for _, a := range apps {
		if strings.Contains(a.DesktopPath, "sys1/applications/shadowed.desktop") || strings.Contains(a.DesktopPath, "sys2/applications/sysapp.desktop") {
			t.Errorf("the copy of a later folder was listed: %s", a.DesktopPath)
		}
	}
}

func TestScanDesktopEntries(t *testing.T) {
	s, apps := scanFake(t, "")
	prog := s.path("bin1/prog")
	tests := []struct {
		id   string
		want App
	}{
		{"shadowed.desktop", App{Name: "Shadowed (user copy)", Program: prog, FieldCodes: []string{"%U"}, DesktopPath: s.path("user/applications/shadowed.desktop")}},
		{"sysapp.desktop", App{Name: "zeta System App", Program: prog, DesktopPath: s.path("sys1/applications/sysapp.desktop")}},
		{"Alpha.desktop", App{Name: "alpha", Program: prog, DesktopPath: s.path("sys2/applications/Alpha.desktop")}},
		{"kde-foo.desktop", App{Name: "KDE Foo", Program: prog, DesktopPath: s.path("user/applications/kde/foo.desktop")}},
		{"nodisplay.desktop", App{
			Name: "Background Helper", Program: s.path("bin1/envprog"), NoDisplay: true, Terminal: true,
			DesktopPath: s.path("user/applications/nodisplay.desktop"),
		}},
		{"tryexec-ok.desktop", App{Name: "TryExec Ok", Program: prog, Args: []string{"--ok"}, DesktopPath: s.path("user/applications/tryexec-ok.desktop")}},
		{"env.desktop", App{Name: "Env App", Program: s.path("bin1/envprog"), FieldCodes: []string{"%U"}, DesktopPath: s.path("user/applications/env.desktop")}},
		{"env-options.desktop", App{
			Name: "Env Options", Program: prog, Args: []string{"--flag"}, FieldCodes: []string{"%f"},
			DesktopPath: s.path("user/applications/env-options.desktop"),
		}},
		// A Flatpak application: flatpak is its program, and its arguments are "run", the
		// options and the application, without --file-forwarding and its marks.
		{"flatpak.desktop", App{
			Name: "Flat App", Program: s.path("bin2/flatpak"), Flatpak: "org.example.Flat", Icon: "org.example.Flat",
			Args:       []string{"run", "--branch=stable", "--arch=x86_64", "--command=flat", "org.example.Flat"},
			FieldCodes: []string{"%U"}, DesktopPath: s.path("user/applications/flatpak.desktop"),
		}},
		{"flatpak-odd.desktop", App{
			Name: "Flat Odd", Program: s.path("bin2/flatpak"), Unsupported: FlatpakNotRead,
			Args:       []string{"run", "--an-option-of-tomorrow", "org.example.Odd"},
			FieldCodes: []string{"%U"}, DesktopPath: s.path("user/applications/flatpak-odd.desktop"),
		}},
		{"snap.desktop", App{
			Name: "Snap Browser", Program: "/snap/bin/snapbrowser", Unsupported: SnapNotSupported, FieldCodes: []string{"%u"},
			DesktopPath: s.path("user/applications/snap.desktop"),
		}},
		{"snapd.desktop", App{
			Name: "Snapd Thing", Program: "/var/lib/snapd/snap/bin/thing", Unsupported: SnapNotSupported,
			DesktopPath: s.path("user/applications/snapd.desktop"),
		}},
		// Hidden=maybe, NoDisplay=yes and Terminal=1 are not booleans: they count as false.
		{"hidden-value.desktop", App{Name: "Hidden Value Is Bad", Program: s.path("bin3/onlybin3"), DesktopPath: s.path("user/applications/hidden-value.desktop")}},
		// An entry without a Name has the name of its program.
		{"no-name.desktop", App{Name: "onlybin3", Program: s.path("bin3/onlybin3"), Args: []string{"--no-name"}, DesktopPath: s.path("user/applications/no-name.desktop")}},
		// The field codes of the name, the icon and the file are dropped, the first of the
		// file codes is kept, and the other arguments stay in their order.
		{"full.desktop", App{
			Name: "Full Entry", GenericName: "Web Browser", Comment: "Browse the Web", Icon: "full-entry",
			Keywords: []string{"web", "browser", "internet"}, Categories: []string{"Network", "WebBrowser"},
			Program: prog, Args: []string{"--unity-launch", "--name", "--last"}, FieldCodes: []string{"%u"},
			StartupNotify: true, HasStartupNotify: true, StartupWMClass: "FullEntry",
			DesktopPath: s.path("user/applications/full.desktop"),
		}},
		// "%%f" in an Exec is the text "%f" inside an argument, not a field code.
		{"notify-false.desktop", App{
			Name: "Notify False", Program: prog, Args: []string{"--literal=%f"}, HasStartupNotify: true,
			DesktopPath: s.path("user/applications/notify-false.desktop"),
		}},
		{"localized.desktop", App{
			Name: "Localized", GenericName: "Editor", Comment: "A comment", Keywords: []string{"text", "edit"},
			Icon: "accessories-text-editor", Program: prog, FieldCodes: []string{"%F"}, Terminal: true,
			DesktopPath: s.path("user/applications/localized.desktop"),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			got := byID(t, apps, tt.id)
			want := tt.want
			want.ID, want.Kind, want.ProgramName = tt.id, KindDesktop, filepath.Base(want.Program)
			got.Actions = nil
			if !reflect.DeepEqual(got, want) {
				t.Errorf("application:\n got %+v\nwant %+v", got, want)
			}
		})
	}
}

func TestScanInALocale(t *testing.T) {
	tests := []struct {
		locale                 string
		name, generic, comment string
		keywords               []string
		actionName             string
	}{
		{"", "Localized", "Editor", "A comment", []string{"text", "edit"}, "Same Binary"},
		{"de_DE.UTF-8", "Lokalisiert", "Texteditor", "Ein Kommentar", []string{"Text", "Bearbeiten"}, "Gleiches Programm"},
		{"fr_FR.UTF-8", "Localisé", "Editor", "A comment", []string{"text", "edit"}, "Same Binary"},
	}
	for _, tt := range tests {
		t.Run(tt.locale, func(t *testing.T) {
			_, apps := scanFake(t, tt.locale)
			a := byID(t, apps, "localized.desktop")
			if a.Name != tt.name || a.GenericName != tt.generic || a.Comment != tt.comment || !reflect.DeepEqual(a.Keywords, tt.keywords) {
				t.Errorf("application = %+v", a)
			}
			if got := byID(t, apps, "actions.desktop").Actions[0].Name; got != tt.actionName {
				t.Errorf("the action's name = %q, want %q", got, tt.actionName)
			}
		})
	}
}

func TestScanActions(t *testing.T) {
	s, apps := scanFake(t, "")
	a := byID(t, apps, "actions.desktop")
	if a.Icon != s.path("icons/actions.svg") || a.Program != s.path("bin1/envprog") {
		t.Errorf("application = %+v", a)
	}
	// In the order of the Actions key; an identifier without a group and a repeated one are
	// passed over, and a group that the key does not name is not an action.
	want := []Action{
		{ID: "same", Name: "Same Binary", Program: s.path("bin1/envprog"), Args: []string{"--new-window"}, FieldCodes: []string{"%U"}, SameProgram: true},
		{ID: "other", Name: "Other Binary", Program: s.path("bin1/prog"), Args: []string{"--other"}},
		{ID: "wrapped", Name: "Wrapped Same", Program: s.path("bin1/envprog"), Args: []string{"--wrapped"}, SameProgram: true},
		{ID: "missing", Name: "Missing"},
		{ID: "noexec", Name: "No Exec"},
	}
	if !reflect.DeepEqual(a.Actions, want) {
		t.Errorf("actions:\n got %+v\nwant %+v", a.Actions, want)
	}
}

func TestScanActionsOfAFlatpakApplication(t *testing.T) {
	s, apps := scanFake(t, "")
	a := byID(t, apps, "flatpak.desktop")
	bin := s.path("bin2/flatpak")
	// The same application with the same command is the same program, and its arguments are
	// the application's alone; another command, another application and another command of
	// flatpak are not.
	want := []Action{
		{ID: "window", Name: "New Window", Program: bin, Args: []string{"--new-window"}, FieldCodes: []string{"%U"}, SameProgram: true},
		{ID: "shell", Name: "A Shell", Program: bin, Args: []string{"run", "--command=sh", "org.example.Flat"}},
		{ID: "other", Name: "Another Application", Program: bin, Args: []string{"run", "--command=flat", "org.example.Other", "--x"}},
		{ID: "plain", Name: "Not A Run", Program: bin, Args: []string{"list"}},
	}
	if !reflect.DeepEqual(a.Actions, want) {
		t.Errorf("actions:\n got %+v\nwant %+v", a.Actions, want)
	}
}

func TestScanPrograms(t *testing.T) {
	s, apps := scanFake(t, "")
	tests := []struct {
		id      string
		program string
	}{
		{"dup", "bin1/dup"}, // the first folder of PATH wins
		{"dupalias", "bin3/dupalias"},
		{"plainbin", "bin3/plainbin"},
		{"flatpak", "bin2/flatpak"}, // the entries that run applications with it are not the program itself
		{"myscript", "home/.local/bin/myscript"},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			got := byID(t, apps, tt.id)
			want := App{ID: tt.id, Kind: KindProgram, Name: tt.id, Program: s.path(tt.program), ProgramName: tt.id, Terminal: true}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("program:\n got %+v\nwant %+v", got, want)
			}
		})
	}
}

func TestKindString(t *testing.T) {
	if KindDesktop.String() != "desktop" || KindProgram.String() != "program" {
		t.Errorf("kinds = %q, %q", KindDesktop, KindProgram)
	}
}

func TestScanCancelled(t *testing.T) {
	s := newFakeSystem(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	apps, err := Scan(ctx, s.dirs, "")
	errtest.Route(t, err, "Scan.ScanCancelled")
	if apps != nil {
		t.Errorf("a cancelled scan gave %v", ids(apps))
	}
}

// Everything of an entry is hostile text (docs/SPEC.md §21.2): what a window draws of it has no
// control character and a bounded length, and what cannot be shown as it is, is left out.
func TestScanMakesHostileTextSafe(t *testing.T) {
	s := newFakeSystem(t)
	esc := "\x1b[2J"
	long := strings.Repeat("x", 3000)
	entry := "[Desktop Entry]\nType=Application\n" +
		"Name=Evil" + esc + long + "\n" +
		"GenericName=Generic" + esc + "\n" +
		"Comment=Comment" + esc + long + "\n" +
		"Keywords=key" + esc + ";" + long + ";;\n" +
		"Categories=Cat" + esc + ";\n" +
		"StartupWMClass=Class" + esc + "\n" +
		"Icon=icon" + esc + "\n" +
		"Exec=prog --flag\n" +
		"Actions=a;\n\n[Desktop Action a]\nName=Action" + esc + "\nExec=prog\n"
	writeFile(t, s.path("user/applications/evil.desktop"), entry, 0o644)
	// A file whose name, and so its ID, has an escape sequence.
	writeFile(t, s.path("user/applications/bad"+esc+".desktop"), "[Desktop Entry]\nType=Application\nName=Bad ID\nExec=prog\n", 0o644)
	// A program whose name has one.
	writeFile(t, s.path("bin3/bad"+esc), "#!/bin/sh\n", 0o755)
	// An entry that runs a program whose path has one.
	mkdir(t, s.path("bin"+esc))
	writeFile(t, s.path("bin"+esc+"/app"), "#!/bin/sh\n", 0o755)
	writeFile(t, s.path("user/applications/bad-program.desktop"),
		"[Desktop Entry]\nType=Application\nName=Bad Program\nExec=\""+s.path("bin"+esc+"/app")+"\"\n", 0o644)

	apps, err := Scan(context.Background(), s.dirs, "")
	if err != nil {
		t.Fatal(err)
	}
	a := byID(t, apps, "evil.desktop")
	texts := map[string]string{
		"Name": a.Name, "GenericName": a.GenericName, "Comment": a.Comment, "StartupWMClass": a.StartupWMClass,
		"Icon": a.Icon, "Action": a.Actions[0].Name,
	}
	for i, k := range a.Keywords {
		texts[fmt.Sprintf("Keywords[%d]", i)] = k
	}
	for i, c := range a.Categories {
		texts[fmt.Sprintf("Categories[%d]", i)] = c
	}
	for field, text := range texts {
		if strings.ContainsRune(text, 0x1b) || len([]rune(text)) > maxComment {
			t.Errorf("%s = %q", field, text)
		}
	}
	if !strings.HasPrefix(a.Name, "Evil") || len([]rune(a.Name)) != maxName || a.Icon != "" || len(a.Keywords) != 2 {
		t.Errorf("application = %+v", a)
	}
	for _, app := range apps {
		for _, text := range []string{app.ID, app.Program, app.DesktopPath, app.Name} {
			if strings.ContainsRune(text, 0x1b) {
				t.Errorf("%s has an escape sequence in %q", app.ID, text)
			}
		}
		if app.Name == "Bad ID" || app.Name == "Bad Program" {
			t.Errorf("%q is listed", app.Name)
		}
	}
}

// An entry of more than 1 MiB is not read (docs/SPEC.md §21.2).
func TestScanSkipsALargeEntry(t *testing.T) {
	s := newFakeSystem(t)
	head := "[Desktop Entry]\nType=Application\nName=Large\nExec=prog\nComment="
	writeFile(t, s.path("user/applications/large.desktop"), head+strings.Repeat("a", 2<<20)+"\n", 0o644)
	writeFile(t, s.path("user/applications/fits.desktop"), head+strings.Repeat("a", desktopentry.MaxFileBytes-len(head)-1)+"\n", 0o644)
	apps, err := Scan(context.Background(), s.dirs, "")
	if err != nil {
		t.Fatal(err)
	}
	listed := strings.Join(ids(apps), " ")
	if strings.Contains(listed, "large.desktop") || !strings.Contains(listed, "fits.desktop") {
		t.Errorf("applications = %s", listed)
	}
}

// At most 5,000 desktop entries and 20,000 programs are read (docs/SPEC.md §21.2).
func TestScanLimits(t *testing.T) {
	root := t.TempDir()
	apps1, apps2, bin := filepath.Join(root, "user", "applications"), filepath.Join(root, "sys", "applications"), filepath.Join(root, "bin")
	for _, d := range []string{apps1, apps2, bin} {
		mkdir(t, d)
	}
	writeFile(t, filepath.Join(bin, "aaa-run"), "#!/bin/sh\n", 0o755)
	entry := []byte("[Desktop Entry]\nType=Application\nExec=aaa-run\n")
	for i := 0; i < MaxEntries-10; i++ {
		if err := os.WriteFile(filepath.Join(apps1, fmt.Sprintf("u%05d.desktop", i)), entry, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 30; i++ {
		if err := os.WriteFile(filepath.Join(apps2, fmt.Sprintf("s%05d.desktop", i)), entry, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < MaxPrograms+25; i++ {
		if err := os.WriteFile(filepath.Join(bin, fmt.Sprintf("p%05d", i)), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := envOf(map[string]string{"HOME": filepath.Join(root, "home"), "XDG_DATA_HOME": filepath.Join(root, "user"), "XDG_DATA_DIRS": filepath.Join(root, "sys"), "PATH": bin})
	dirs, err := Resolve(env)
	if err != nil {
		t.Fatal(err)
	}
	apps, err := Scan(context.Background(), dirs, "")
	if err != nil {
		t.Fatal(err)
	}
	entries, programs := 0, 0
	for _, a := range apps {
		if a.Kind == KindDesktop {
			entries++
		} else {
			programs++
		}
	}
	// The program that the entries run is one of the programs that were read, and it is not
	// listed twice.
	if entries != MaxEntries || programs != MaxPrograms-1 {
		t.Errorf("%d entries and %d programs, want %d and %d", entries, programs, MaxEntries, MaxPrograms-1)
	}
}

// A folder of applications that is a link is read; a folder that is a file, or that cannot be
// read, gives nothing and is no error.
func TestScanOddFolders(t *testing.T) {
	s := newFakeSystem(t)
	if err := os.Rename(s.path("sys1"), s.path("sys1-real")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("sys1-real", s.path("sys1")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, s.path("sys3"), "a file where a folder is expected\n", 0o644)
	mkdir(t, s.path("user/applications/closed"))
	writeFile(t, s.path("user/applications/closed/inside.desktop"), "[Desktop Entry]\nType=Application\nName=Inside\nExec=prog\n", 0o644)
	if err := os.Chmod(s.path("user/applications/closed"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(s.path("user/applications/closed"), 0o755); err != nil {
			t.Error(err)
		}
	})
	mkdir(t, s.path("bin4"))
	if err := os.Chmod(s.path("bin4"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(s.path("bin4"), 0o755); err != nil {
			t.Error(err)
		}
	})
	apps, err := Scan(context.Background(), s.dirs, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := byID(t, apps, "sysapp.desktop").DesktopPath; got != s.path("sys1/applications/sysapp.desktop") {
		t.Errorf("the entry of the linked folder = %q", got)
	}
	if os.Getuid() != 0 && strings.Contains(strings.Join(ids(apps), " "), "closed-inside.desktop") {
		t.Error("an entry of a folder that cannot be read is listed")
	}
}

// The lists of an entry are bounded: its keywords, its categories and its actions.
func TestScanBoundsTheLists(t *testing.T) {
	s := newFakeSystem(t)
	var b strings.Builder
	b.WriteString("[Desktop Entry]\nType=Application\nName=Many\nExec=prog\nKeywords=")
	for i := 0; i < maxWords+10; i++ {
		fmt.Fprintf(&b, "k%d;", i)
	}
	b.WriteString("\nActions=")
	for i := 0; i < maxActions+5; i++ {
		fmt.Fprintf(&b, "a%d;", i)
	}
	b.WriteString("\n")
	for i := 0; i < maxActions+5; i++ {
		fmt.Fprintf(&b, "\n[Desktop Action a%d]\nName=Action %d\nExec=prog --%d\n", i, i, i)
	}
	writeFile(t, s.path("user/applications/many.desktop"), b.String(), 0o644)
	apps, err := Scan(context.Background(), s.dirs, "")
	if err != nil {
		t.Fatal(err)
	}
	a := byID(t, apps, "many.desktop")
	if len(a.Keywords) != maxWords || len(a.Actions) != maxActions || a.Actions[maxActions-1].ID != fmt.Sprintf("a%d", maxActions-1) {
		t.Errorf("%d keywords and %d actions", len(a.Keywords), len(a.Actions))
	}
}

func TestResolved(t *testing.T) {
	s := newFakeSystem(t)
	tests := []struct {
		name string
		path string
		want string
	}{
		{"a file", s.path("bin1/prog"), s.path("bin1/prog")},
		{"a link", s.path("bin3/proglink"), s.path("bin1/prog")},
		{"a path that is not there is only cleaned", s.path("bin1") + "/../nothing//here", s.path("nothing/here")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolved(tt.path); got != tt.want {
				t.Errorf("resolved = %q, want %q", got, tt.want)
			}
		})
	}
}
