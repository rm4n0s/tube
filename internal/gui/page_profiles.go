// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"strconv"
	"time"

	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/app/units"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/services"
)

// The keys of the widgets of the profiles page, for the tests.
const (
	keyProfilesConnect = "profiles.connect"
	keyProfilesAdd     = "profiles.add"
	keyProfilesDetails = "profiles.details"
	keyProfilesDelete  = "profiles.delete"
	// keyProfileRow is followed by the ID of the profile.
	keyProfileRow = "profiles.row."
)

// noProfiles is what the page says when there is no profile.
const noProfiles = "No profiles yet. Add an .ovpn file."

// ProfilesActions are what the profiles page calls; a nil function has no button.
type ProfilesActions struct {
	// Tap is a click on the row of a profile.
	Tap func(id string)
	// Open is enter on the selected profile, and the Connect button.
	Open func()
	// Move selects the profile before (-1) or after (+1) the selected one.
	Move func(by int)
	// Add opens the add dialog, Details the profile's page, Delete deletes after a question.
	Add, Details, Delete func()
	// Busy says that a command runs: the buttons wait.
	Busy bool
}

// ProfilesPage is the first page: the list of the profiles and what can be done with the
// selected one (docs/SPEC.md §20.3).
type ProfilesPage struct {
	m.StatelessWidget
	snap     app.Snapshot
	loaded   bool
	selected string
	actions  ProfilesActions
}

// NewProfilesPage creates the page from a snapshot; loaded says that the snapshot is one of the
// application, not the empty one of the start.
func NewProfilesPage(snap app.Snapshot, loaded bool, selected string, actions ProfilesActions, opts ...m.WidgetOpts) *ProfilesPage {
	return &ProfilesPage{StatelessWidget: m.NewStatelessWidgetBase(opts...), snap: snap, loaded: loaded, selected: selected, actions: actions}
}

// selectedProfile is the selected profile, when there is one.
func (p *ProfilesPage) selectedProfile() (app.Profile, bool) {
	for _, pr := range p.snap.Profiles {
		if pr.ID == p.selected {
			return pr, true
		}
	}
	return app.Profile{}, false
}

// Build builds the page.
func (p *ProfilesPage) Build(bc m.BuildContext) m.Widget {
	var list m.Widget
	switch {
	case !p.loaded:
		list = m.NewSizedBox(nil)
	case len(p.snap.Profiles) == 0:
		list = m.NewCenter(m.NewText(noProfiles, m.TextOpts{Style: m.ThemeOf(bc).TextTheme.TitleMedium}))
	default:
		profiles := p.snap.Profiles
		list = m.NewListViewBuilder(func(bc m.BuildContext, i int) m.Widget {
			pr := profiles[i]
			return NewProfileRow(pr, pr.ID == p.selected, p.snap.Now, func() { p.actions.Tap(pr.ID) },
				m.WidgetOpts{Key: m.NewValueKey(keyProfileRow + pr.ID)})
		}, m.ListViewOpts{ItemCount: m.Some(len(profiles))})
	}
	page := m.NewColumn([]m.Widget{
		m.NewExpanded(m.NewCard(list, m.CardOpts{Margin: m.NewEdgeInsetsAll(0), ClipBehavior: m.ClipAntiAlias})),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(12.0)}),
		p.buttons(),
	}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
	// Enter opens the selected profile, and the arrows move the selection (docs/SPEC.md §13.2).
	return m.NewCallbackShortcuts([]m.CallbackShortcutEntry{
		{Activator: m.NewSingleActivator(services.LogicalKeyboardKeyEnter), Callback: p.actions.Open},
		{Activator: m.NewSingleActivator(services.LogicalKeyboardKeyArrowDown), Callback: func() { p.actions.Move(1) }},
		{Activator: m.NewSingleActivator(services.LogicalKeyboardKeyArrowUp), Callback: func() { p.actions.Move(-1) }},
	}, m.NewFocus(page, m.FocusOpts{Autofocus: true}))
}

// buttons is the row of the buttons under the list.
func (p *ProfilesPage) buttons() m.Widget {
	sel, has := p.selectedProfile()
	usable := has && sel.Broken == "" && !p.actions.Busy
	// on gives a button its function, or none when it cannot be pressed now.
	on := func(ok bool, fn func()) func() {
		if !ok || fn == nil {
			return nil
		}
		return fn
	}
	gap := m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)})
	var row []m.Widget
	if len(p.snap.Target) > 0 {
		row = append(row, m.NewFilledButtonIcon(on(usable, p.actions.Open), m.NewText("Connect and run "+app.TargetName(p.snap.Target)),
			m.FilledButtonIconOpts{Key: m.NewValueKey(keyProfilesConnect), Icon: m.NewIcon(m.Icons.PlayArrow())}), gap)
	}
	row = append(row,
		m.NewOutlinedButtonIcon(on(!p.actions.Busy, p.actions.Add), m.NewText("Add"),
			m.OutlinedButtonIconOpts{Key: m.NewValueKey(keyProfilesAdd), Icon: m.NewIcon(m.Icons.Add())}), gap,
		m.NewOutlinedButtonIcon(on(usable, p.actions.Details), m.NewText("Details"),
			m.OutlinedButtonIconOpts{Key: m.NewValueKey(keyProfilesDetails), Icon: m.NewIcon(m.Icons.InfoOutline())}), gap,
		m.NewOutlinedButtonIcon(on(has && !p.actions.Busy, p.actions.Delete), m.NewText("Delete"),
			m.OutlinedButtonIconOpts{Key: m.NewValueKey(keyProfilesDelete), Icon: m.NewIcon(m.Icons.Delete())}),
	)
	return m.NewRow(row)
}

// ProfileRow is the row of one profile: its name, its first server and how many more there are,
// whether it asks for a password, and when it was last used; or why it is broken (docs/SPEC.md
// §6.4). The selected row has a check mark besides its color.
type ProfileRow struct {
	m.StatelessWidget
	profile  app.Profile
	selected bool
	now      time.Time
	onTap    func()
}

// NewProfileRow creates the row; now is the time of the snapshot, for "3 days ago".
func NewProfileRow(p app.Profile, selected bool, now time.Time, onTap func(), opts ...m.WidgetOpts) *ProfileRow {
	return &ProfileRow{StatelessWidget: m.NewStatelessWidgetBase(opts...), profile: p, selected: selected, now: now, onTap: onTap}
}

// server is the first server of the profile and how many more there are.
func server(p app.Profile) string {
	if len(p.Remotes) == 0 {
		return ""
	}
	if len(p.Remotes) == 1 {
		return p.Remotes[0]
	}
	return p.Remotes[0] + " +" + strconv.Itoa(len(p.Remotes)-1)
}

// passwordText says whether the profile asks for a password, and whether it is remembered.
func passwordText(p app.Profile) string {
	switch {
	case !p.NeedsPassword:
		return ""
	case p.HasPassword:
		return "password remembered"
	}
	return "asks for a password"
}

// Build builds the row.
func (r *ProfileRow) Build(bc m.BuildContext) m.Widget {
	theme, colors := m.ThemeOf(bc), colorsOf(bc)
	p := r.profile
	icon, iconColor := m.Icons.VpnKey(), colors.Dim
	if r.selected {
		icon, iconColor = m.Icons.CheckCircle(), theme.ColorScheme.Primary()
	}
	one := func(text string, style *m.TextStyle) m.Widget {
		return m.NewText(text, m.TextOpts{Style: style, Overflow: m.TextOverflowEllipsis, MaxLines: m.Some(1)})
	}
	small := theme.TextTheme.BodyMedium
	if p.Broken != "" {
		return m.NewListTile(m.ListTileOpts{
			Leading:  m.NewIcon(m.Icons.ErrorOutline(), m.IconOpts{Color: m.Some(colors.Bad)}),
			Title:    one(p.Name, nil),
			Subtitle: one("broken: "+p.Broken, small.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Bad)})),
			Selected: r.selected,
			OnTap:    r.onTap,
		})
	}
	trailing := []m.Widget{}
	if text := passwordText(p); text != "" {
		trailing = append(trailing, one(text, small.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Attention)})),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(24.0)}))
	}
	trailing = append(trailing, m.NewSizedBox(
		one(units.Ago(r.now, p.LastUsed), small.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Dim)})),
		m.SizedBoxOpts{Width: m.Some(96.0)}))
	return m.NewListTile(m.ListTileOpts{
		Leading:  m.NewIcon(icon, m.IconOpts{Color: m.Some(iconColor)}),
		Title:    one(p.Name, nil),
		Subtitle: one(server(p), small.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Sent)})),
		Trailing: m.NewRow(trailing, m.RowOpts{MainAxisSize: m.MainAxisSizeMin}),
		Selected: r.selected,
		OnTap:    r.onTap,
	})
}
