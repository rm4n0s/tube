// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"strconv"

	m "github.com/rm4n0s/glutter/material"
)

// keyConnectingCancel is the key of the Cancel button of the connecting page, for the tests.
const keyConnectingCancel = "connecting.cancel"

// ConnectingPage shows that a profile is being connected, for how many seconds, and cancels it
// (docs/SPEC.md §13.6, §20.3).
type ConnectingPage struct {
	m.StatelessWidget
	name     string
	seconds  int
	state    connectingState
	onCancel func()
}

// connectingState is what the connecting page says.
type connectingState int

const (
	// stateConnecting is while the connect runs.
	stateConnecting connectingState = iota
	// stateCancelling is after Cancel, until the connect has ended.
	stateCancelling
	// stateStarting is after the connect worked, while the application starts.
	stateStarting
)

// NewConnectingPage creates the page for the profile with that name.
func NewConnectingPage(name string, seconds int, state connectingState, onCancel func(), opts ...m.WidgetOpts) *ConnectingPage {
	return &ConnectingPage{StatelessWidget: m.NewStatelessWidgetBase(opts...), name: name, seconds: seconds, state: state, onCancel: onCancel}
}

// Build builds the page.
func (p *ConnectingPage) Build(bc m.BuildContext) m.Widget {
	theme, colors := m.ThemeOf(bc), colorsOf(bc)
	text, color := "Connecting to "+p.name+"…", colors.Attention
	var cancel func()
	switch p.state {
	case stateCancelling:
		text = "Cancelling…"
	case stateStarting:
		text, color = "Connected to "+p.name+". Starting the application…", colors.Good
	default:
		cancel = p.onCancel
	}
	return m.NewCenter(m.NewColumn([]m.Widget{
		m.NewCircularProgressIndicator(),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(24.0)}),
		m.NewText(text, m.TextOpts{Style: theme.TextTheme.TitleMedium.CopyWith(m.TextStyleCopy{Color: m.Some(color)}), TextAlign: m.TextAlignCenter}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)}),
		m.NewText(strconv.Itoa(p.seconds)+" s", m.TextOpts{Style: theme.TextTheme.BodyMedium.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Dim)})}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(24.0)}),
		m.NewOutlinedButton(cancel, m.NewText("Cancel"), m.OutlinedButtonOpts{Key: m.NewValueKey(keyConnectingCancel)}),
	}, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin}))
}
