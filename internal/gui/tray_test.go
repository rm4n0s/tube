// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/desktop"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/tube/assets"
	"github.com/rm4n0s/tube/internal/app/apptest"
)

// The texts of docs/SPEC.md §20.5 and §20.6 for firefox.
const (
	keepsRunning   = "Tube keeps firefox running. Its icon is in the tray."
	staysMinimized = "This desktop shows no tray icons: Tube stays minimized while firefox runs."
	stopQuestion   = "firefox is still running. Stop it and quit?"
)

// runningWithoutTray is running on a desktop that shows no tray icons.
func runningWithoutTray(t *testing.T) *window {
	t.Helper()
	fake := apptest.Running()
	w := open(t, fake, fake)
	w.fd.DisableTray()
	startRun(w)
	return w
}

// closeWindow is the close button of the window; it says whether the window may close.
func (w *window) closeWindow() bool {
	w.t.Helper()
	return w.ts.Dispatcher().RequestClose(w.ts.View.ViewID())
}

// hidden says whether the window is hidden.
func (w *window) hidden() bool { return w.ts.WindowHidden(w.ts.View.ViewID()) }

// actions counts the actions of a kind that the window was asked for.
func (w *window) actions(kind ui.WindowActionKind) int {
	n := 0
	for _, a := range w.ts.WindowActions() {
		if a.Kind == kind {
			n++
		}
	}
	return n
}

// wait runs what was handed to the UI goroutine until done says so: it works for a hidden
// window too, which has no frames.
func (w *window) wait(what string, done func() bool) {
	w.t.Helper()
	w.fd.WaitFor(what, done)
}

// hide closes the window of a run with a tray, and waits until it is hidden.
func (w *window) hide() {
	w.t.Helper()
	if w.closeWindow() {
		w.t.Fatal("the window was allowed to close while the application runs")
	}
	w.wait("the window to hide", w.hidden)
}

// bodies are the texts of the notifications so far.
func (w *window) bodies() []string {
	var out []string
	for _, n := range w.fd.Notifications() {
		out = append(out, n.Body)
	}
	return out
}

// comesBack is the task bar bringing a minimized window back: the window lost the focus when
// it was minimized, and gets it again.
func (w *window) comesBack() {
	w.t.Helper()
	id := w.ts.View.ViewID()
	info := w.ts.View.Window()
	for _, focused := range []bool{false, true} {
		info.Activated = focused
		w.ts.SetWindowInfo(id, info)
	}
}

// setState changes the state of the VPN of the fake, and tells the window.
func (w *window) setState(state string) {
	w.fake.Change(func(f *apptest.Fake) { f.Run.State = state })
	w.fake.Emit()
}

func TestClosingBeforeTheApplicationRunsEndsTheApp(t *testing.T) {
	tests := []struct {
		name string
		open func(w *window)
	}{
		{"the profiles", func(*window) {}},
		{"the page of a profile", func(w *window) {
			w.tap(keyProfileRow + "id-home")
			w.tap(keyProfilesDetails)
		}},
		{"the login page", func(w *window) {
			connectProfile(w, "id-work")
			w.until("the login page", func() bool { return w.shell().page == pageLogin })
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := sample(t)
			tt.open(w)
			if w.fd.TrayRegistered() {
				t.Error("there is a tray icon before an application runs")
			}
			if !w.closeWindow() {
				t.Error("the window was not allowed to close")
			}
			if w.hidden() || w.actions(ui.WindowActionMinimize) != 0 {
				t.Error("the window was hidden or minimized instead of closed")
			}
			if len(w.fd.Notifications()) != 0 {
				t.Errorf("notifications: %q", w.bodies())
			}
		})
	}
}

func TestClosingWhileTheApplicationRunsHidesTheWindow(t *testing.T) {
	w := running(t, nil)
	w.wait("the tray icon", w.fd.TrayRegistered)
	w.hide()
	if w.actions(ui.WindowActionMinimize) != 0 {
		t.Error("the window was minimized instead of hidden")
	}
	if n := w.ts.ExitRequests(); n != 0 {
		t.Errorf("%d exit requests", n)
	}
	if w.called("Stop()") || w.called("Disconnect()") {
		t.Errorf("closing the window called the application: %v", w.fake.Calls())
	}
	// The first hide of the run is explained, once.
	w.wait("the notification", func() bool { return len(w.fd.Notifications()) == 1 })
	note := w.fd.Notifications()[0]
	if note.Summary != "Tube" || note.Body != keepsRunning {
		t.Errorf("the notification is %q: %q", note.Summary, note.Body)
	}
	w.fd.ClickTrayMenuItem(trayShow)
	if w.hidden() {
		t.Fatal("the window is still hidden")
	}
	w.hide()
	w.ts.FlushPosted()
	time.Sleep(20 * time.Millisecond)
	w.ts.FlushPosted()
	if got := w.bodies(); len(got) != 1 {
		t.Errorf("the second hide was explained again: %q", got)
	}
}

func TestClosingWithoutATrayMinimizesTheWindow(t *testing.T) {
	w := runningWithoutTray(t)
	if w.fd.TrayRegistered() || w.ts.Exists(key(keyTray)) {
		t.Fatal("there is a tray icon on a desktop that shows none")
	}
	if w.closeWindow() {
		t.Fatal("the window was allowed to close while the application runs")
	}
	w.wait("the window to be minimized", func() bool { return w.actions(ui.WindowActionMinimize) == 1 })
	if w.hidden() {
		t.Error("the window is hidden on a desktop without a tray: nothing could bring it back")
	}
	if n := w.ts.ExitRequests(); n != 0 {
		t.Errorf("%d exit requests", n)
	}
	// The first time, the message line says why.
	w.until("the message", func() bool { return w.has(staysMinimized) })
	if len(w.fd.Notifications()) != 0 {
		t.Errorf("notifications: %q", w.bodies())
	}
	// The task bar brings the window back; the next close says nothing again.
	w.comesBack()
	showTab(w, "Output")
	if w.has(staysMinimized) {
		t.Fatal("the message stays after an action")
	}
	if w.closeWindow() {
		t.Fatal("the window was allowed to close while the application runs")
	}
	w.wait("the window to be minimized again", func() bool { return w.actions(ui.WindowActionMinimize) == 2 })
	w.ts.Pump()
	if w.has(staysMinimized) {
		t.Error("the second minimize was explained again")
	}
}

func TestATrayThatWentAwayMinimizesTheWindow(t *testing.T) {
	// The panel ended while the application ran: a hidden window could not be brought back.
	w := running(t, nil)
	w.wait("the tray icon", w.fd.TrayRegistered)
	w.fd.DisableTray()
	if w.closeWindow() {
		t.Fatal("the window was allowed to close while the application runs")
	}
	w.wait("the window to be minimized", func() bool { return w.actions(ui.WindowActionMinimize) == 1 })
	if w.hidden() {
		t.Error("the window is hidden though the desktop shows no tray icons any more")
	}
}

func TestTheEndOfTheSessionClosesTheWindow(t *testing.T) {
	w := running(t, nil)
	if !w.ts.Dispatcher().RequestCloseFor(w.ts.View.ViewID(), ui.AppExitReasonSessionEnd) {
		t.Error("the window was not allowed to close at the end of the desktop's session")
	}
	if w.hidden() {
		t.Error("the window was hidden")
	}
}

func TestTheTrayFollowsTheRunState(t *testing.T) {
	tests := []struct {
		name     string
		state    string
		wantLine string
		// wantDisconnect says whether the menu has Disconnect.
		wantDisconnect bool
	}{
		{"connected", "connected", "firefox through Work, connected", true},
		{"connecting again", "reconnecting", "firefox through Work, connecting again…", true},
		{"login refused", "refused", "firefox through Work, login refused", true},
		{"disconnected", "disconnected", "firefox through Work, disconnected", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := running(t, func(f *apptest.Fake) { f.Run.State = tt.state })
			w.wait("the tray icon", w.fd.TrayRegistered)
			want := []string{"Show Tube", tt.wantLine}
			if tt.wantDisconnect {
				want = append(want, "Disconnect")
			}
			want = append(want, "Stop firefox and quit")
			w.wait("the menu", func() bool { return reflect.DeepEqual(w.fd.TrayMenu(), want) })
			if got := w.fd.TrayProperty("Title"); got != "Tube" {
				t.Errorf("the title of the icon is %v", got)
			}
			if got := fmt.Sprint(w.fd.TrayProperty("ToolTip")); !strings.Contains(got, "Tube: "+tt.wantLine) {
				t.Errorf("the tooltip is %s, want it to say %q", got, "Tube: "+tt.wantLine)
			}
			// Only the line of the state cannot be clicked.
			for i, it := range w.shell().trayItems() {
				if (it.do == nil) != (i == 1) {
					t.Errorf("the line %q: clickable %v", it.label, it.do != nil)
				}
			}
			// The icon is Tube's logo, in the sizes of a panel.
			icon := w.ts.Widget(key(keyTray)).(*desktop.SystemTray).Icon()
			if len(icon.Images) != 5 {
				t.Errorf("the icon has %d pictures, want 5", len(icon.Images))
			}
		})
	}
}

func TestTheTrayFollowsAChangeOfTheState(t *testing.T) {
	w := running(t, nil)
	w.wait("the tray icon", w.fd.TrayRegistered)
	w.setState("reconnecting")
	w.until("the menu", func() bool {
		return reflect.DeepEqual(w.fd.TrayMenu(), []string{"Show Tube", "firefox through Work, connecting again…", "Disconnect", "Stop firefox and quit"})
	})
}

func TestTheTrayFollowsTheStateWhileTheWindowIsHidden(t *testing.T) {
	// The icon is all that the user sees of a hidden Tube: it says what is true now, not what
	// was true when the window was closed (docs/SPEC.md §20.5).
	w := running(t, nil)
	w.wait("the tray icon", w.fd.TrayRegistered)
	w.hide()
	steps := []struct {
		state          string
		wantLine       string
		wantDisconnect bool
	}{
		{"reconnecting", "firefox through Work, connecting again…", true},
		{"refused", "firefox through Work, login refused", true},
		{"connected", "firefox through Work, connected", true},
		{"disconnected", "firefox through Work, disconnected", false},
		{"connected", "firefox through Work, connected", true},
	}
	for _, step := range steps {
		w.setState(step.state)
		want := []string{"Show Tube", step.wantLine}
		if step.wantDisconnect {
			want = append(want, "Disconnect")
		}
		want = append(want, "Stop firefox and quit")
		w.wait("the tray to say "+step.state, func() bool {
			return reflect.DeepEqual(w.fd.TrayMenu(), want) && strings.Contains(fmt.Sprint(w.fd.TrayProperty("ToolTip")), "Tube: "+step.wantLine)
		})
		if !w.hidden() {
			t.Fatalf("the window came back when the state changed to %s", step.state)
		}
	}
	// The window comes back with what is true now.
	w.fd.ActivateTray()
	w.until("the state on the first line", func() bool { return strings.Contains(headerTexts(w), "connected") })
}

func TestAMinimizedWindowThatTheUserActsInIsBack(t *testing.T) {
	// A desktop that minimizes no window (a tiling one) leaves the window where it was: once
	// the user does something in it, a change of the state is drawn, not notified.
	w := runningWithoutTray(t)
	if w.closeWindow() {
		t.Fatal("the window was allowed to close while the application runs")
	}
	w.wait("the window to be minimized", func() bool { return w.actions(ui.WindowActionMinimize) == 1 })
	if !w.shell().away() {
		t.Fatal("a minimized window does not count as away")
	}
	showTab(w, "Network")
	if w.shell().away() {
		t.Fatal("the window that the user acts in still counts as away")
	}
	w.setState("reconnecting")
	w.until("the state on the first line", func() bool { return strings.Contains(headerTexts(w), "connecting again…") })
	if got := w.bodies(); len(got) != 0 {
		t.Errorf("notifications while the user works in the window: %q", got)
	}
}

func TestTheTrayBringsTheWindowBack(t *testing.T) {
	tests := []struct {
		name  string
		bring func(w *window)
	}{
		{"Show Tube of the menu", func(w *window) { w.fd.ClickTrayMenuItem(trayShow) }},
		{"a click on the icon", func(w *window) { w.fd.ActivateTray() }},
		{"a click on the notification", func(w *window) {
			w.wait("the notification", func() bool { return len(w.fd.Notifications()) == 1 })
			// The window listens for the click a moment after the desktop has the notification.
			w.wait("the click to arrive", func() bool {
				w.fd.InvokeNotificationAction(w.fd.Notifications()[0].ID, "default")
				return !w.hidden()
			})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := running(t, nil)
			w.wait("the tray icon", w.fd.TrayRegistered)
			showTab(w, "Network")
			w.hide()
			tt.bring(w)
			if w.hidden() {
				t.Fatal("the window is still hidden")
			}
			if acts := w.ts.WindowActions(); len(acts) == 0 || acts[len(acts)-1].Kind != ui.WindowActionActivate {
				t.Errorf("the window was not asked to come forward: %v", acts)
			}
			// It comes back as it was.
			w.ts.Pump()
			if w.shell().tab != tabNetwork || !w.ts.Exists(key(keyNetworkUse)) {
				t.Error("the window did not come back on the tab it had")
			}
		})
	}
}

func TestTheMenuOfTheTrayCallsTheApplication(t *testing.T) {
	tests := []struct {
		name     string
		hidden   bool
		item     string
		wantCall string
	}{
		{"Disconnect, with the window shown", false, "Disconnect", "Disconnect()"},
		{"Disconnect, with the window hidden", true, "Disconnect", "Disconnect()"},
		{"Stop, with the window shown", false, "Stop firefox and quit", "Stop()"},
		{"Stop, with the window hidden", true, "Stop firefox and quit", "Stop()"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := running(t, nil)
			w.wait("the tray icon", w.fd.TrayRegistered)
			if tt.hidden {
				w.hide()
			}
			w.fd.ClickTrayMenuItem(tt.item)
			// The menu asks nothing: a hidden window could not.
			w.wait("the call", func() bool { return w.called(tt.wantCall) })
			if w.ts.Exists(key(keyQuestionYes)) {
				t.Error("the menu of the tray asked a question")
			}
			if tt.wantCall != "Stop()" {
				return
			}
			// The window may close now, and the application is not stopped twice.
			if !w.shell().stopping || !w.closeWindow() {
				t.Error("the window cannot close after the stop")
			}
			w.shell().SetState(w.shell().stop)
			w.ts.FlushPosted()
			if n := strings.Count(calls(w), "Stop()"); n != 1 {
				t.Errorf("the application was stopped %d times", n)
			}
		})
	}
}

func TestDisconnectOfTheTrayDoesNothingWithoutNetwork(t *testing.T) {
	// The menu of a hidden window can be older than the state: the item checks again.
	w := running(t, nil)
	w.fake.Change(func(f *apptest.Fake) { f.Run.State = "disconnected" })
	w.shell().disconnectNow()
	w.ts.FlushPosted()
	time.Sleep(20 * time.Millisecond)
	w.ts.FlushPosted()
	if w.called("Disconnect()") {
		t.Error("the application was disconnected twice")
	}
}

func TestNotificationsWhileTheWindowIsAway(t *testing.T) {
	const (
		again     = "firefox has no network: the VPN ended. Tube is connecting again."
		connected = "firefox is connected again through Work."
		refused   = "firefox has no network: the VPN refused the login. Open Tube to log in again."
	)
	tests := []struct {
		name string
		// tray says whether the desktop shows tray icons: the window is hidden, or minimized.
		tray bool
		// first is the notification of the first hide, which a minimized window does not get.
		first []string
	}{
		{"hidden in the tray", true, []string{keepsRunning}},
		{"minimized", false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.Running()
			w := open(t, fake, fake)
			if !tt.tray {
				w.fd.DisableTray()
			}
			// The run starts through the login page: the password is in the memory of the window's
			// commands, and in no text of a notification, of the tray or of the log.
			connectProfile(w, "id-work")
			w.until("the login page", func() bool { return w.shell().page == pageLogin })
			w.ts.Pump()
			w.ts.EnterText(key(keyLoginPassword), secret)
			w.tap(keyLoginConnect)
			w.until("the run screen", func() bool { return w.shell().page == pageRun && w.shell().trayAsked })
			w.ts.PumpAndSettle()

			// While the window is shown, a change of the state is drawn, not notified.
			w.setState("reconnecting")
			w.until("the state on the first line", func() bool { return strings.Contains(headerTexts(w), "connecting again…") })
			w.setState("connected")
			w.until("the state on the first line", func() bool { return strings.Contains(headerTexts(w), "connected") })
			if got := w.bodies(); len(got) != 0 {
				t.Fatalf("notifications while the window is shown: %q", got)
			}

			if w.closeWindow() {
				t.Fatal("the window was allowed to close while the application runs")
			}
			if tt.tray {
				w.wait("the window to hide", w.hidden)
			} else {
				w.wait("the window to be minimized", func() bool { return w.actions(ui.WindowActionMinimize) == 1 })
			}
			want := append([]string(nil), tt.first...)
			for _, step := range []struct{ state, text string }{
				{"reconnecting", again}, {"connected", connected}, {"refused", refused}, {"connected", connected},
			} {
				w.setState(step.state)
				want = append(want, step.text)
				w.wait("the notification of "+step.state, func() bool { return reflect.DeepEqual(w.bodies(), want) })
			}
			// A disconnect is the user's own: it gets no notification.
			w.setState("disconnected")
			w.ts.FlushPosted()
			time.Sleep(20 * time.Millisecond)
			w.ts.FlushPosted()
			if got := w.bodies(); !reflect.DeepEqual(got, want) {
				t.Errorf("the notifications are %q, want %q", got, want)
			}
			for _, n := range w.fd.Notifications() {
				if n.Summary != "Tube" || len(n.Actions) != 1 || n.Actions[0].ID != "default" || n.Actions[0].Label != "Show Tube" {
					t.Errorf("the notification %q is %+v", n.Body, n)
				}
			}
			// Nothing of it has the password.
			said := strings.Join(w.bodies(), "\n") + w.log.String()
			if tt.tray {
				said += strings.Join(w.fd.TrayMenu(), "\n") + fmt.Sprint(w.fd.TrayProperty("ToolTip"))
			}
			if strings.Contains(said, secret) {
				t.Error("the password is in a notification, in the tray or in the log")
			}

			// Back on the screen, nothing is notified any more.
			if tt.tray {
				w.fd.ActivateTray()
			} else {
				w.comesBack()
			}
			w.setState("reconnecting")
			w.until("the state on the first line", func() bool { return strings.Contains(headerTexts(w), "connecting again…") })
			if got := w.bodies(); !reflect.DeepEqual(got, want) {
				t.Errorf("a notification while the window is shown again: %q", got[len(want):])
			}
		})
	}
}

func TestAFailedNotificationIsLoggedOnce(t *testing.T) {
	w := running(t, nil)
	w.wait("the tray icon", w.fd.TrayRegistered)
	// A desktop that shows no notifications.
	w.fd.DisableNotifications()
	// tried says that the window has nothing left to show for the state: it tried, and failed.
	tried := func(state string) func() bool {
		return func() bool {
			s := w.shell()
			return s.run.State == state && !s.notifying && len(s.notes) == 0
		}
	}
	w.hide()
	w.wait("the first notification", func() bool { return tried("connected")() && w.shell().toldHidden })
	w.wait("the log", func() bool { return strings.Contains(w.log.String(), logNotifyFailed) })
	w.setState("reconnecting")
	w.wait("the second notification", tried("reconnecting"))
	w.ts.FlushPosted()
	if got := w.bodies(); len(got) != 0 {
		t.Fatalf("a desktop without notifications showed %q", got)
	}
	lines := strings.Split(strings.TrimSpace(w.log.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("the log has %d lines, want one:\n%s", len(lines), w.log.String())
	}
	// The error of the log is the whole one: it is read back, and its route starts where the
	// notification was asked for.
	var line struct {
		Msg string           `json:"msg"`
		Err errors.ErrorJson `json:"err"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &line); err != nil {
		t.Fatal(err)
	}
	if line.Msg != logNotifyFailed {
		t.Errorf("the line says %q", line.Msg)
	}
	// The error is Glutter's own, as it is.
	wantRoute(t, errors.FromJson(line.Err), "shellState.notify->shellState.notifyNext->", "GoErr->", "ShowNotification->", ".NotificationsUnavailable")
	// The window goes on: it is hidden, and the application was not touched.
	if !w.hidden() || w.called("Stop()") {
		t.Error("a failed notification changed what the window does")
	}
}

func TestStopAsksFirst(t *testing.T) {
	tests := []struct {
		name   string
		answer string
		want   bool
	}{
		{"cancel", keyQuestionCancel, false},
		{"stop", keyQuestionYes, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := running(t, nil)
			w.tap(keyRunStop)
			w.until("the question", func() bool { return w.has(stopQuestion) })
			w.tap(tt.answer)
			w.until("the question to close", func() bool { return !w.has(stopQuestion) })
			stop := func() func() { return w.ts.Widget(key(keyRunStop)).(*m.OutlinedButton).OnPressed() }
			if !tt.want {
				w.ts.Pump(50 * time.Millisecond)
				if w.called("Stop()") || w.shell().stopping || stop() == nil {
					t.Error("the application was stopped after Cancel")
				}
				// Closing still hides the window: the application runs.
				w.hide()
				return
			}
			w.until("the stop", func() bool { return w.called("Stop()") })
			w.until("the message", func() bool { return w.has("Stopping firefox…") })
			if stop() != nil {
				t.Error("Stop can be pressed again while the application is being stopped")
			}
			if !w.closeWindow() || w.hidden() {
				t.Error("the window cannot close after the stop")
			}
			// The window ends when the application has ended.
			if n := w.ts.ExitRequests(); n != 0 {
				t.Fatalf("%d exit requests before the application ended", n)
			}
			w.fake.Change(func(f *apptest.Fake) { f.Run.AppRunning, f.Run.Exit = false, 143 })
			w.fake.Emit()
			w.until("the end", func() bool { return w.ts.ExitRequests() == 1 })
		})
	}
}

func TestTheWindowEndsWithTheApplicationWhereverItIs(t *testing.T) {
	tests := []struct {
		name string
		// where puts the window somewhere before the application ends.
		where func(w *window)
	}{
		{"shown, on the run screen", func(*window) {}},
		{"hidden in the tray", func(w *window) { w.hide() }},
		{"with a question open", func(w *window) {
			w.tap(keyRunStop)
			w.until("the question", func() bool { return w.has(stopQuestion) })
		}},
		{"on the login page of another profile", func(w *window) {
			// The application runs through Home; Work asks for a password.
			w.fake.Change(func(f *apptest.Fake) { f.Run.ProfileID, f.Run.ProfileName = "id-home", "Home" })
			w.fake.Emit()
			w.until("the profile in use", func() bool { return w.shell().run.ProfileID == "id-home" })
			showTab(w, "Network")
			w.tap(keyNetworkRow + "id-work")
			w.tap(keyNetworkUse)
			w.until("the login page", func() bool { return w.shell().page == pageLogin })
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := running(t, nil)
			w.wait("the tray icon", w.fd.TrayRegistered)
			tt.where(w)
			w.fake.Change(func(f *apptest.Fake) { f.Run.AppRunning, f.Run.Exit = false, 3 })
			w.fake.Emit()
			w.wait("the end", func() bool { return w.ts.ExitRequests() == 1 })
			if got := w.shell().result; got != (Result{Started: true, Ended: true}) {
				t.Errorf("the result is %+v", got)
			}
			if !w.closeWindow() {
				t.Error("the window cannot close after the application ended")
			}
			// The end is asked for once, whatever comes after.
			w.fake.Emit()
			w.ts.FlushPosted()
			if n := w.ts.ExitRequests(); n != 1 {
				t.Errorf("%d exit requests", n)
			}
		})
	}
}

func TestTheTrayIconGoesWhenTheApplicationEnded(t *testing.T) {
	w := running(t, nil)
	w.wait("the tray icon", w.fd.TrayRegistered)
	if !w.ts.Exists(key(keyTray)) {
		t.Fatal("the tray icon is not in the tree while the application runs")
	}
	w.fake.Change(func(f *apptest.Fake) { f.Run.AppRunning = false })
	w.fake.Emit()
	w.until("the end", func() bool { return w.ts.ExitRequests() == 1 })
	w.ts.Pump()
	if w.ts.Exists(key(keyTray)) {
		t.Error("the tray icon stays after the application ended")
	}
}

func TestTrayIconOf(t *testing.T) {
	wide := &bytes.Buffer{}
	if err := png.Encode(wide, image.NewNRGBA(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		data      []byte
		wantRoute string
		wantSizes []int
	}{
		{"the logo that is built in", assets.TrayIcon(), "", []int{16, 22, 24, 32, 48}},
		{"not an image", []byte("not a PNG"), "trayIconOf.TrayIconDecodeFailed", nil},
		{"nothing", nil, "trayIconOf.TrayIconDecodeFailed", nil},
		// Glutter's own error, as it is.
		{"an image that is not square", wide.Bytes(), "trayIconOf->TrayIconFromRGBA.TrayIconInvalid", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			icon, err := trayIconOf(tt.data)
			if tt.wantRoute != "" {
				wantRoute(t, err, tt.wantRoute)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var sizes []int
			for _, img := range icon.Images {
				sizes = append(sizes, img.Size)
			}
			if !reflect.DeepEqual(sizes, tt.wantSizes) {
				t.Errorf("the pictures have the sizes %v, want %v", sizes, tt.wantSizes)
			}
		})
	}
}

func TestGoldenStopQuestion(t *testing.T) {
	w := running(t, nil)
	w.tap(keyRunStop)
	w.until("the question", func() bool { return w.has(stopQuestion) })
	w.ts.PumpAndSettle()
	w.ts.MatchesGolden("run-stop-question")
	w.proof("9.6-stop")
}

// The pictures of the tests of the launcher's icon: nothing here is a real application's.
const (
	redSquareSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="48" height="48" viewBox="0 0 48 48"><rect width="48" height="48" fill="#ff0000"/></svg>`
	blueWideSVG  = `<svg xmlns="http://www.w3.org/2000/svg" width="96" height="48" viewBox="0 0 96 48"><rect width="96" height="48" fill="#0000ff"/></svg>`
	noSizeSVG    = `<svg xmlns="http://www.w3.org/2000/svg" width="0" height="0"><rect width="10" height="10" fill="#ff0000"/></svg>`
)

// pixel is the color of a pixel of the largest picture of a tray icon.
func pixel(icon ui.WindowIcon, x, y int) [4]byte {
	img := icon.Images[len(icon.Images)-1]
	i := (y*img.Size + x) * 4
	return [4]byte(img.RGBA[i : i+4])
}

func TestTrayIconOfSVG(t *testing.T) {
	tests := []struct {
		name      string
		data      string
		wantRoute string
		// wantMiddle and wantCorner are the colors of the middle and of the corner above on the
		// left of the largest picture.
		wantMiddle, wantCorner [4]byte
	}{
		{"a square picture fills the icon", redSquareSVG, "", [4]byte{255, 0, 0, 255}, [4]byte{255, 0, 0, 255}},
		{"a wide picture is in the middle, its proportions kept", blueWideSVG, "", [4]byte{0, 0, 255, 255}, [4]byte{}},
		{"a picture without a size", noSizeSVG, "trayIconOfSVG.TrayIconEmpty", [4]byte{}, [4]byte{}},
		// Glutter's own error, as it is.
		{"not a picture", "not an SVG", "trayIconOfSVG->Parse", [4]byte{}, [4]byte{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			icon, err := trayIconOfSVG([]byte(tt.data))
			if tt.wantRoute != "" {
				wantRoute(t, err, tt.wantRoute)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var sizes []int
			for _, img := range icon.Images {
				sizes = append(sizes, img.Size)
			}
			if !reflect.DeepEqual(sizes, []int{16, 22, 24, 32, 48}) {
				t.Fatalf("the pictures have the sizes %v", sizes)
			}
			if got := pixel(icon, 24, 24); got != tt.wantMiddle {
				t.Errorf("the middle is %v, want %v", got, tt.wantMiddle)
			}
			if got := pixel(icon, 0, 0); got != tt.wantCorner {
				t.Errorf("the corner is %v, want %v", got, tt.wantCorner)
			}
		})
	}
}

func TestTheTrayShowsTheIconOfTheLauncher(t *testing.T) {
	logo, err := trayIconOf(assets.TrayIcon())
	if err != nil {
		t.Fatal(err)
	}
	launcher, err := trayIconOfSVG([]byte(redSquareSVG))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		svg     []byte
		want    ui.WindowIcon
		wantLog bool
	}{
		{"the icon of the launcher", []byte(redSquareSVG), launcher, false},
		{"without a launcher, Tube's logo", nil, logo, false},
		// The application runs all the same, with the logo in the tray.
		{"an icon that cannot be drawn leaves the logo", []byte("not an SVG"), logo, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.Running()
			w := openWith(t, fake, fake, AppOpts{TrayIcon: tt.svg}, nil)
			startRun(w)
			w.wait("the tray icon", w.fd.TrayRegistered)
			tray := func() ui.WindowIcon { return w.ts.Widget(key(keyTray)).(*desktop.SystemTray).Icon() }
			w.until("the icon", func() bool { return reflect.DeepEqual(tray(), tt.want) })
			if tt.wantLog {
				w.until("the log", func() bool { return strings.Contains(w.log.String(), logTrayLauncher) })
				return
			}
			if strings.Contains(w.log.String(), logTrayLauncher) {
				t.Errorf("the log says %q", w.log.String())
			}
		})
	}
}
