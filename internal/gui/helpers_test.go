// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"bytes"
	"context"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/app/apptest"
	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/desk"
	"github.com/rm4n0s/tube/internal/desk/desktest"
	"github.com/rm4n0s/tube/internal/gui/guitest"
)

// window is a window of gtube in a test: the tester, the fake desktop, the fake application
// under it and the clock of the test.
type window struct {
	t     *testing.T
	ts    *gluttertest.Tester
	fd    *gluttertest.FakeDesktop
	fake  *apptest.Fake
	clock *clock.Fake
	// desk is the fake desk of a window without an application, or nil.
	desk *desktest.Fake
	// log is what the windows logged.
	log *bytes.Buffer
}

// open pumps the app over the application and waits for its first snapshot.
func open(t *testing.T, a app.Application, fake *apptest.Fake) *window {
	t.Helper()
	return openOver(t, a, fake, nil, nil)
}

// openOver pumps the app over the application and, when d is not nil, over the desk d, whose
// fake is deskFake, and waits for the first snapshot of the application.
func openOver(t *testing.T, a app.Application, fake *apptest.Fake, d desk.Desktop, deskFake *desktest.Fake) *window {
	t.Helper()
	return openWith(t, a, fake, AppOpts{Desk: d}, deskFake)
}

// openWith pumps the app over the application with the options, whose logger is the window's,
// and waits for the first snapshot of the application. deskFake is the fake of opts.Desk, or nil.
func openWith(t *testing.T, a app.Application, fake *apptest.Fake, opts AppOpts, deskFake *desktest.Fake) *window {
	t.Helper()
	ts, fd := guitest.New(t)
	w := &window{t: t, ts: ts, fd: fd, fake: fake, clock: clock.NewFake(apptest.SampleTime), log: &bytes.Buffer{}, desk: deskFake}
	// The log is written on the UI goroutine, which is the one of the test.
	logger := slog.New(slog.NewJSONHandler(w.log, nil))
	opts.Logger = logger
	w.ts.PumpWidget(NewApp(a, w.clock, opts))
	w.until("the first snapshot", func() bool { return w.shell().loaded || w.shell().err != nil })
	// The buttons that the snapshot turns on change their colors over a moment.
	w.ts.PumpAndSettle()
	return w
}

// sample is a window over the sample of apptest: five profiles, and firefox to run.
func sample(t *testing.T) *window {
	t.Helper()
	fake := apptest.Sample()
	return open(t, fake, fake)
}

// dark makes the desktop of the test ask for the dark colors.
func dark(ts *gluttertest.Tester) {
	ts.SetPlatformConfiguration(func(c *ui.PlatformConfiguration) { c.PlatformBrightness = ui.BrightnessDark })
}

// shell is the state of the shell.
func (w *window) shell() *shellState {
	w.t.Helper()
	return gluttertest.StateOf[*shellState](w.ts, gluttertest.ByType[*Shell]())
}

// until pumps frames until done says so.
func (w *window) until(what string, done func() bool) {
	w.t.Helper()
	guitest.Until(w.t, w.ts, what, done)
}

// key is the finder of the widget with that key.
func key(name string) gluttertest.Finder { return gluttertest.ByKey(m.NewValueKey(name)) }

// tap taps the widget with the key, and pumps a frame.
func (w *window) tap(name string) {
	w.t.Helper()
	w.ts.Tap(key(name))
	w.ts.Pump()
}

// has says whether the window shows the text.
func (w *window) has(text string) bool { return w.ts.Exists(gluttertest.ByText(text)) }

// hasPart says whether a text of the window contains the part.
func (w *window) hasPart(part string) bool { return w.ts.Exists(gluttertest.ByTextContaining(part)) }

// called says whether the application got the call.
func (w *window) called(call string) bool {
	for _, c := range w.fake.Calls() {
		if c == call {
			return true
		}
	}
	return false
}

// proof writes what the window shows as a proof image, when TUBE_PROOF_DIR is set (method W of
// docs/IMPLEMENTATION.md).
func (w *window) proof(name string) {
	w.t.Helper()
	dir := os.Getenv("TUBE_PROOF_DIR")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		w.t.Fatal(err)
	}
	if err := png.Encode(f, w.ts.Screenshot()); err != nil {
		w.t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		w.t.Fatal(err)
	}
}

// failing is the fake application with one command that fails as a command of the App does:
// with an error that is made where the command runs, which is a goroutine of a state.
type failing struct {
	*apptest.Fake
	// on is the name of the command that fails; "" lets every command work.
	on string
}

func (f *failing) Snapshot(ctx context.Context) (app.Snapshot, error) {
	if f.on == "Snapshot" {
		return app.Snapshot{}, errors.New("TestCommandFailed", "the snapshot cannot be read")
	}
	return f.Fake.Snapshot(ctx)
}

func (f *failing) DeleteProfile(ctx context.Context, id string) error {
	if f.on == "DeleteProfile" {
		return errors.New("TestCommandFailed", "the profile cannot be deleted")
	}
	return f.Fake.DeleteProfile(ctx, id)
}

func (f *failing) AddProfile(ctx context.Context, path, name, dns string, withoutScripts bool) (string, error) {
	if f.on == "AddProfile" {
		return "", errors.New("TestCommandFailed", "the profile cannot be added")
	}
	return f.Fake.AddProfile(ctx, path, name, dns, withoutScripts)
}

func (f *failing) RenameProfile(ctx context.Context, id, name string) error {
	if f.on == "RenameProfile" {
		return errors.New("TestCommandFailed", "the profile cannot be renamed")
	}
	return f.Fake.RenameProfile(ctx, id, name)
}

func (f *failing) SetUsername(ctx context.Context, id, username string) error {
	if f.on == "SetUsername" {
		return errors.New("TestCommandFailed", "the user name cannot be set")
	}
	return f.Fake.SetUsername(ctx, id, username)
}

func (f *failing) SetDNS(ctx context.Context, id, text string) error {
	if f.on == "SetDNS" {
		return errors.New("TestCommandFailed", "the DNS servers cannot be set")
	}
	return f.Fake.SetDNS(ctx, id, text)
}

func (f *failing) ForgetPassword(ctx context.Context, id string) error {
	if f.on == "ForgetPassword" {
		return errors.New("TestCommandFailed", "the password cannot be forgotten")
	}
	return f.Fake.ForgetPassword(ctx, id)
}

func (f *failing) Connect(ctx context.Context, id string, creds *app.Credentials, remember app.Remember) error {
	if f.on == "Connect" {
		return errors.New("TestCommandFailed", "the profile cannot be connected")
	}
	return f.Fake.Connect(ctx, id, creds, remember)
}

func (f *failing) Start(ctx context.Context) error {
	if f.on == "Start" {
		return errors.New("TestCommandFailed", "the application cannot be started")
	}
	return f.Fake.Start(ctx)
}

func (f *failing) Input(p []byte) error {
	if f.on == "Input" {
		return errors.New("TestCommandFailed", "nothing can be written to the application")
	}
	return f.Fake.Input(p)
}

func (f *failing) Switch(ctx context.Context, id string, creds *app.Credentials, remember app.Remember) error {
	if f.on == "Switch" {
		return errors.New("TestCommandFailed", "the profile cannot be used")
	}
	return f.Fake.Switch(ctx, id, creds, remember)
}

// wantRoute fails the test unless err is an *errors.Error whose route has every part. (The
// windows import of the core only clock and sanitize, so not its errtest: docs/SPEC.md §4.2.)
func wantRoute(t *testing.T, err error, parts ...string) {
	t.Helper()
	appErr, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T: %v", err, err)
	}
	for _, part := range parts {
		if !appErr.HasRoute(part) {
			t.Errorf("the route %s does not have %s", appErr.Route(), part)
		}
	}
}
