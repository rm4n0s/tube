// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/app/apptest"
)

// running is a window on the run screen: firefox runs through Work, as apptest.Running has it.
// change changes the fake before the window opens.
func running(t *testing.T, change func(f *apptest.Fake)) *window {
	t.Helper()
	fake := apptest.Running()
	if change != nil {
		change(fake)
	}
	return runningOver(t, fake, fake)
}

// runningOver is running over an application of the test.
func runningOver(t *testing.T, a app.Application, fake *apptest.Fake) *window {
	t.Helper()
	w := open(t, a, fake)
	startRun(w)
	return w
}

// startRun connects a profile that asks nothing and waits for the run screen, with the tray
// icon when the desktop of the test shows one.
func startRun(w *window) {
	w.t.Helper()
	connectProfile(w, "id-home")
	w.until("the run screen", func() bool { return w.shell().page == pageRun })
	w.until("the answer about the tray", func() bool { return w.shell().trayAsked })
	w.ts.PumpAndSettle()
}

// showTab shows a tab of the run screen.
func showTab(w *window, name string) {
	w.t.Helper()
	w.tap(keyRunTab + name)
	w.ts.PumpAndSettle()
}

// headerTexts are the texts of the first line of the run screen, joined.
func headerTexts(w *window) string {
	var out []string
	for _, e := range gluttertest.Descendant(key(keyRunHeader), gluttertest.ByType[*m.Text]()).Find(w.ts) {
		out = append(out, e.Widget().(*m.Text).Data().OrElse(""))
	}
	return strings.Join(out, " ")
}

func TestTheFirstLineOfTheRunScreen(t *testing.T) {
	tests := []struct {
		name   string
		change func(f *apptest.Fake)
		want   string
	}{
		{"connected", nil, "firefox through Work connected 00:12:31 1.2 MB/s 80.0 kB/s"},
		{"connecting again", func(f *apptest.Fake) { f.Run.State = "reconnecting" }, "firefox through Work connecting again… 1.2 MB/s 80.0 kB/s"},
		{"disconnected", func(f *apptest.Fake) { f.Run.State = "disconnected" }, "firefox through Work disconnected 1.2 MB/s 80.0 kB/s"},
		{"login refused", func(f *apptest.Fake) { f.Run.State = "refused" }, "firefox through Work login refused 1.2 MB/s 80.0 kB/s"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := running(t, tt.change)
			if got := headerTexts(w); got != tt.want {
				t.Errorf("the first line is %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTheRatesHaveArrows(t *testing.T) {
	w := running(t, nil)
	for name, icon := range map[string]m.IconData{"down": m.Icons.ArrowDownward(), "up": m.Icons.ArrowUpward()} {
		if !w.ts.Exists(gluttertest.Descendant(key(keyRunHeader), gluttertest.ByIcon(icon))) {
			t.Errorf("the first line has no arrow %s", name)
		}
	}
	// The run screen has its own first line: the bar no longer says what will happen.
	if w.has("Select a VPN for firefox") {
		t.Error("the bar still says to select a VPN")
	}
}

func TestTheTerminalOfTheApplicationHasOneSize(t *testing.T) {
	w := running(t, nil)
	if cols, rows := w.fake.Size(); cols != outputCols || rows != outputRows {
		t.Errorf("the terminal is %dx%d, want %dx%d", cols, rows, outputCols, outputRows)
	}
}

func TestTheStatusTab(t *testing.T) {
	w := running(t, nil)
	for _, want := range []string{
		"firefox, running", "Work, connected for 00:12:31", "10.8.0.2/24", "10.0.0.53", "1500",
		"1.5 GB   1,100,000 packets   1.2 MB/s", "80.0 MB   400,000 packets   80.0 kB/s", "3 packets",
		"11:40:00", "connected to Home; running firefox", "11:47:29", "now using Work",
	} {
		if !w.has(want) {
			t.Errorf("the Status tab does not show %q", want)
		}
	}
}

func TestTheStatusTabFollowsTheRunState(t *testing.T) {
	w := running(t, nil)
	// A change of the application is read at once.
	w.fake.Change(func(f *apptest.Fake) { f.Run.State, f.Run.Dropped = "reconnecting", 1 })
	w.fake.Emit()
	w.until("the new state", func() bool { return w.has("Work, connecting again… (00:12:31)") })
	if !w.has("1 packet") || !w.has("-") {
		t.Error("the tab does not show one dropped packet, and no address while there is no tunnel")
	}
	// And a second of the clock reads it too.
	w.fake.Change(func(f *apptest.Fake) { f.Run.State, f.Run.Now = "connected", f.Run.Now.Add(time.Second) })
	w.clock.Advance(time.Second)
	w.until("the second", func() bool { return w.has("Work, connected for 00:12:32") })
}

func TestTheOutputTab(t *testing.T) {
	w := running(t, nil)
	showTab(w, "Output")
	// The list rests at its end: the last lines are shown, the first ones are not built.
	for _, want := range []string{"firefox: line 40 of the output", "firefox: line 30 of the output"} {
		if !w.has(want) {
			t.Errorf("the Output tab does not show %q", want)
		}
	}
	if w.has("firefox: line 1 of the output") {
		t.Error("the first line is shown: the list is not at its end")
	}
	// A new line is followed.
	w.fake.Change(func(f *apptest.Fake) { f.Out = append(f.Out, "firefox: a new line") })
	w.fake.Emit()
	w.until("the new line", func() bool { return w.has("firefox: a new line") })
}

func TestTheOutputTabKeepsItsPlaceWhenScrolledUp(t *testing.T) {
	w := running(t, func(f *apptest.Fake) {
		for i := range 200 {
			f.Out = append(f.Out, fmt.Sprintf("more %d", i))
		}
	})
	showTab(w, "Output")
	list := key(keyOutputList)
	// Scrolled up, the list does not follow the end any more.
	w.ts.Drag(list, m.Offset{Dy: 600})
	w.ts.PumpAndSettle()
	if w.has("more 199") {
		t.Fatal("the last line is still shown after scrolling up")
	}
	shown := func() string {
		for _, e := range gluttertest.Descendant(list, gluttertest.ByType[*m.Text]()).Find(w.ts) {
			return e.Widget().(*m.Text).Data().OrElse("")
		}
		return ""
	}
	before := shown()
	w.fake.Change(func(f *apptest.Fake) { f.Out = append(f.Out, "newer 1", "newer 2", "newer 3") })
	w.fake.Emit()
	w.until("the change to be read", func() bool { return w.shell().outputVersion > 0 })
	w.ts.PumpAndSettle()
	if w.has("newer 3") {
		t.Error("the list followed the end while it was scrolled up")
	}
	if after := shown(); after != before {
		t.Errorf("the lines moved under the reader: %q is now where %q was", after, before)
	}
}

func TestTypingForTheApplication(t *testing.T) {
	w := running(t, nil)
	showTab(w, "Output")
	w.ts.EnterText(key(keyOutputField), "yes please")
	w.tap(keyOutputSend)
	w.until("the line", func() bool { return string(w.fake.Typed()) == "yes please\r" })
	if got := w.ts.Widget(key(keyOutputField)).(*m.TextField).Controller().Text(); got != "" {
		t.Errorf("the field has %q after Send", got)
	}
	// Ctrl-C is the key that a terminal sends.
	w.tap(keyOutputCtrlC)
	w.until("the key", func() bool { return string(w.fake.Typed()) == "yes please\r\x03" })
}

func TestAnErrorOfTheInputIsShown(t *testing.T) {
	w := running(t, func(f *apptest.Fake) {
		f.Fail = map[string]error{"Input": &errors.Error{Tag: "TestNoTerminal", Message: "the terminal is closed"}}
	})
	showTab(w, "Output")
	w.tap(keyOutputCtrlC)
	w.until("the error", func() bool { return w.has("Error: the terminal is closed (TestNoTerminal)") })
}

func TestTheNetworkTab(t *testing.T) {
	w := running(t, nil)
	showTab(w, "Network")
	if !w.has("firefox uses Work.") || !w.has("in use") {
		t.Error("the tab does not say which profile is in use")
	}
	// The profile in use is selected, and has a check mark: color is only an addition.
	if got := w.shell().networkSelected; got != "id-work" {
		t.Errorf("selected %q, want the profile in use", got)
	}
	if !w.ts.Exists(gluttertest.Descendant(key(keyNetworkRow+"id-work"), gluttertest.ByIcon(m.Icons.CheckCircle()))) {
		t.Error("the profile in use has no check mark")
	}
	// The profile in use cannot be used again while it is connected.
	if w.ts.Widget(key(keyNetworkUse)).(*m.FilledButton).OnPressed() != nil {
		t.Error("Use can be pressed for the profile that is in use")
	}
}

func TestWhatTheNetworkTabSays(t *testing.T) {
	tests := []struct {
		state string
		want  string
	}{
		{"reconnecting", "firefox has no network: connecting again to Work…"},
		{"refused", "firefox has no network: the server refused the login."},
		{"disconnected", "firefox has no network: disconnected."},
	}
	for _, tt := range tests {
		t.Run(tt.state, func(t *testing.T) {
			w := running(t, func(f *apptest.Fake) { f.Run.State = tt.state })
			showTab(w, "Network")
			if !w.has(tt.want) {
				t.Errorf("the tab does not say %q", tt.want)
			}
			// Without a network the profile that was in use can be used again.
			if tt.state != "reconnecting" && w.ts.Widget(key(keyNetworkUse)).(*m.FilledButton).OnPressed() == nil {
				t.Error("Use cannot be pressed for the profile that was in use")
			}
		})
	}
}

func TestUseAnotherProfile(t *testing.T) {
	w := running(t, nil)
	showTab(w, "Network")
	before := len(w.fake.Calls())
	w.tap(keyNetworkRow + "id-home")
	w.tap(keyNetworkUse)
	const call = "Switch(id-home, nil, keep nothing)"
	w.until("the switch", func() bool { return w.called(call) })
	w.until("the message", func() bool { return w.has("Now using Home.") })
	if got := w.fake.Calls()[before:]; len(got) != 1 {
		t.Errorf("the application was called with %v, want only the switch", got)
	}
	if w.shell().page != pageRun || w.shell().tab != tabNetwork {
		t.Error("the Network tab is not shown after the switch")
	}
}

func TestADoubleClickUsesAProfile(t *testing.T) {
	w := running(t, nil)
	showTab(w, "Network")
	w.tap(keyNetworkRow + "id-home")
	w.clock.Advance(200 * time.Millisecond)
	w.tap(keyNetworkRow + "id-home")
	w.until("the switch", func() bool { return w.called("Switch(id-home, nil, keep nothing)") })
}

func TestASwitchThatFailsChangesNothing(t *testing.T) {
	w := running(t, func(f *apptest.Fake) {
		f.Fail = map[string]error{"Switch": &errors.Error{Tag: "TestNoAnswer", Message: "the server does not answer"}}
	})
	showTab(w, "Network")
	w.tap(keyNetworkRow + "id-home")
	w.tap(keyNetworkUse)
	w.until("the error", func() bool { return w.has("Error: the server does not answer (TestNoAnswer)") })
	if !w.has("firefox uses Work.") {
		t.Error("the tab does not say that the profile in use is still in use")
	}
}

func TestASwitchCanBeCancelled(t *testing.T) {
	w := running(t, func(f *apptest.Fake) { f.Block = map[string]chan struct{}{"Switch": make(chan struct{})} })
	showTab(w, "Network")
	w.tap(keyNetworkRow + "id-home")
	w.tap(keyNetworkUse)
	w.until("the switch", func() bool { return w.shell().switching != nil })
	w.clock.Advance(2 * time.Second)
	w.until("the seconds", func() bool { return w.has("Connecting to Home… 2 s") })
	// While it connects, the profile in use stays in use, and nothing else can be asked for.
	if !w.has("in use") || w.ts.Widget(key(keyNetworkUse)).(*m.FilledButton).OnPressed() != nil {
		t.Error("the profile in use is not in use while another one connects, or Use can be pressed")
	}
	w.tap(keyNetworkCancel)
	w.until("the end of the switch", func() bool { return w.shell().switching == nil })
	w.ts.Pump()
	if !w.has(cancelled) {
		t.Errorf("the message line does not say %q", cancelled)
	}
}

func TestASwitchToAProfileThatAsksForAPassword(t *testing.T) {
	// The application runs through Home here, so that Work is another profile.
	w := running(t, func(f *apptest.Fake) { f.Run.ProfileID, f.Run.ProfileName = "id-home", "Home" })
	showTab(w, "Network")
	w.tap(keyNetworkRow + "id-work")
	w.tap(keyNetworkUse)
	w.until("the login page", func() bool { return w.shell().page == pageLogin })
	w.ts.Pump()
	// The button says what it does here.
	if !w.has("Use") || w.has("Connect") {
		t.Error("the button of the login page is not Use")
	}
	w.ts.EnterText(key(keyLoginPassword), secret)
	w.tap(keyLoginConnect)
	w.until("the switch", func() bool { return w.called("Switch(id-work, ada, ***, keep the password)") })
	w.until("the run screen", func() bool { return w.shell().page == pageRun && w.shell().switching == nil })
	w.ts.Pump()
	if w.shell().tab != tabNetwork || !w.has("Now using Work.") {
		t.Error("the Network tab does not say that the profile is used now")
	}
}

func TestARefusedSwitchGoesToTheLoginPage(t *testing.T) {
	w := running(t, func(f *apptest.Fake) {
		f.Run.ProfileID, f.Run.ProfileName = "id-home", "Home"
		f.Fail = map[string]error{"Switch": &errors.Error{Tag: "AuthFailed", Message: "the server refused the login"}}
	})
	showTab(w, "Network")
	w.tap(keyNetworkRow + "id-work")
	w.tap(keyNetworkUse)
	w.until("the login page", func() bool { return w.shell().page == pageLogin })
	w.ts.Pump()
	w.ts.EnterText(key(keyLoginUser), "grace")
	w.ts.EnterText(key(keyLoginPassword), secret)
	w.tap(keyLoginConnect)
	w.until("the refusal", func() bool { return w.shell().err != nil && w.shell().page == pageLogin })
	w.ts.Pump()
	if got := w.ts.Widget(key(keyLoginUser)).(*m.TextField).Controller().Text(); got != "grace" {
		t.Errorf("the user name is %q after the refusal", got)
	}
	// Cancel goes back to the run screen: the application still runs through Home.
	w.tap(keyLoginCancel)
	if w.shell().page != pageRun {
		t.Error("Cancel did not go back to the run screen")
	}
}

func TestDisconnectAsksFirst(t *testing.T) {
	const question = "Disconnect? firefox keeps running without network."
	tests := []struct {
		name   string
		answer string
		want   bool
	}{
		{"cancel", keyQuestionCancel, false},
		{"disconnect", keyQuestionYes, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := running(t, nil)
			showTab(w, "Network")
			w.tap(keyNetworkDisconnect)
			w.until("the question", func() bool { return w.has(question) })
			w.tap(tt.answer)
			w.until("the question to close", func() bool { return !w.has(question) })
			if !tt.want {
				w.ts.Pump(50 * time.Millisecond)
				if w.called("Disconnect()") {
					t.Error("the network was taken away after Cancel")
				}
				return
			}
			w.until("the disconnect", func() bool { return w.called("Disconnect()") })
		})
	}
}

func TestNothingIsWrittenAfterTheApplicationEnded(t *testing.T) {
	// The window ends with the application; until it is gone, its last frame says so, and
	// nothing can be written or switched any more.
	w := running(t, nil)
	showTab(w, "Output")
	w.fake.Change(func(f *apptest.Fake) { f.Run.AppRunning, f.Run.Exit = false, 2 })
	w.fake.Emit()
	w.until("the end", func() bool { return w.ts.ExitRequests() == 1 })
	w.ts.Pump()
	if got := headerTexts(w); got != "firefox ended (status 2)" {
		t.Errorf("the first line is %q after the end", got)
	}
	if w.ts.Widget(key(keyOutputSend)).(*m.FilledButton).OnPressed() != nil || w.ts.Widget(key(keyOutputCtrlC)).(*m.OutlinedButton).OnPressed() != nil {
		t.Error("the buttons of the Output tab can be pressed after the end")
	}
	gluttertest.StateOf[*outputState](w.ts, gluttertest.ByType[*OutputTab]()).send()
	w.ts.Pump(50 * time.Millisecond)
	if len(w.fake.Typed()) != 0 {
		t.Errorf("%q was written after the end", w.fake.Typed())
	}
}

// TestTheErrorOfACommandOfTheRunScreenStartsAtTheShell is the run screen's part of
// TestTheErrorOfACommandStartsAtThePage.
func TestTheErrorOfACommandOfTheRunScreenStartsAtTheShell(t *testing.T) {
	tests := []struct {
		name      string
		on        string
		ask       func(w *window)
		wantRoute string
	}{
		{
			name: "typing for the application", on: "Input",
			ask: func(w *window) {
				showTab(w, "Output")
				w.tap(keyOutputCtrlC)
			},
			wantRoute: "shellState.input->",
		},
		{
			name: "using another profile", on: "Switch",
			ask: func(w *window) {
				showTab(w, "Network")
				w.tap(keyNetworkRow + "id-home")
				w.tap(keyNetworkUse)
			},
			wantRoute: "shellState.useSelected->shellState.switchTo->",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.Running()
			bad := &failing{Fake: fake}
			w := runningOver(t, bad, fake)
			bad.on = tt.on
			tt.ask(w)
			w.until("the error", func() bool { return w.shell().err != nil })
			wantRoute(t, w.shell().err, tt.wantRoute, "GoErr->", "failing."+tt.on+".TestCommandFailed")
		})
	}
}

func TestGoldenRun(t *testing.T) {
	tests := []struct {
		name   string
		tab    string
		dark   bool
		change func(f *apptest.Fake)
	}{
		{"run-status", "Status", false, nil},
		{"run-status-dark", "Status", true, nil},
		{"run-status-reconnecting", "Status", false, func(f *apptest.Fake) { f.Run.State, f.Run.Addrs, f.Run.DNS = "reconnecting", nil, nil }},
		{"run-output", "Output", false, nil},
		{"run-network", "Network", false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := running(t, tt.change)
			if tt.dark {
				dark(w.ts)
				w.ts.PumpAndSettle()
			}
			showTab(w, tt.tab)
			w.ts.MatchesGolden(tt.name)
			switch tt.name {
			case "run-status":
				w.proof("9.5-status")
			case "run-output":
				w.proof("9.5-output")
			case "run-network":
				w.proof("9.5-network")
			}
		})
	}
}
