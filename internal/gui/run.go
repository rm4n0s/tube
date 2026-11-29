// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"context"
	"io"
	"log/slog"

	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/desk"

	m "github.com/rm4n0s/glutter/material"
)

// AppID is the application ID of gtube's windows: the Wayland app_id and the X11 WM_CLASS, and
// the ID of gtube's own menu entry (docs/SPEC.md §20.1, §21.7).
const AppID = "io.github.rm4n0s.gtube"

// Options say how the windows run; the zero value is the system clock, gtube's application ID
// and no log.
type Options struct {
	Clock clock.Clock
	// Target is the application that will run and its arguments, for the title of the window;
	// empty when gtube only keeps the menu and the profiles.
	Target []string
	// AppID is the application ID of the window; empty is AppID.
	AppID string
	// Logger gets the log of Glutter's engine; nil logs nothing. Nothing of gtube is logged to
	// the terminal (docs/SPEC.md §15).
	Logger *slog.Logger
	// Log gets what the windows themselves have to log (a desktop that refuses a notification):
	// the log of Tube. nil logs nothing.
	Log *slog.Logger
	// Desk is the desk of the menu window: gtube without an application gives one, and the
	// window then shows the applications and the launchers beside the profiles (docs/SPEC.md
	// §21.6).
	Desk desk.Desktop
	// TrayIcon is the icon of the launcher of the application, as an SVG that the desk read and
	// cleaned: the icon of the tray while the application runs (docs/SPEC.md §20.5). nil is
	// Tube's logo.
	TrayIcon []byte
}

// Result says what a run of the windows did.
type Result struct {
	// Started says that the application was started.
	Started bool
	// Ended says that the application ended by itself, and the window closed with it.
	Ended bool
}

// windowTitle is the title of the window: Tube, with the application when there is one.
func windowTitle(target []string) string {
	if len(target) == 0 {
		return title
	}
	return title + ": " + app.TargetName(target)
}

// runOpts are the options that every window of gtube runs with.
func runOpts(opts Options, window m.WindowConfig) m.RunAppOpts {
	id := opts.AppID
	if id == "" {
		id = AppID
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return m.RunAppOpts{
		AppID:  id,
		Logger: logger,
		// gtube has nothing for a gamepad to do, and does not open the devices.
		Gamepads: "off",
		Window:   window,
	}
}

// Run runs the windows until the last one is gone or ctx ends, and returns what they did. It
// must be called on the main goroutine. A cancelled ctx is not an error. The errors of Glutter
// (no display, no renderer) are returned as they are.
func Run(ctx context.Context, a app.Application, opts Options) (Result, error) {
	// The shell reports on the UI goroutine, which is this one: Run reads after it has ended.
	var res Result
	root := NewApp(a, opts.Clock, AppOpts{Report: func(r Result) { res = r }, Logger: opts.Log, Desk: opts.Desk, TrayIcon: opts.TrayIcon})
	err := m.RunAppContext(ctx, root, runOpts(opts, m.WindowConfig{
		Title: windowTitle(opts.Target), Size: m.Size{Width: 1000, Height: 700}, MinSize: m.Size{Width: 560, Height: 420},
	}))
	return res, err
}
