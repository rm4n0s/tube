// SPDX-License-Identifier: GPL-2.0-only

package gui

import (
	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/core/clock"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
)

// title is the name of the program in its windows.
const title = "Tube"

// App is the root widget of gtube: a Material app, light or dark as the desktop asks, around the
// pages (docs/SPEC.md §20.2).
type App struct {
	m.StatelessWidget
	app   app.Application
	clock clock.Clock
}

// NewApp creates the root widget over the application; a nil clock is the system's.
func NewApp(a app.Application, clk clock.Clock, opts ...m.WidgetOpts) *App {
	if clk == nil {
		clk = clock.System()
	}
	return &App{StatelessWidget: m.NewStatelessWidgetBase(opts...), app: a, clock: clk}
}

// Build builds the Material app.
func (a *App) Build(m.BuildContext) m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      title,
		Theme:                      themeOf(ui.BrightnessLight),
		DarkTheme:                  themeOf(ui.BrightnessDark),
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       NewShell(a.app, a.clock),
	})
}
