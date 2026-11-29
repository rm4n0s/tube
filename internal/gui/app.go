// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"log/slog"

	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/desk"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
)

// title is the name of the program in its windows.
const title = "Tube"

// App is the root widget of gtube: a Material app, light or dark as the desktop asks, around the
// pages (docs/SPEC.md §20.2).
type App struct {
	m.StatelessWidget
	app    app.Application
	clock  clock.Clock
	report func(Result)
	logger *slog.Logger
	desk   desk.Desktop
}

// AppOpts are the optional parameters of NewApp.
type AppOpts struct {
	Key m.Key
	// Report is called, on the UI goroutine, each time what the windows did changes.
	Report func(Result)
	// Logger gets what the windows have to log; nil logs nothing.
	Logger *slog.Logger
	// Desk is the desk of the menu window, which gtube shows without an application; nil shows
	// the profiles alone.
	Desk desk.Desktop
}

// NewApp creates the root widget over the application; a nil clock is the system's.
func NewApp(a app.Application, clk clock.Clock, opts ...AppOpts) *App {
	if clk == nil {
		clk = clock.System()
	}
	var o AppOpts
	if len(opts) > 0 {
		o = opts[0]
	}
	return &App{StatelessWidget: m.NewStatelessWidgetBase(m.WidgetOpts{Key: o.Key}), app: a, clock: clk, report: o.Report, logger: o.Logger, desk: o.Desk}
}

// Build builds the Material app.
func (a *App) Build(m.BuildContext) m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      title,
		Theme:                      themeOf(ui.BrightnessLight),
		DarkTheme:                  themeOf(ui.BrightnessDark),
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       NewShell(a.app, a.clock, ShellOpts{Report: a.report, Logger: a.logger, Desk: a.desk}),
	})
}
