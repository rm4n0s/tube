// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/widgets"
	"github.com/rm4n0s/tube/internal/app/apptest"
)

// secret is the password of the tests: it must be in no text of the window.
const secret = "hunter2-correct-horse"

// connectProfile selects the profile and presses Connect.
func connectProfile(w *window, id string) {
	w.t.Helper()
	w.tap(keyProfileRow + id)
	w.tap(keyProfilesConnect)
}

// calls are the calls of the application so far, joined.
func calls(w *window) string { return strings.Join(w.fake.Calls(), "; ") }

func TestAProfileWithoutAPasswordConnectsAndStarts(t *testing.T) {
	tests := []struct {
		name string
		// how asks for the connect.
		how func(w *window)
	}{
		{"the Connect button", func(w *window) { connectProfile(w, "id-home") }},
		{"a double click", func(w *window) {
			w.tap(keyProfileRow + "id-home")
			w.clock.Advance(200 * time.Millisecond)
			w.tap(keyProfileRow + "id-home")
		}},
		{"Connect on the profile's page", func(w *window) {
			openDetails(w, "id-home")
			w.tap(keyProfileConnect)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := sample(t)
			tt.how(w)
			w.until("the run screen", func() bool { return w.shell().page == pageRun })
			if got, want := calls(w), "Connect(id-home, nil, keep nothing); Start()"; got != want {
				t.Errorf("the application was called with %q, want %q", got, want)
			}
			if !w.shell().result.Started {
				t.Error("the result does not say that the application was started")
			}
			w.ts.Pump()
			if !w.hasPart("firefox") {
				t.Error("the run screen does not name the application")
			}
		})
	}
}

func TestAProfileWithARememberedPasswordConnectsWithoutTheLoginPage(t *testing.T) {
	fake := apptest.Sample()
	fake.Snap.Profiles[2].HasPassword = true
	w := open(t, fake, fake)
	connectProfile(w, "id-work")
	w.until("the run screen", func() bool { return w.shell().page == pageRun })
	if got, want := calls(w), "Connect(id-work, nil, keep nothing); Start()"; got != want {
		t.Errorf("the application was called with %q, want %q", got, want)
	}
}

func TestTheLoginPage(t *testing.T) {
	tests := []struct {
		name string
		// marks are the marks to click before Connect: both are on at first.
		marks    []string
		wantCall string
	}{
		{"both remembered", nil, "Connect(id-work, ada, ***, keep the password)"},
		{"the password not remembered: a remembered one is forgotten", []string{keyLoginKeep}, "Connect(id-work, ada, ***, keep the user name, forget the password)"},
		{"nothing remembered", []string{keyLoginKeep, keyLoginRemember}, "Connect(id-work, ada, ***, forget the password)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := sample(t)
			connectProfile(w, "id-work")
			w.until("the login page", func() bool { return w.shell().page == pageLogin })
			w.ts.Pump()
			// The user name is the remembered one.
			if got := w.ts.Widget(key(keyLoginUser)).(*m.TextField).Controller().Text(); got != "ada" {
				t.Errorf("the user name is %q, want the remembered one", got)
			}
			if len(w.fake.Calls()) != 0 {
				t.Fatalf("the application was called before the login: %v", w.fake.Calls())
			}
			w.ts.EnterText(key(keyLoginPassword), secret)
			for _, mark := range tt.marks {
				w.tap(mark)
			}
			w.tap(keyLoginConnect)
			w.until("the run screen", func() bool { return w.shell().page == pageRun })
			if got, want := calls(w), tt.wantCall+"; Start()"; got != want {
				t.Errorf("the application was called with %q, want %q", got, want)
			}
		})
	}
}

// texts are the texts of every Text widget of the window.
func texts(w *window) []string {
	var out []string
	for _, e := range gluttertest.ByType[*widgets.Text]().Find(w.ts) {
		if text, ok := e.Widget().(*widgets.Text); ok {
			out = append(out, text.Data().OrElse(""))
		}
	}
	return out
}

func TestThePasswordIsNeverDrawn(t *testing.T) {
	fake := apptest.Sample()
	fake.Block = map[string]chan struct{}{"Connect": make(chan struct{})}
	w := open(t, fake, fake)
	connectProfile(w, "id-work")
	w.until("the login page", func() bool { return w.shell().page == pageLogin })
	w.ts.Pump()
	w.ts.EnterText(key(keyLoginPassword), secret)
	w.ts.Pump()
	if !w.ts.Widget(key(keyLoginPassword)).(*m.TextField).ObscureText() {
		t.Fatal("the password field shows its characters")
	}
	check := func(when string) {
		t.Helper()
		for _, text := range texts(w) {
			if strings.Contains(text, secret) {
				t.Errorf("%s: a text of the window has the password: %q", when, text)
			}
		}
	}
	check("on the login page")
	w.tap(keyLoginConnect)
	w.until("the connecting page", func() bool { return w.shell().page == pageConnecting })
	w.ts.Pump()
	check("while connecting")
	// The page is gone, and its field with it: nothing of the shell holds the password.
	if w.ts.Exists(key(keyLoginPassword)) {
		t.Error("the password field is still there while connecting")
	}
	close(fake.Block["Connect"])
	w.until("the run screen", func() bool { return w.shell().page == pageRun })
	w.ts.Pump()
	check("on the run screen")
}

func TestALoginNeedsBoth(t *testing.T) {
	w := sample(t)
	connectProfile(w, "id-work")
	w.until("the login page", func() bool { return w.shell().page == pageLogin })
	w.ts.Pump()
	w.tap(keyLoginConnect)
	if !w.has(needBoth) {
		t.Errorf("the page does not say %q", needBoth)
	}
	if len(w.fake.Calls()) != 0 {
		t.Errorf("the application was called: %v", w.fake.Calls())
	}
	w.tap(keyLoginCancel)
	if w.shell().page != pageProfiles {
		t.Error("Cancel did not go back to the profiles")
	}
}

func TestARefusedLoginComesBackWithTheUserName(t *testing.T) {
	fake := apptest.Sample()
	fake.Fail = map[string]error{"Connect": &errors.Error{Tag: "AuthFailed", Message: "the server refused the login"}}
	w := open(t, fake, fake)
	connectProfile(w, "id-work")
	w.until("the login page", func() bool { return w.shell().page == pageLogin })
	w.ts.Pump()
	w.ts.EnterText(key(keyLoginUser), "grace")
	w.ts.EnterText(key(keyLoginPassword), secret)
	w.tap(keyLoginConnect)
	w.until("the error", func() bool { return w.shell().err != nil && w.shell().page == pageLogin })
	w.ts.Pump()
	if !w.hasPart("Error:") {
		t.Error("the refusal is not shown")
	}
	if got := w.ts.Widget(key(keyLoginUser)).(*m.TextField).Controller().Text(); got != "grace" {
		t.Errorf("the user name is %q after the refusal, want the one that was typed", got)
	}
	if got := w.ts.Widget(key(keyLoginPassword)).(*m.TextField).Controller().Text(); got != "" {
		t.Error("the password field is not empty after the refusal")
	}
}

func TestARefusedRememberedPasswordOpensTheLoginPage(t *testing.T) {
	fake := apptest.Sample()
	fake.Snap.Profiles[2].HasPassword = true
	fake.Fail = map[string]error{"Connect": &errors.Error{Tag: "AuthFailed", Message: "the server refused the login"}}
	w := open(t, fake, fake)
	connectProfile(w, "id-work")
	w.until("the login page", func() bool { return w.shell().page == pageLogin })
	w.ts.Pump()
	if !w.hasPart("Error:") {
		t.Error("the refusal is not shown")
	}
}

func TestAConnectThatFails(t *testing.T) {
	fake := apptest.Sample()
	fake.Fail = map[string]error{"Connect": &errors.Error{Tag: "TestNoAnswer", Message: "the server does not answer"}}
	w := open(t, fake, fake)
	connectProfile(w, "id-home")
	w.until("the error", func() bool { return w.shell().err != nil })
	w.ts.Pump()
	if w.shell().page != pageProfiles {
		t.Errorf("the page is %v after a failed connect, want the profiles", w.shell().page)
	}
	if !w.has("Error: the server does not answer (TestNoAnswer)") {
		t.Error("the error is not shown")
	}
	if w.called("Start()") {
		t.Error("the application was started after a failed connect")
	}
}

func TestAStartThatFails(t *testing.T) {
	fake := apptest.Sample()
	fake.Fail = map[string]error{"Start": &errors.Error{Tag: "TestNoNamespace", Message: "the namespace cannot be made"}}
	w := open(t, fake, fake)
	connectProfile(w, "id-home")
	w.until("the error", func() bool { return w.shell().err != nil })
	w.ts.Pump()
	if w.shell().page != pageProfiles || w.shell().result.Started {
		t.Errorf("the page is %v and started is %v after a failed start", w.shell().page, w.shell().result.Started)
	}
	if !w.has("Error: the namespace cannot be made (TestNoNamespace)") {
		t.Error("the error is not shown")
	}
}

func TestCancelOnTheConnectingPage(t *testing.T) {
	tests := []struct {
		name     string
		id       string
		login    bool
		wantPage page
	}{
		{"from the profiles", "id-home", false, pageProfiles},
		{"from the login page", "id-work", true, pageLogin},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.Sample()
			fake.Block = map[string]chan struct{}{"Connect": make(chan struct{})}
			w := open(t, fake, fake)
			connectProfile(w, tt.id)
			if tt.login {
				w.until("the login page", func() bool { return w.shell().page == pageLogin })
				w.ts.Pump()
				w.ts.EnterText(key(keyLoginPassword), secret)
				w.tap(keyLoginConnect)
			}
			w.until("the connecting page", func() bool { return w.shell().page == pageConnecting })
			w.ts.Pump()
			if !w.hasPart("Connecting to") {
				t.Error("the page does not say that it connects")
			}
			// The seconds follow the clock.
			w.clock.Advance(3 * time.Second)
			w.until("the seconds", func() bool { return w.has("3 s") })
			w.tap(keyConnectingCancel)
			// The context of the connect is cancelled: the fake's connect returns.
			w.until("the page before", func() bool { return w.shell().page == tt.wantPage })
			w.ts.Pump()
			if !w.has(cancelled) {
				t.Errorf("the message line does not say %q", cancelled)
			}
			if w.called("Start()") {
				t.Error("the application was started after Cancel")
			}
		})
	}
}

func TestTheWindowEndsWhenTheApplicationHasEnded(t *testing.T) {
	w := sample(t)
	connectProfile(w, "id-home")
	w.until("the run screen", func() bool { return w.shell().page == pageRun })
	if n := w.ts.ExitRequests(); n != 0 {
		t.Fatalf("%d exit requests while the application runs", n)
	}
	w.fake.Change(func(f *apptest.Fake) { f.Run.AppRunning, f.Run.Exit = false, 3 })
	w.fake.Emit()
	w.until("the exit", func() bool { return w.ts.ExitRequests() == 1 })
	if res := w.shell().result; !res.Started || !res.Ended {
		t.Errorf("the result is %+v, want started and ended", res)
	}
}

func TestGoldenLogin(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(w *window)
	}{
		{"login", func(w *window) { w.ts.EnterText(key(keyLoginPassword), secret) }},
		{"login-error", func(w *window) {
			w.fake.Change(func(f *apptest.Fake) {
				f.Fail = map[string]error{"Connect": &errors.Error{Tag: "AuthFailed", Message: "the server refused the login"}}
			})
			w.ts.EnterText(key(keyLoginPassword), secret)
			w.tap(keyLoginConnect)
			w.until("the error", func() bool { return w.shell().err != nil && w.shell().page == pageLogin })
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := sample(t)
			connectProfile(w, "id-work")
			w.until("the login page", func() bool { return w.shell().page == pageLogin })
			w.ts.Pump()
			tt.prepare(w)
			w.ts.PumpAndSettle()
			w.ts.MatchesGolden(tt.name)
			if tt.name == "login" {
				w.proof("9.4-login")
			}
		})
	}
}

// TestTheConnectingPage has no golden image: the circle of the page turns, and where it stands
// depends on how many frames the test needed. The proof shows the page.
func TestTheConnectingPage(t *testing.T) {
	fake := apptest.Sample()
	fake.Block = map[string]chan struct{}{"Connect": make(chan struct{})}
	w := open(t, fake, fake)
	connectProfile(w, "id-home")
	w.until("the connecting page", func() bool { return w.shell().page == pageConnecting })
	w.clock.Advance(4 * time.Second)
	w.until("the seconds", func() bool { return w.has("4 s") })
	if !w.has("Connecting to Home…") || !w.ts.Exists(gluttertest.ByType[*m.CircularProgressIndicator]()) {
		t.Error("the page does not show that it connects to Home")
	}
	w.proof("9.4-connecting")
	close(fake.Block["Connect"])
	w.until("the run screen", func() bool { return w.shell().page == pageRun })
}
