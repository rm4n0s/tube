// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/svg"
	"github.com/rm4n0s/tube/internal/app/apptest"
	"github.com/rm4n0s/tube/internal/desk"
	"github.com/rm4n0s/tube/internal/desk/desktest"
)

// profilesOnly is the sample of apptest without an application to run: what gtube alone has.
func profilesOnly() *apptest.Fake {
	fake := apptest.Sample()
	fake.Snap.Target = nil
	return fake
}

// menuOver is a window of gtube without an application, over a desk whose fake is deskFake.
func menuOver(t *testing.T, d desk.Desktop, deskFake *desktest.Fake) *window {
	t.Helper()
	fake := profilesOnly()
	w := openOver(t, fake, fake, d, deskFake)
	w.settle()
	return w
}

// menu is a window of gtube without an application, over the sample of desktest: eight
// applications and four launchers.
func menu(t *testing.T) *window {
	t.Helper()
	d := desktest.Sample()
	return menuOver(t, d, d)
}

// settle pumps until the icons that the lists asked for have arrived and nothing moves.
func (w *window) settle() {
	w.t.Helper()
	for range 5 {
		w.ts.Pump(10 * 1e6)
		w.ts.PumpAndSettle()
	}
}

// menuState is the state of the menu window.
func (w *window) menuState() *menuState {
	w.t.Helper()
	return gluttertest.StateOf[*menuState](w.ts, gluttertest.ByType[*Menu]())
}

// pane is the state of the right side.
func (w *window) pane() *paneState {
	w.t.Helper()
	return gluttertest.StateOf[*paneState](w.ts, gluttertest.ByType[*LauncherPane]())
}

// deskCalled says whether the desk got the call.
func (w *window) deskCalled(call string) bool { return slices.Contains(w.desk.Calls(), call) }

// deskCalls counts the calls of the desk that begin with the prefix.
func (w *window) deskCalls(prefix string) int {
	n := 0
	for _, c := range w.desk.Calls() {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

// selectApp clicks the row of an application and waits for its pane.
func (w *window) selectApp(id string) {
	w.t.Helper()
	w.tap(keyMenuApp + id)
	w.until("the pane of "+id, func() bool { return w.ts.Exists(gluttertest.ByType[*LauncherPane]()) })
	w.settle()
}

// selectLauncher shows the tab "In the menu", clicks the row of a launcher and waits for its
// pane.
func (w *window) selectLauncher(name string) {
	w.t.Helper()
	w.tap(keyMenuTab + "installed")
	w.tap(keyMenuLauncher + name)
	w.until("the pane of "+name, func() bool { return w.ts.Exists(gluttertest.ByType[*LauncherPane]()) })
	w.settle()
}

// field is the text of a field.
func (w *window) field(name string) string {
	w.t.Helper()
	return gluttertest.WidgetAs[*m.TextField](w.ts, key(name)).Controller().Text()
}

// enabled says whether the button with the key takes a click.
func (w *window) enabled(name string) bool {
	w.t.Helper()
	type button interface{ OnPressed() func() }
	b, ok := w.ts.Widget(key(name)).(button)
	if !ok {
		w.t.Fatalf("%s is no button", name)
	}
	return b.OnPressed() != nil
}

func TestTheMenuListsTheApplications(t *testing.T) {
	w := menu(t)
	for _, want := range []string{
		"Apps", "In the menu (4)", "Profiles", menuWhat,
		"Boxed", "Files", "Firefox", "Htop", "Notes", "Thunderbird", "curl", "ping",
		"Flatpak: org.example.Boxed", "nautilus", "firefox", "not supported", selectAnApp,
		"All", "Menu applications", "Programs", "Show hidden applications",
	} {
		if !w.has(want) {
			t.Errorf("the window does not show %q", want)
		}
	}
	if w.has("Keyboard Settings") {
		t.Error("a hidden application is listed")
	}
	if n := w.ts.Count(gluttertest.ByText("in the menu")); n != 2 {
		t.Errorf("%d applications are marked as in the menu, want 2", n)
	}
	// Firefox, Files, Thunderbird and Boxed have a picture; Htop, which has none, and the two
	// programs have a sign.
	if n := w.ts.Count(gluttertest.ByType[*svg.SvgPicture]()); n != 4 {
		t.Errorf("%d pictures are drawn, want 4", n)
	}
	if w.has("Connect and run firefox") || w.has("Home") {
		t.Error("the Apps tab shows the profiles")
	}
	if len(w.desk.Calls()) != 0 {
		t.Errorf("a desk that was scanned was asked: %q", w.desk.Calls())
	}
}

func TestTheSearchTheFiltersAndTheHiddenOnes(t *testing.T) {
	w := menu(t)
	shown := func(names ...string) {
		t.Helper()
		for _, name := range []string{"Boxed", "Files", "Firefox", "Htop", "Keyboard Settings", "Notes", "Thunderbird", "curl", "ping"} {
			if got, want := w.has(name), slices.Contains(names, name); got != want {
				t.Errorf("%s is shown: %v, want %v", name, got, want)
			}
		}
	}
	// The search runs as the user types.
	w.ts.EnterText(key(keyMenuSearch), "fi")
	w.ts.Pump()
	shown("Files", "Firefox")
	w.ts.EnterText(key(keyMenuSearch), "zzz")
	w.ts.Pump()
	shown()
	if !w.has(noAppMatches) {
		t.Error("the list does not say that no application matches")
	}
	w.ts.EnterText(key(keyMenuSearch), "")
	w.tap(keyMenuFilter + "programs")
	shown("curl", "ping")
	w.tap(keyMenuFilter + "menu")
	shown("Boxed", "Files", "Firefox", "Htop", "Notes", "Thunderbird")
	w.tap(keyMenuHidden)
	shown("Boxed", "Files", "Firefox", "Htop", "Keyboard Settings", "Notes", "Thunderbird")
	w.tap(keyMenuFilter + "all")
	w.tap(keyMenuHidden)
	shown("Boxed", "Files", "Firefox", "Htop", "Notes", "Thunderbird", "curl", "ping")
}

// The window looks for the applications when it opens, off the UI goroutine, and on Refresh.
func TestTheWindowLooksForTheApplications(t *testing.T) {
	d := desktest.Empty()
	d.Snap.Scanned = false
	next := desktest.Sample().Snapshot()
	d.Next = &next
	block := make(chan struct{})
	d.Block = map[string]chan struct{}{"Scan": block}
	fake := profilesOnly()
	w := openOver(t, fake, fake, d, d)

	if !w.has(lookingForApps) || w.has(noApps) {
		t.Error("the window does not say that it looks for the applications")
	}
	if w.enabled(keyMenuRefresh) {
		t.Error("Refresh takes a click while the applications are looked for")
	}
	close(block)
	w.until("the applications", func() bool { return w.has("Firefox") })
	if w.has(lookingForApps) || !w.has("In the menu (4)") {
		t.Error("the window still looks, or does not count the launchers")
	}
	if !slices.Equal(w.desk.Calls(), []string{"Scan()"}) {
		t.Errorf("Calls = %q", w.desk.Calls())
	}

	// Refresh looks again; the list stays while it does.
	block = make(chan struct{})
	d.Change(func(f *desktest.Fake) { f.Block = map[string]chan struct{}{"Scan": block} })
	w.tap(keyMenuRefresh)
	if !w.has(lookingForApps) || !w.has("Firefox") {
		t.Error("the list is gone while Refresh runs, or the window does not say that it looks")
	}
	close(block)
	w.until("the end of the refresh", func() bool { return !w.has(lookingForApps) })
	if w.deskCalls("Scan(") != 2 {
		t.Errorf("Calls = %q", w.desk.Calls())
	}
}

func TestAScanThatFailsIsShown(t *testing.T) {
	d := desktest.Empty()
	d.Snap.Scanned = false
	d.Fail = map[string]error{"Scan": &errors.Error{Tag: "LauncherListFailed"}}
	w := menuOver(t, d, d)
	w.until("the error", func() bool { return w.hasPart("Error:") })
	if !w.has("Error: The launchers cannot be read. (LauncherListFailed)") {
		t.Error("the error of the scan is not shown as its sentence")
	}
	if !w.enabled(keyMenuRefresh) {
		t.Error("Refresh takes no click after a scan that failed")
	}
}

func TestSelectingAnApplicationShowsThePaneWithTheDefaults(t *testing.T) {
	w := menu(t)
	w.selectApp("thunderbird.desktop")
	if got := w.field(keyPaneMenuName); got != "Thunderbird (Tube)" {
		t.Errorf("the name in the menu = %q", got)
	}
	if got := w.field(keyPaneName); got != "tube-thunderbird" {
		t.Errorf("the launcher name = %q", got)
	}
	for _, want := range []string{"/usr/bin/thunderbird", "Name in the menu", "Launcher name", "In the application menu", "In the bin folder (~/.local/bin)", "Install"} {
		if !w.has(want) {
			t.Errorf("the pane does not show %q", want)
		}
	}
	if w.ts.Exists(key(keyPaneUpdate)) || w.ts.Exists(key(keyPaneRemove)) || w.has(selectAnApp) {
		t.Error("an application without a launcher has Update or Remove")
	}
	if p := w.pane(); !p.inMenu || !p.inBin || !p.preview.Found() {
		t.Errorf("the marks are %v and %v, and the icon is there: %v", p.inMenu, p.inBin, p.preview.Found())
	}
	if !w.deskCalled("LauncherIcon(thunderbird.desktop, tube-thunderbird, Thunderbird (Tube))") {
		t.Errorf("the icon was not asked for with the defaults: %q", w.desk.Calls())
	}
	// Another application: a new pane, with its own names.
	w.selectApp("program/curl")
	if got := w.field(keyPaneName); got != "tube-curl" {
		t.Errorf("the launcher name of the next application = %q", got)
	}
	if !w.has(desktest.NoIconNote) {
		t.Error("the pane does not say why the icon is a letter")
	}
}

func TestInstall(t *testing.T) {
	tests := []struct {
		name string
		// prepare changes the pane of Thunderbird before Install is pressed.
		prepare func(w *window)
		call    string
		message string
	}{
		{
			"with the defaults", func(*window) {},
			"Install(thunderbird.desktop, tube-thunderbird, Thunderbird (Tube), menu, bin)",
			`Installed tube-thunderbird: look for "Thunderbird (Tube)" in the menu.`,
		},
		{
			"with what the fields have", func(w *window) {
				w.ts.EnterText(key(keyPaneMenuName), "  Mail  ")
				w.ts.EnterText(key(keyPaneName), "tube-mail")
			},
			"Install(thunderbird.desktop, tube-mail, Mail, menu, bin)", `Installed tube-mail: look for "Mail" in the menu.`,
		},
		{
			"in the bin folder only", func(w *window) { w.tap(keyPaneInMenu) },
			"Install(thunderbird.desktop, tube-thunderbird, Thunderbird (Tube), bin)", "Installed tube-thunderbird in ~/.local/bin.",
		},
		{
			"in the menu only", func(w *window) { w.tap(keyPaneInBin) },
			"Install(thunderbird.desktop, tube-thunderbird, Thunderbird (Tube), menu)",
			`Installed tube-thunderbird: look for "Thunderbird (Tube)" in the menu.`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := menu(t)
			w.selectApp("thunderbird.desktop")
			tt.prepare(w)
			w.ts.Pump()
			w.tap(keyPaneInstall)
			w.until("the message", func() bool { return w.has(tt.message) })
			if !w.deskCalled(tt.call) {
				t.Errorf("the desk did not get %q: %q", tt.call, w.desk.Calls())
			}
			w.settle()
			// The launcher is counted, the application is marked, and the pane now updates.
			if !w.has("In the menu (5)") || w.ts.Count(gluttertest.ByText("in the menu")) != 3 {
				t.Error("the new launcher is not counted, or its application is not marked")
			}
			if !w.ts.Exists(key(keyPaneUpdate)) || !w.ts.Exists(key(keyPaneRemove)) || w.ts.Exists(key(keyPaneInstall)) {
				t.Error("the pane of an application with that launcher does not have Update and Remove")
			}
			if w.menuState().noticeIsErr || w.hasPart("Error:") {
				t.Error("the message of an install is an error")
			}
		})
	}
}

func TestALauncherMustBeSomewhere(t *testing.T) {
	w := menu(t)
	w.selectApp("thunderbird.desktop")
	if !w.enabled(keyPaneInstall) || w.has(nowhereNote) {
		t.Fatal("Install takes no click with both places on")
	}
	w.tap(keyPaneInMenu)
	w.tap(keyPaneInBin)
	if w.enabled(keyPaneInstall) || !w.has(nowhereNote) {
		t.Error("Install takes a click with no place, or the pane does not say why not")
	}
	w.tap(keyPaneInBin)
	if !w.enabled(keyPaneInstall) || w.has(nowhereNote) {
		t.Error("Install takes no click with one place")
	}
}

func TestAnErrorOfAnInstallIsShownInRed(t *testing.T) {
	w := menu(t)
	w.desk.Change(func(f *desktest.Fake) {
		f.Fail = map[string]error{"Install": &errors.Error{Tag: "LauncherFileExists", Metadata: map[string]any{"path": "/home/ada/.local/bin/tube-thunderbird"}}}
	})
	w.selectApp("thunderbird.desktop")
	w.tap(keyPaneInstall)
	const sentence = `Error: "/home/ada/.local/bin/tube-thunderbird" is already there and gtube did not make it. Choose another launcher name. (LauncherFileExists)`
	w.until("the error", func() bool { return w.has(sentence) })
	if !w.menuState().noticeIsErr || !w.has("In the menu (4)") {
		t.Error("the line is not an error, or a launcher was counted")
	}
	if !w.enabled(keyPaneInstall) {
		t.Error("Install takes no click after an error")
	}
	// The next action clears the line.
	w.selectApp("program/curl")
	if w.hasPart("Error:") {
		t.Error("the error stays after the next action")
	}
}

func TestTheButtonsWaitWhileACommandRuns(t *testing.T) {
	w := menu(t)
	block := make(chan struct{})
	w.desk.Change(func(f *desktest.Fake) { f.Block = map[string]chan struct{}{"Install": block} })
	w.selectApp("thunderbird.desktop")
	w.tap(keyPaneInstall)
	w.until("the install", func() bool { return w.deskCalls("Install(") == 1 })
	w.ts.Pump()
	if w.enabled(keyPaneInstall) {
		t.Error("Install takes a click while an install runs")
	}
	w.ts.Tap(key(keyPaneInstall))
	w.ts.Pump()
	close(block)
	w.until("the message", func() bool { return w.hasPart("Installed tube-thunderbird") })
	if n := w.deskCalls("Install("); n != 1 {
		t.Errorf("the desk got %d installs, want 1", n)
	}
}

func TestUpdateAndRemove(t *testing.T) {
	w := menu(t)
	w.selectApp("firefox.desktop")
	if w.field(keyPaneMenuName) != "Firefox (Tube)" || w.field(keyPaneName) != "tube-firefox" {
		t.Errorf("the fields = %q and %q", w.field(keyPaneMenuName), w.field(keyPaneName))
	}
	if !w.ts.Exists(key(keyPaneUpdate)) || !w.ts.Exists(key(keyPaneRemove)) || w.ts.Exists(key(keyPaneInstall)) {
		t.Fatal("the pane of an application with a launcher does not have Update and Remove")
	}

	// Another launcher name makes another launcher: Install.
	w.ts.EnterText(key(keyPaneName), "tube-firefox-work")
	w.ts.Pump()
	if !w.ts.Exists(key(keyPaneInstall)) || w.ts.Exists(key(keyPaneUpdate)) {
		t.Error("a launcher name that the application has no launcher of does not give Install")
	}
	w.ts.EnterText(key(keyPaneName), "tube-firefox")
	w.ts.EnterText(key(keyPaneMenuName), "Fox")
	w.ts.Pump()

	w.tap(keyPaneUpdate)
	w.until("the message", func() bool { return w.has("Updated tube-firefox.") })
	if !w.deskCalled("Install(firefox.desktop, tube-firefox, Fox, menu, bin)") || !w.has("In the menu (4)") {
		t.Errorf("the update: %q", w.desk.Calls())
	}

	// Remove asks first.
	w.tap(keyPaneRemove)
	w.until("the question", func() bool { return w.has(`Remove "Fox" from the menu? The application itself stays.`) })
	w.tap(keyQuestionCancel)
	w.ts.PumpAndSettle()
	if w.deskCalls("Remove(") != 0 {
		t.Fatal("a remove that was cancelled reached the desk")
	}
	w.tap(keyPaneRemove)
	w.until("the question", func() bool { return w.hasPart(`Remove "Fox" from the menu?`) })
	w.tap(keyQuestionYes)
	w.until("the message", func() bool { return w.has("Removed tube-firefox.") })
	w.settle()
	if !w.deskCalled("Remove(tube-firefox)") || !w.has("In the menu (3)") {
		t.Errorf("the remove: %q", w.desk.Calls())
	}
	// The pane stays, and installs again.
	if !w.ts.Exists(key(keyPaneInstall)) || w.ts.Exists(key(keyPaneRemove)) {
		t.Error("the pane of an application whose launcher was removed does not have Install")
	}
}

// Open, beside Update, starts the application through Tube, as its launcher does.
func TestOpen(t *testing.T) {
	w := menu(t)
	w.selectApp("firefox.desktop")
	if !w.ts.Exists(key(keyPaneOpen)) {
		t.Fatal("the pane of an application with a launcher has no Open")
	}
	w.tap(keyPaneOpen)
	w.until("the message", func() bool { return w.has("Opening Firefox through Tube: select the VPN in its window.") })
	if !w.deskCalled("Open(firefox.desktop)") {
		t.Errorf("the desk got: %q", w.desk.Calls())
	}

	// A launcher name that the application has no launcher of gives Install, and no Open.
	w.ts.EnterText(key(keyPaneName), "tube-firefox-work")
	w.ts.Pump()
	if w.ts.Exists(key(keyPaneOpen)) {
		t.Error("the pane with Install has Open")
	}
	w.ts.EnterText(key(keyPaneName), "tube-firefox")
	w.ts.Pump()

	// An error is the red line.
	w.desk.Change(func(f *desktest.Fake) {
		f.Fail = map[string]error{"Open": &errors.Error{Tag: "DeskOpenFailed", Metadata: map[string]any{"gtube": "/usr/bin/gtube"}}}
	})
	w.tap(keyPaneOpen)
	w.until("the error", func() bool {
		return w.has(`Error: gtube ("/usr/bin/gtube") cannot be started. (DeskOpenFailed)`)
	})
}

func TestRemoveSaysWhichFilesStay(t *testing.T) {
	w := menu(t)
	w.desk.Change(func(f *desktest.Fake) { f.Left = []string{"/home/ada/.local/bin/tube-firefox"} })
	w.selectApp("firefox.desktop")
	w.tap(keyPaneRemove)
	w.until("the question", func() bool { return w.hasPart("from the menu?") })
	w.tap(keyQuestionYes)
	w.until("the message", func() bool {
		return w.has("Removed tube-firefox. These files are no longer gtube's, and stay: /home/ada/.local/bin/tube-firefox.")
	})
}

func TestTheLaunchersAndTheirMarks(t *testing.T) {
	w := menu(t)
	w.tap(keyMenuTab + "installed")
	w.settle()
	for _, want := range []string{
		"Firefox (Tube)", "tube-firefox", "Old Editor (Tube)", "tube-old", markAppMissing, "ping (Tube)", "tube-ping", markOtherGtube,
		"tube-broken", "broken: The launcher's record is damaged.", selectLauncher,
	} {
		if !w.has(want) {
			t.Errorf("the tab does not show %q", want)
		}
	}
	if w.has("Thunderbird") || w.ts.Exists(key(keyMenuSearch)) {
		t.Error("the tab of the launchers shows the applications")
	}
	// The two launchers that are in the menu have a picture.
	if n := w.ts.Count(gluttertest.ByType[*svg.SvgPicture]()); n != 2 {
		t.Errorf("%d pictures are drawn, want 2", n)
	}

	tests := []struct {
		name    string
		has     []string
		buttons []string
		// question is what Remove asks.
		question string
	}{
		{"tube-firefox", []string{"/usr/bin/firefox", "Name in the menu"}, []string{keyPaneUpdate, keyPaneOpen, keyPaneRemove}, `Remove "Firefox (Tube)" from the menu? The application itself stays.`},
		{
			"tube-old", []string{"/opt/old/editor", markAppMissing + ": /opt/old/editor is gone. " + onlyRemove},
			[]string{keyPaneRemove}, `Remove "Old Editor (Tube)" from the menu? The application itself stays.`,
		},
		{
			"tube-ping", []string{"/usr/bin/ping", markOtherGtube + ": " + otherGtubeFix, "Launcher name"},
			[]string{keyPaneUpdate, keyPaneOpen, keyPaneRemove}, `Remove the launcher "tube-ping"? The application itself stays.`,
		},
		{"tube-broken", []string{onlyRemove}, []string{keyPaneRemove}, `Remove the launcher "tube-broken"? The application itself stays.`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := menu(t)
			w.selectLauncher(tt.name)
			for _, want := range tt.has {
				if !w.has(want) {
					t.Errorf("the pane does not show %q", want)
				}
			}
			for _, button := range []string{keyPaneInstall, keyPaneUpdate, keyPaneOpen, keyPaneRemove} {
				if got, want := w.ts.Exists(key(button)), slices.Contains(tt.buttons, button); got != want {
					t.Errorf("the button %s is there: %v, want %v", button, got, want)
				}
			}
			if !slices.Contains(tt.buttons, keyPaneUpdate) && w.ts.Exists(key(keyPaneName)) {
				t.Error("a launcher that can only be removed has fields")
			}
			w.tap(keyPaneRemove)
			w.until("the question", func() bool { return w.has(tt.question) })
			w.tap(keyQuestionYes)
			w.until("the message", func() bool { return w.has("Removed " + tt.name + ".") })
			w.settle()
			if !w.deskCalled("Remove("+tt.name+")") || !w.has("In the menu (3)") || !w.has(selectLauncher) {
				t.Errorf("the remove: %q", w.desk.Calls())
			}
		})
	}
}

func TestALauncherOfTheListIsUpdated(t *testing.T) {
	w := menu(t)
	w.selectLauncher("tube-ping")
	if p := w.pane(); p.inMenu || !p.inBin {
		t.Errorf("the marks of a launcher that is only a program: %v and %v", p.inMenu, p.inBin)
	}
	w.tap(keyPaneInMenu)
	w.tap(keyPaneUpdate)
	w.until("the message", func() bool { return w.has("Updated tube-ping.") })
	if !w.deskCalled("Install(program/ping, tube-ping, ping (Tube), menu, bin)") {
		t.Errorf("the update: %q", w.desk.Calls())
	}
}

func TestNoLaunchers(t *testing.T) {
	d := desktest.Empty()
	w := menuOver(t, d, d)
	if !w.has(noApps) || !w.has("In the menu (0)") {
		t.Error("an empty desktop is not said to be empty")
	}
	w.tap(keyMenuTab + "installed")
	if !w.has(noLaunchers) {
		t.Error("the tab does not say that nothing is in the menu")
	}
}

// The icon is asked for again when a name changed: 300 ms after the last key, or when the
// fields are left, not on every key.
func TestTheIconFollowsTheNames(t *testing.T) {
	w := menu(t)
	w.selectApp("thunderbird.desktop")
	if n := w.deskCalls("LauncherIcon("); n != 1 {
		t.Fatalf("the icon was asked for %d times when the pane opened", n)
	}
	w.ts.EnterText(key(keyPaneName), "tube-m")
	w.ts.EnterText(key(keyPaneName), "tube-mail")
	w.ts.Pump()
	w.clock.Advance(previewDelay - 1)
	w.settle()
	if n := w.deskCalls("LauncherIcon("); n != 1 {
		t.Fatalf("the icon was asked for before the delay: %q", w.desk.Calls())
	}
	w.clock.Advance(1)
	w.until("the icon", func() bool { return w.deskCalled("LauncherIcon(thunderbird.desktop, tube-mail, Thunderbird (Tube))") })
	if n := w.deskCalls("LauncherIcon("); n != 2 {
		t.Errorf("the icon was asked for %d times after two keys, want 2", n)
	}

	// The focus that leaves the fields asks at once.
	w.ts.EnterText(key(keyPaneMenuName), "Mail")
	w.ts.Pump()
	w.tap(keyPaneInBin)
	w.until("the icon", func() bool { return w.deskCalled("LauncherIcon(thunderbird.desktop, tube-mail, Mail)") })
	// The timer of the last key finds nothing new to ask.
	w.clock.Advance(previewDelay)
	w.settle()
	if n := w.deskCalls("LauncherIcon("); n != 3 {
		t.Errorf("the icon was asked for %d times, want 3", n)
	}
}

func TestALauncherNameThatIsNoneIsSaidAtItsField(t *testing.T) {
	w := menu(t)
	w.selectApp("thunderbird.desktop")
	before := w.pane().preview
	w.desk.Change(func(f *desktest.Fake) {
		f.Fail = map[string]error{"LauncherIcon": &errors.Error{Tag: "LauncherNameInvalid"}}
	})
	w.ts.EnterText(key(keyPaneName), "Tube Mail")
	w.ts.Pump()
	w.clock.Advance(previewDelay)
	w.until("the problem", func() bool { return w.pane().nameProblem != "" })
	w.ts.Pump()
	if !w.hasPart("A launcher name has only small letters (a to z), digits and hyphens") {
		t.Error("the field does not say what a launcher name is")
	}
	if string(w.pane().preview.SVG) != string(before.SVG) {
		t.Error("the icon of the last name that was one is gone")
	}
	// A name that is one again clears it.
	w.desk.Change(func(f *desktest.Fake) { f.Fail = nil })
	w.ts.EnterText(key(keyPaneName), "tube-mail")
	w.ts.Pump()
	w.clock.Advance(previewDelay)
	w.until("the icon", func() bool { return w.pane().nameProblem == "" })
}

func TestWhatThePaneSays(t *testing.T) {
	tests := []struct {
		name string
		// change changes the sample of the desk before the window opens.
		change func(f *desktest.Fake)
		// appID is the application that is selected, or "launcher:" and a launcher's name.
		appID  string
		has    []string
		hasNot []string
	}{
		{
			"an application that gets no launcher", func(*desktest.Fake) {}, "notes_notes.desktop",
			[]string{"Snap applications are not supported.", "/snap/bin/notes"}, []string{"Install", "Launcher name"},
		},
		{
			// It is named by its ID of Flatpak, not by flatpak, which is the program of them all.
			"a Flatpak application", func(*desktest.Fake) {}, "org.example.Boxed.desktop",
			[]string{"Flatpak: org.example.Boxed", "Install", "Launcher name"}, []string{"/usr/bin/flatpak", "are not supported"},
		},
		{
			"a launcher whose Flatpak application is gone", func(f *desktest.Fake) {
				f.Snap.Launchers = append(f.Snap.Launchers, desk.Launcher{
					Name: "tube-zzz", MenuName: "Gone (Tube)", Program: "/usr/bin/flatpak", Flatpak: "org.example.Gone", InMenu: true, AppMissing: true,
				})
			}, "launcher:tube-zzz",
			[]string{"Flatpak: org.example.Gone", "application not found: the Flatpak application org.example.Gone is gone. " + onlyRemove}, []string{"/usr/bin/flatpak"},
		},
		{"an application that asks for a terminal", func(*desktest.Fake) {}, "htop.desktop", []string{needsTerminal, "Install", desktest.NoIconNote}, nil},
		{"an application that asks for none", func(*desktest.Fake) {}, "firefox.desktop", nil, []string{needsTerminal, desktest.NoIconNote, "is not in PATH"}},
		{
			"a bin folder that is not in PATH", func(f *desktest.Fake) { f.Snap.BinInPath, f.Snap.Bin = false, "/opt/my bin" }, "thunderbird.desktop",
			[]string{"In the bin folder (/opt/my bin)", "/opt/my bin is not in PATH: a terminal does not find the launcher by its name."}, nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := desktest.Sample()
			tt.change(d)
			w := menuOver(t, d, d)
			if name, ok := strings.CutPrefix(tt.appID, "launcher:"); ok {
				w.selectLauncher(name)
			} else {
				w.selectApp(tt.appID)
			}
			for _, want := range tt.has {
				if !w.has(want) {
					t.Errorf("the pane does not show %q", want)
				}
			}
			for _, bad := range tt.hasNot {
				if w.has(bad) || w.hasPart(bad) {
					t.Errorf("the pane shows %q", bad)
				}
			}
		})
	}
}

// The profiles are a tab of the menu window, as they are without an application: no Connect.
func TestTheProfilesTab(t *testing.T) {
	w := menu(t)
	w.tap(keyMenuTab + "profiles")
	w.ts.PumpAndSettle()
	for _, want := range []string{"Home", "Work", "Add", "Details", "Delete", "In the menu (4)"} {
		if !w.has(want) {
			t.Errorf("the tab does not show %q", want)
		}
	}
	if w.ts.Exists(key(keyProfilesConnect)) || w.hasPart("Connect") || w.has("Firefox") {
		t.Error("the profiles of gtube alone have Connect, or the applications are still shown")
	}
	// The page of a profile opens under the tab, with its arrow back; another tab has no arrow.
	w.tap(keyProfilesDetails)
	w.ts.PumpAndSettle()
	if !w.ts.Exists(key(keyProfileBack)) || w.ts.Exists(key(keyProfileConnect)) || !w.ts.Exists(key(keyMenuTab+"apps")) {
		t.Error("the page of a profile has no arrow back, has Connect, or lost the tabs")
	}
	w.tap(keyMenuTab + "apps")
	w.ts.PumpAndSettle()
	if w.ts.Exists(key(keyProfileBack)) || !w.has("Firefox") {
		t.Error("the Apps tab has the arrow back of a profile's page")
	}
	w.tap(keyMenuTab + "profiles")
	w.tap(keyProfileBack)
	w.ts.PumpAndSettle()
	if !w.has("Work") || w.ts.Exists(key(keyProfileBack)) {
		t.Error("the arrow back does not go back to the profiles")
	}
}

// With an application to run there is no menu: the window is the one of step 9.2, whatever
// desk it was given.
func TestAnApplicationToRunHasNoMenu(t *testing.T) {
	fake := apptest.Sample()
	d := desktest.Sample()
	w := openOver(t, fake, fake, d, d)
	if !w.has("Connect and run firefox") || !w.has("Select a VPN for firefox") || w.has("Thunderbird") || w.ts.Exists(key(keyMenuTab+"apps")) {
		t.Error("a window with an application to run shows the menu")
	}
}

// failingDesk is the fake desk with one command that fails as a command of the desk does: with
// an error that is made where the command runs, which is a goroutine of a state.
type failingDesk struct {
	*desktest.Fake
	// on is the name of the command that fails; "" lets every command work.
	on string
}

func (f *failingDesk) Scan(ctx context.Context) error {
	if f.on == "Scan" {
		return errors.New("TestCommandFailed", "the applications cannot be looked for")
	}
	return f.Fake.Scan(ctx)
}

func (f *failingDesk) Install(ctx context.Context, appID string, spec desk.Spec) error {
	if f.on == "Install" {
		return errors.New("TestCommandFailed", "the launcher cannot be installed")
	}
	return f.Fake.Install(ctx, appID, spec)
}

func (f *failingDesk) Remove(ctx context.Context, name string) ([]string, error) {
	if f.on == "Remove" {
		return nil, errors.New("TestCommandFailed", "the launcher cannot be removed")
	}
	return f.Fake.Remove(ctx, name)
}

func (f *failingDesk) LauncherIcon(ctx context.Context, appID, name, menuName string) (desk.Icon, string, error) {
	if f.on == "LauncherIcon" {
		return desk.Icon{}, "", errors.New("TestCommandFailed", "the icon cannot be made")
	}
	return f.Fake.LauncherIcon(ctx, appID, name, menuName)
}

func (f *failingDesk) Icon(ctx context.Context, appID string) (desk.Icon, error) {
	if f.on == "Icon" {
		return desk.Icon{}, errors.New("TestCommandFailed", "the icon cannot be read")
	}
	return f.Fake.Icon(ctx, appID)
}

// The route of an error that a command of the desk makes, in the goroutine that runs it,
// starts at the method of the window that asked for the command (CLAUDE.md "Error handling").
func TestTheErrorOfACommandOfTheDeskStartsAtTheWindow(t *testing.T) {
	tests := []struct {
		name string
		on   string
		// ask makes the window ask for the command.
		ask func(w *window)
		// where reads the error where the window keeps it.
		where     func(w *window) error
		wantRoute string
		// shown says that the window shows the error; the error of an icon goes to the log.
		shown bool
	}{
		{
			name: "looking for the applications", on: "Scan",
			ask:       func(w *window) { w.tap(keyMenuRefresh) },
			where:     func(w *window) error { return w.menuState().scanErr },
			wantRoute: "menuState.refresh->", shown: true,
		},
		{
			name: "installing", on: "Install",
			ask: func(w *window) {
				w.selectApp("thunderbird.desktop")
				w.tap(keyPaneInstall)
			},
			where:     func(w *window) error { return w.menuState().err },
			wantRoute: "menuState.install->", shown: true,
		},
		{
			name: "removing", on: "Remove",
			ask: func(w *window) {
				w.selectApp("firefox.desktop")
				w.tap(keyPaneRemove)
				w.until("the question", func() bool { return w.hasPart("from the menu?") })
				w.tap(keyQuestionYes)
			},
			where:     func(w *window) error { return w.menuState().err },
			wantRoute: "menuState.remove->", shown: true,
		},
		{
			name: "making the icon", on: "LauncherIcon",
			ask:       func(w *window) { w.tap(keyMenuApp + "thunderbird.desktop") },
			where:     func(w *window) error { return w.pane().err },
			wantRoute: "paneState.askPreview->",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := desktest.Sample()
			bad := &failingDesk{Fake: d}
			w := menuOver(t, bad, d)
			bad.on = tt.on
			tt.ask(w)
			w.until("the error", func() bool { return tt.where(w) != nil })
			wantRoute(t, tt.where(w), tt.wantRoute, "GoErr->", "failingDesk."+tt.on+".TestCommandFailed")
			w.ts.Pump()
			if got := w.hasPart("Error:"); got != tt.shown {
				t.Errorf("the window shows the error: %v, want %v", got, tt.shown)
			}
			if !tt.shown && !strings.Contains(w.log.String(), logIconFailed) {
				t.Errorf("the error of an icon is not in the log: %s", w.log.String())
			}
		})
	}
}

// An icon that cannot be read shows the plain sign, and is logged once.
func TestAnIconThatFailsIsLoggedOnce(t *testing.T) {
	d := desktest.Sample()
	bad := &failingDesk{Fake: d, on: "Icon"}
	w := menuOver(t, bad, d)
	if n := w.ts.Count(gluttertest.ByType[*svg.SvgPicture]()); n != 0 {
		t.Errorf("%d pictures are drawn although no icon can be read", n)
	}
	if !w.has("Firefox") {
		t.Error("the list is not shown")
	}
	// Building the rows again does not log again.
	w.tap(keyMenuFilter + "menu")
	w.tap(keyMenuFilter + "all")
	w.settle()
	if n := strings.Count(w.log.String(), `"icon":"application firefox.desktop"`); n != 1 {
		t.Errorf("the failure of one icon is logged %d times, want 1:\n%s", n, w.log.String())
	}
	if !strings.Contains(w.log.String(), logIconFailed) || !strings.Contains(w.log.String(), "TestCommandFailed") {
		t.Errorf("the log does not have the error:\n%s", w.log.String())
	}
}

// A change of the desk that the window did not ask for is drawn: another gtube, or the user,
// changed the launchers and Refresh found it.
func TestAChangeOfTheDeskIsDrawn(t *testing.T) {
	w := menu(t)
	w.selectLauncher("tube-firefox")
	w.desk.Change(func(f *desktest.Fake) {
		f.Snap.Launchers = slices.DeleteFunc(slices.Clone(f.Snap.Launchers), func(l desk.Launcher) bool { return l.Name == "tube-firefox" })
	})
	w.desk.Emit()
	w.until("the new count", func() bool { return w.has("In the menu (3)") })
	if !w.has(selectLauncher) || w.ts.Exists(gluttertest.ByType[*LauncherPane]()) {
		t.Error("the pane of a launcher that is gone stays")
	}
}

func TestGoldenMenu(t *testing.T) {
	tests := []struct {
		name string
		dark bool
		// prepare brings the window to what the image shows.
		prepare func(w *window)
	}{
		{"menu-apps", false, func(*window) {}},
		{"menu-apps-dark", true, func(*window) {}},
		{"menu-pane", false, func(w *window) { w.selectApp("thunderbird.desktop") }},
		{"menu-installed", false, func(w *window) { w.selectLauncher("tube-firefox") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := menu(t)
			if tt.dark {
				dark(w.ts)
				w.ts.PumpAndSettle()
			}
			tt.prepare(w)
			w.settle()
			w.ts.MatchesGolden(tt.name)
			if tt.name == "menu-pane" {
				w.proof("10.6-menu")
			}
		})
	}
}

// The menu window has no tray icon, and its close button ends gtube (docs/SPEC.md §21.6).
func TestClosingTheMenuWindowEndsGtube(t *testing.T) {
	w := menu(t)
	w.selectApp("thunderbird.desktop")
	if !w.closeWindow() {
		t.Error("the close button of the menu window was refused")
	}
	w.ts.Pump()
	if w.fd.TrayRegistered() {
		t.Error("the menu window has a tray icon")
	}
	if w.shell().result.Started {
		t.Error("the menu window reported an application that was started")
	}
}
