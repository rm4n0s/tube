// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"github.com/rm4n0s/tube/internal/app"

	m "github.com/rm4n0s/glutter/material"
)

// The keys of the widgets of the Network tab, for the tests.
const (
	keyNetworkUse        = "network.use"
	keyNetworkDisconnect = "network.disconnect"
	keyNetworkCancel     = "network.cancel"
	// keyNetworkRow is followed by the ID of the profile.
	keyNetworkRow = "network.row."
)

// NetworkActions are what the Network tab calls.
type NetworkActions struct {
	// Tap is a click on the row of a profile.
	Tap func(id string)
	// Use gives the application the selected profile.
	Use func()
	// Disconnect takes the network away, after a question.
	Disconnect func()
	// Cancel cancels the switch that runs.
	Cancel func()
}

// NetworkTab says what network the application has now, lists the profiles with the one in use
// marked, switches to another one and disconnects (docs/SPEC.md §13.10, §20.4).
type NetworkTab struct {
	m.StatelessWidget
	run      app.RunState
	snap     app.Snapshot
	selected string
	// switching is the name of the profile that is being connected, or ""; seconds is for how
	// long.
	switching string
	seconds   int
	actions   NetworkActions
}

// NewNetworkTab creates the tab; switching is the name of the profile that a switch connects,
// or "".
func NewNetworkTab(run app.RunState, snap app.Snapshot, selected, switching string, seconds int, actions NetworkActions, opts ...m.WidgetOpts) *NetworkTab {
	return &NetworkTab{
		StatelessWidget: m.NewStatelessWidgetBase(opts...), run: run, snap: snap, selected: selected,
		switching: switching, seconds: seconds, actions: actions,
	}
}

// networkLine says what the application has now, and the color of it.
func networkLine(st app.RunState, colors Colors) (string, m.Color) {
	switch {
	case ended(st):
		return st.AppName + " has ended.", colors.Attention
	case st.State == "connected":
		return st.AppName + " uses " + st.ProfileName + ".", colors.Good
	case st.State == "reconnecting":
		return st.AppName + " has no network: connecting again to " + st.ProfileName + "…", colors.Attention
	case st.State == "refused":
		return st.AppName + " has no network: the server refused the login.", colors.Bad
	}
	return st.AppName + " has no network: disconnected.", colors.Bad
}

// inUse says whether the profile is the one the application uses, or is connecting again to.
func inUse(st app.RunState, id string) bool {
	return id == st.ProfileID && !ended(st) && (st.State == "connected" || st.State == "reconnecting")
}

// Build builds the tab.
func (t *NetworkTab) Build(bc m.BuildContext) m.Widget {
	theme, colors := m.ThemeOf(bc), colorsOf(bc)
	st := t.run
	line, lineColor := networkLine(st, colors)
	head := []m.Widget{m.NewExpanded(m.NewText(line, m.TextOpts{Style: theme.TextTheme.TitleMedium.CopyWith(m.TextStyleCopy{Color: m.Some(lineColor)})}))}
	if t.switching != "" {
		line, lineColor = "Connecting to "+t.switching+"… "+itoa(t.seconds)+" s", colors.Attention
		head = []m.Widget{
			m.NewExpanded(m.NewText(line, m.TextOpts{Style: theme.TextTheme.TitleMedium.CopyWith(m.TextStyleCopy{Color: m.Some(lineColor)})})),
			m.NewOutlinedButton(t.actions.Cancel, m.NewText("Cancel"), m.OutlinedButtonOpts{Key: m.NewValueKey(keyNetworkCancel)}),
		}
	}
	profiles := t.snap.Profiles
	list := m.NewListViewBuilder(func(bc m.BuildContext, i int) m.Widget {
		p := profiles[i]
		return t.row(bc, p)
	}, m.ListViewOpts{ItemCount: m.Some(len(profiles))})
	sel, has := app.Profile{}, false
	for _, p := range profiles {
		if p.ID == t.selected {
			sel, has = p, true
		}
	}
	idle := t.switching == "" && !ended(st)
	var use, disconnect func()
	if idle && has && sel.Broken == "" && (sel.ID != st.ProfileID || st.State != "connected") {
		use = t.actions.Use
	}
	if idle && st.State != "disconnected" {
		disconnect = t.actions.Disconnect
	}
	return m.NewColumn([]m.Widget{
		m.NewPadding(m.NewEdgeInsetsFromLTRB(20, 16, 20, 8), m.NewRow(head)),
		m.NewExpanded(list),
		m.NewDivider(m.DividerOpts{Height: m.Some(1.0)}),
		m.NewPadding(m.NewEdgeInsetsFromLTRB(16, 8, 16, 8), m.NewRow([]m.Widget{
			m.NewFilledButton(use, m.NewText("Use"), m.FilledButtonOpts{Key: m.NewValueKey(keyNetworkUse)}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewOutlinedButton(disconnect, m.NewText("Disconnect"), m.OutlinedButtonOpts{Key: m.NewValueKey(keyNetworkDisconnect)}),
		})),
	}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
}

// row is the row of one profile: the one in use has a check mark and the words "in use".
func (t *NetworkTab) row(bc m.BuildContext, p app.Profile) m.Widget {
	theme, colors := m.ThemeOf(bc), colorsOf(bc)
	small := theme.TextTheme.BodyMedium
	one := func(text string, style *m.TextStyle) m.Widget {
		return m.NewText(text, m.TextOpts{Style: style, Overflow: m.TextOverflowEllipsis, MaxLines: m.Some(1)})
	}
	icon, iconColor := m.Icons.VpnKey(), colors.Dim
	subtitle, subtitleColor := server(p), colors.Sent
	var trailing m.Widget
	switch {
	case p.Broken != "":
		icon, iconColor = m.Icons.ErrorOutline(), colors.Bad
		subtitle, subtitleColor = "broken: "+p.Broken, colors.Bad
	case inUse(t.run, p.ID) && t.run.State == "reconnecting":
		icon, iconColor = m.Icons.CheckCircle(), colors.Attention
		trailing = one("connecting again…", small.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Attention)}))
	case inUse(t.run, p.ID):
		icon, iconColor = m.Icons.CheckCircle(), colors.Good
		trailing = one("in use", small.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Good)}))
	case passwordText(p) != "":
		trailing = one(passwordText(p), small.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Attention)}))
	}
	id := p.ID
	return m.NewListTile(m.ListTileOpts{
		Key:      m.NewValueKey(keyNetworkRow + p.ID),
		Leading:  m.NewIcon(icon, m.IconOpts{Color: m.Some(iconColor)}),
		Title:    one(p.Name, nil),
		Subtitle: one(subtitle, small.CopyWith(m.TextStyleCopy{Color: m.Some(subtitleColor)})),
		Trailing: trailing,
		Selected: p.ID == t.selected,
		OnTap:    func() { t.actions.Tap(id) },
	})
}
