// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"context"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
)

// keyErrorClose is the key of the Close button of the error window, for the tests.
const keyErrorClose = "error.close"

// RunError shows an error in a small window of its own, until the user closes it or ctx ends: a
// program that the menu of the desktop started has no terminal to say why it did not start
// (docs/SPEC.md §20.1). The sentence is the one of app.Explain. It must be called on the main
// goroutine; the errors of Glutter are returned as they are.
func RunError(ctx context.Context, sentence string, opts Options) error {
	return m.RunAppContext(ctx, NewErrorApp(sentence), runOpts(opts, m.WindowConfig{
		Title: title, Size: m.Size{Width: 560, Height: 240}, MinSize: m.Size{Width: 360, Height: 200},
	}))
}

// ErrorApp is the root widget of the error window: what went wrong, and Close.
type ErrorApp struct {
	m.StatelessWidget
	sentence string
}

// NewErrorApp creates the root widget of the error window.
func NewErrorApp(sentence string, opts ...m.WidgetOpts) *ErrorApp {
	return &ErrorApp{StatelessWidget: m.NewStatelessWidgetBase(opts...), sentence: sentence}
}

// Build builds the Material app around the error.
func (a *ErrorApp) Build(m.BuildContext) m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      title,
		Theme:                      themeOf(ui.BrightnessLight),
		DarkTheme:                  themeOf(ui.BrightnessDark),
		DebugShowCheckedModeBanner: m.Some(false),
		Home: m.NewBuilder(func(bc m.BuildContext) m.Widget {
			theme, colors := m.ThemeOf(bc), colorsOf(bc)
			return m.NewScaffold(m.ScaffoldOpts{Body: m.NewPadding(m.NewEdgeInsetsAll(24), m.NewColumn([]m.Widget{
				m.NewRow([]m.Widget{
					m.NewIcon(m.Icons.ErrorOutline(), m.IconOpts{Color: m.Some(colors.Bad), Size: m.Some(28.0)}),
					m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
					m.NewText("Tube could not start", m.TextOpts{Style: theme.TextTheme.TitleLarge}),
				}),
				m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(16.0)}),
				m.NewExpanded(m.NewSingleChildScrollView(m.NewText("Error: "+a.sentence, m.TextOpts{Style: theme.TextTheme.BodyLarge}))),
				m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(16.0)}),
				m.NewAlign(m.NewFilledButton(func() { m.WidgetsBindingOf(bc).ExitApplication(ui.AppExitTypeRequired) }, m.NewText("Close"),
					m.FilledButtonOpts{Key: m.NewValueKey(keyErrorClose)}), m.AlignOpts{Alignment: m.AlignmentCenterRight}),
			}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch}))})
		}),
	})
}
