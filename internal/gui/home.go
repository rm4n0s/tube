// SPDX-License-Identifier: GPL-2.0-only

package gui

import (
	"context"

	"github.com/rm4n0s/tube/internal/app"

	m "github.com/rm4n0s/glutter/material"
)

// Home is the first page: it says what gtube will do.
//
// TODO(step 9.2): the profiles page takes its place.
type Home struct {
	m.StatefulWidget
	app app.Application
}

// NewHome creates the page over the application.
func NewHome(a app.Application, opts ...m.WidgetOpts) *Home {
	return &Home{StatefulWidget: m.NewStatefulWidgetBase(opts...), app: a}
}

// CreateState creates the state of the page.
func (h *Home) CreateState() m.State { return &homeState{} }

type homeState struct {
	m.StateOf[*Home]
	// target is the application that will run, or empty.
	target []string
}

// InitState asks the application what it will run.
func (s *homeState) InitState() {
	a := s.Widget().app
	s.Go(func(ctx context.Context) {
		snap, err := a.Snapshot(ctx)
		if err != nil {
			return // TODO(step 9.2): the message line shows it
		}
		s.SetState(func() { s.target = snap.Target })
	})
}

// what says what will happen: the first line of the TUI (docs/SPEC.md §13.1).
func what(target []string) string {
	if len(target) == 0 {
		return "Profiles"
	}
	return "Select a VPN for " + target[0]
}

// Build builds the page.
func (s *homeState) Build(bc m.BuildContext) m.Widget {
	return m.NewScaffold(m.ScaffoldOpts{
		AppBar: m.NewAppBar(m.AppBarOpts{Title: m.NewText(title)}),
		Body:   m.NewCenter(m.NewText(what(s.target), m.TextOpts{Style: m.ThemeOf(bc).TextTheme.TitleLarge})),
	})
}
