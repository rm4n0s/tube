// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"strconv"
	"strings"

	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/app/units"

	m "github.com/rm4n0s/glutter/material"
)

// eventTime is how the time of an event is written.
const eventTime = "15:04:05"

// itoa is a number as text.
func itoa(n int) string { return strconv.Itoa(n) }

// StatusTab shows the connection and its traffic: the application, the VPN, the tunnel's
// addresses, the DNS servers and the MTU, what passed each way, what was dropped, and Tube's
// events (docs/SPEC.md §13.8, §20.4).
type StatusTab struct {
	m.StatelessWidget
	run app.RunState
}

// NewStatusTab creates the tab for a run state.
func NewStatusTab(run app.RunState, opts ...m.WidgetOpts) *StatusTab {
	return &StatusTab{StatelessWidget: m.NewStatelessWidgetBase(opts...), run: run}
}

// vpnLine is the state of the VPN as the Status tab says it.
func vpnLine(st app.RunState) string {
	state := "disconnected"
	switch st.State {
	case "connected":
		state = "connected for " + units.Duration(st.Now.Sub(st.Since))
	case "reconnecting":
		state = "connecting again… (" + units.Duration(st.Now.Sub(st.Since)) + ")"
	case "refused":
		state = "the server refused the login"
	}
	if ended(st) {
		state = "closed when the application ended"
	}
	if st.ProfileName == "" {
		return state
	}
	return st.ProfileName + ", " + state
}

// trafficLine is what passed one way: the bytes, the packets and the rate.
func trafficLine(t app.Traffic) string {
	return units.Bytes(t.Bytes) + "   " + units.Count(t.Packets) + " packets   " + units.Rate(t.Rate)
}

// details are the lines of the tab above the events.
func (t *StatusTab) details(colors Colors) []detail {
	st := t.run
	plain := m.None[m.Color]()
	application, appColor := st.AppName+", running", m.Some(colors.Good)
	if ended(st) {
		application, appColor = st.AppName+", ended with status "+itoa(st.Exit), m.Some(colors.Attention)
	}
	vpnColor := m.Some(colors.Bad)
	switch {
	case ended(st):
		vpnColor = m.Some(colors.Dim)
	case st.State == "connected":
		vpnColor = m.Some(colors.Good)
	case st.State == "reconnecting":
		vpnColor = m.Some(colors.Attention)
	}
	address, dns, mtu := "-", "-", "-"
	if st.State == "connected" && !ended(st) {
		if len(st.Addrs) > 0 {
			address = strings.Join(st.Addrs, ", ")
		}
		if len(st.DNS) > 0 {
			dns = strings.Join(st.DNS, ", ")
		}
		if st.MTU > 0 {
			mtu = itoa(st.MTU)
		}
	}
	dropped, droppedColor := units.Count(st.Dropped)+" packets", plain
	if st.Dropped == 1 {
		dropped = "1 packet"
	}
	if st.Dropped > 0 {
		droppedColor = m.Some(colors.Attention)
	}
	return []detail{
		{"Application", application, appColor},
		{"VPN", vpnLine(st), vpnColor},
		{"Address", address, m.Some(colors.Sent)},
		{"DNS servers", dns, m.Some(colors.Sent)},
		{"MTU", mtu, plain},
		{"Received", trafficLine(st.Down), m.Some(colors.Received)},
		{"Sent", trafficLine(st.Up), m.Some(colors.Sent)},
		{"Dropped", dropped, droppedColor},
	}
}

// detailRow is one line of a list of details: what it is, and its value.
func detailRow(bc m.BuildContext, d detail) m.Widget {
	theme, colors := m.ThemeOf(bc), colorsOf(bc)
	style := theme.TextTheme.BodyLarge
	if color, ok := d.color.Get(); ok {
		style = style.CopyWith(m.TextStyleCopy{Color: m.Some(color)})
	}
	return m.NewPadding(m.NewEdgeInsetsSymmetric(6, 0), m.NewRow([]m.Widget{
		m.NewSizedBox(m.NewText(d.label, m.TextOpts{Style: theme.TextTheme.BodyLarge.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Dim)})}),
			m.SizedBoxOpts{Width: m.Some(160.0)}),
		m.NewExpanded(m.NewText(d.value, m.TextOpts{Style: style})),
	}, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart}))
}

// Build builds the tab.
func (t *StatusTab) Build(bc m.BuildContext) m.Widget {
	theme, colors := m.ThemeOf(bc), colorsOf(bc)
	var rows []m.Widget
	for _, d := range t.details(colors) {
		rows = append(rows, detailRow(bc, d))
	}
	rows = append(rows, m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 16, 0, 6),
		m.NewText("Events", m.TextOpts{Style: theme.TextTheme.TitleSmall.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Dim)})})))
	if len(t.run.Events) == 0 {
		rows = append(rows, m.NewText("none yet", m.TextOpts{Style: theme.TextTheme.BodyMedium.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Dim)})}))
	}
	for _, e := range t.run.Events {
		rows = append(rows, m.NewPadding(m.NewEdgeInsetsSymmetric(3, 0), m.NewRow([]m.Widget{
			m.NewSizedBox(m.NewText(e.Time.Format(eventTime), m.TextOpts{Style: theme.TextTheme.BodyMedium.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Dim)})}),
				m.SizedBoxOpts{Width: m.Some(160.0)}),
			m.NewExpanded(m.NewText(e.Text, m.TextOpts{Style: theme.TextTheme.BodyMedium})),
		}, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart})))
	}
	// The newest event is last: the list starts at its end, so that it is what is seen.
	return m.NewSingleChildScrollView(
		m.NewPadding(m.NewEdgeInsetsAll(20), m.NewColumn(rows, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})),
		m.SingleChildScrollViewOpts{Reverse: len(t.run.Events) > 8})
}
