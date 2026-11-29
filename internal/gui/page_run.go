// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/app/units"

	m "github.com/rm4n0s/glutter/material"
)

// The keys of the widgets of the run screen, for the tests.
const (
	keyRunHeader = "run.header"
	keyRunStop   = "run.stop"
	// keyRunTab is followed by the name of the tab.
	keyRunTab = "run.tab."
)

// runTab is one of the three tabs of the run screen (docs/SPEC.md §20.4).
type runTab int

const (
	// tabStatus shows the connection and its traffic.
	tabStatus runTab = iota
	// tabOutput shows what the application prints.
	tabOutput
	// tabNetwork switches to another profile, or takes the network away.
	tabNetwork
)

// tabNames are the names of the tabs, in their order.
var tabNames = []string{"Status", "Output", "Network"}

// ended says whether the application of the run state has ended.
func ended(st app.RunState) bool { return st.Started && !st.AppRunning }

// stateWord is the state of the VPN as one word or two, and its color (docs/SPEC.md §20.4).
func stateWord(st app.RunState, colors Colors) (string, m.Color) {
	switch st.State {
	case "connected":
		return "connected " + units.Duration(st.Now.Sub(st.Since)), colors.Good
	case "reconnecting":
		return "connecting again…", colors.Attention
	case "refused":
		return "login refused", colors.Bad
	}
	return "disconnected", colors.Bad
}

// RunActions are what the run screen calls.
type RunActions struct {
	// Tab shows a tab.
	Tab func(tab runTab)
	// Stop stops the application, after a question; nil has no button.
	Stop func()
	// Stopping says that the application is being stopped: the button waits for its end.
	Stopping bool
}

// RunPage is the run screen: a first line that says what runs through which VPN and in which
// state, with the rates, and the three tabs (docs/SPEC.md §20.4). The tab that is shown is given
// to it, already built.
type RunPage struct {
	m.StatelessWidget
	run     app.RunState
	tab     runTab
	body    m.Widget
	actions RunActions
}

// NewRunPage creates the run screen for a run state, with the tab that is shown and its body.
func NewRunPage(run app.RunState, tab runTab, body m.Widget, actions RunActions, opts ...m.WidgetOpts) *RunPage {
	return &RunPage{StatelessWidget: m.NewStatelessWidgetBase(opts...), run: run, tab: tab, body: body, actions: actions}
}

// Build builds the screen.
func (p *RunPage) Build(bc m.BuildContext) m.Widget {
	return m.NewColumn([]m.Widget{
		p.header(bc),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)}),
		p.tabs(),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)}),
		m.NewExpanded(m.NewCard(p.body, m.CardOpts{Margin: m.NewEdgeInsetsAll(0), ClipBehavior: m.ClipAntiAlias})),
	}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
}

// header is the first line: the application, the profile, the state, the rates, and Stop.
func (p *RunPage) header(bc m.BuildContext) m.Widget {
	theme, colors := m.ThemeOf(bc), colorsOf(bc)
	st := p.run
	big := theme.TextTheme.TitleMedium
	one := func(text string, style *m.TextStyle) m.Widget {
		return m.NewText(text, m.TextOpts{Style: style, Overflow: m.TextOverflowEllipsis, MaxLines: m.Some(1)})
	}
	colored := func(c m.Color) *m.TextStyle { return big.CopyWith(m.TextStyleCopy{Color: m.Some(c)}) }
	gap := m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)})
	row := []m.Widget{one(st.AppName, big.CopyWith(m.TextStyleCopy{FontWeight: m.FontWeightW700}))}
	if ended(st) {
		row = append(row, gap, one("ended (status "+itoa(st.Exit)+")", colored(colors.Attention)))
	} else {
		word, color := stateWord(st, colors)
		if st.ProfileName != "" {
			row = append(row, gap, one("through", colored(colors.Dim)), gap, m.NewFlexible(one(st.ProfileName, big)))
		}
		row = append(row, gap, one(word, colored(color)))
		// Down and up are arrows that are icons: they are drawn whatever font the text has.
		arrow := func(icon m.IconData, c m.Color) m.Widget {
			return m.NewIcon(icon, m.IconOpts{Color: m.Some(c), Size: m.Some(18.0)})
		}
		row = append(row,
			gap, arrow(m.Icons.ArrowDownward(), colors.Received), one(units.Rate(st.Down.Rate), colored(colors.Received)),
			gap, arrow(m.Icons.ArrowUpward(), colors.Sent), one(units.Rate(st.Up.Rate), colored(colors.Sent)))
	}
	// The texts take the room that Stop leaves: a long name of a profile is cut, the button
	// stays at the edge.
	line := []m.Widget{m.NewExpanded(m.NewRow(row, m.RowOpts{Key: m.NewValueKey(keyRunHeader)}))}
	if p.actions.Stop != nil {
		var stop func()
		if !ended(st) && !p.actions.Stopping {
			stop = p.actions.Stop
		}
		line = append(line, gap, m.NewOutlinedButtonIcon(stop, m.NewText("Stop"),
			m.OutlinedButtonIconOpts{Key: m.NewValueKey(keyRunStop), Icon: m.NewIcon(m.Icons.Stop())}))
	}
	return m.NewRow(line)
}

// tabs is the row of the three tabs; the one that is shown is filled, and bold.
func (p *RunPage) tabs() m.Widget {
	var row []m.Widget
	for i, name := range tabNames {
		tab := runTab(i)
		show := func() { p.actions.Tab(tab) }
		key := m.NewValueKey(keyRunTab + name)
		if tab == p.tab {
			row = append(row, m.NewFilledButtonTonal(show, m.NewText(name), m.FilledButtonOpts{Key: key}))
		} else {
			row = append(row, m.NewTextButton(show, m.NewText(name), m.TextButtonOpts{Key: key}))
		}
		row = append(row, m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(8.0)}))
	}
	return m.NewRow(row)
}
