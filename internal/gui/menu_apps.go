// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"context"
	"strconv"

	"github.com/rm4n0s/tube/internal/desk"

	m "github.com/rm4n0s/glutter/material"
)

// The keys of the widgets of the Apps tab, for the tests.
const (
	keyMenuSearch  = "menu.search"
	keyMenuRefresh = "menu.refresh"
	keyMenuHidden  = "menu.hidden"
	// keyMenuFilter is followed by the name of the filter.
	keyMenuFilter = "menu.filter."
	// keyMenuApp is followed by the ID of the application.
	keyMenuApp = "menu.app."
)

// What the Apps tab says in the place of its list.
const (
	lookingForApps = "Looking for applications…"
	noApps         = "No applications were found."
	noAppMatches   = "No application matches."
)

// rowExtent is the height of a row of the lists of the menu window.
const rowExtent = 64.0

// filterNames are the filters of the Apps tab, in their order (docs/SPEC.md §21.3).
var filterNames = []struct {
	filter desk.Filter
	key    string
	label  string
}{
	{desk.FilterAll, "all", "All"},
	{desk.FilterMenu, "menu", "Menu applications"},
	{desk.FilterPrograms, "programs", "Programs"},
}

// AppsActions are what the Apps tab calls.
type AppsActions struct {
	// Search is called when the text of the search field changed.
	Search func()
	// Filter chooses a filter; Hidden turns "Show hidden applications" on and off.
	Filter func(f desk.Filter)
	Hidden func(on bool)
	// Refresh looks for the applications again; nil while that runs.
	Refresh func()
	// Select is a click on the row of an application.
	Select func(appID string)
	// IconError is called when the icon of an application could not be read or drawn.
	IconError func(appID string, err error)
}

// AppsTab is the left side of the Apps tab: the search field, Refresh, the filters and the list
// of the applications (docs/SPEC.md §21.6).
type AppsTab struct {
	m.StatelessWidget
	desk desk.Desktop
	// apps are the applications that the search gave; total is how many there are at all.
	apps     []desk.App
	total    int
	scanning bool
	// problem is the error of the last search for the applications, as a line, or "".
	problem  string
	search   *m.TextEditingController
	filter   desk.Filter
	hidden   bool
	selected string
	// revision counts the searches for the applications: the icons are asked again after one.
	revision int
	actions  AppsActions
}

// AppsTabOpts are the optional parameters of NewAppsTab.
type AppsTabOpts struct {
	Key m.Key
	// Total is how many applications there are before the search and the filters.
	Total int
	// Scanning says that the applications are being looked for.
	Scanning bool
	// Problem is the error of the last search for the applications, as a line.
	Problem string
	// Filter and Hidden are the filter and the mark as they are set.
	Filter desk.Filter
	Hidden bool
	// Selected is the ID of the selected application.
	Selected string
	// Revision counts the searches for the applications.
	Revision int
}

// NewAppsTab creates the tab over the desk, which gives the icons, with the applications to
// list and the controller of the search field.
func NewAppsTab(d desk.Desktop, apps []desk.App, search *m.TextEditingController, actions AppsActions, opts ...AppsTabOpts) *AppsTab {
	var o AppsTabOpts
	if len(opts) > 0 {
		o = opts[0]
	}
	return &AppsTab{
		StatelessWidget: m.NewStatelessWidgetBase(m.WidgetOpts{Key: o.Key}),
		desk:            d, apps: apps, total: o.Total, scanning: o.Scanning, problem: o.Problem, search: search,
		filter: o.Filter, hidden: o.Hidden, selected: o.Selected, revision: o.Revision, actions: actions,
	}
}

// Build builds the tab.
func (t *AppsTab) Build(bc m.BuildContext) m.Widget {
	theme, colors := m.ThemeOf(bc), colorsOf(bc)
	decoration := m.NewInputDecoration(m.InputDecorationOpts{
		HintText: m.Some("Search applications"), PrefixIcon: m.NewIcon(m.Icons.Search()),
		IsDense: m.Some(true), Border: m.NewOutlineInputBorder(),
	})
	searchRow := m.NewRow([]m.Widget{
		m.NewExpanded(m.NewTextField(m.TextFieldOpts{
			Key: m.NewValueKey(keyMenuSearch), Controller: t.search, Decoration: &decoration,
			OnChanged: func(string) { t.actions.Search() },
		})),
		m.NewIconButton(t.actions.Refresh, m.NewIcon(m.Icons.Refresh()), m.IconButtonOpts{Key: m.NewValueKey(keyMenuRefresh), Tooltip: "Refresh"}),
	})
	var chips []m.Widget
	for _, f := range filterNames {
		chips = append(chips, m.NewFilterChip(m.NewText(f.label), m.FilterChipOpts{
			Key: m.NewValueKey(keyMenuFilter + f.key), Selected: t.filter == f.filter, ShowCheckmark: m.Some(false),
			OnSelected: func(bool) { t.actions.Filter(f.filter) },
		}))
	}
	children := []m.Widget{
		m.NewPadding(m.NewEdgeInsetsFromLTRB(12, 12, 4, 0), searchRow),
		m.NewPadding(m.NewEdgeInsetsFromLTRB(12, 8, 12, 0), m.NewWrap(chips, m.WrapOpts{Spacing: 6, RunSpacing: 4})),
		m.NewCheckboxListTile(m.Some(t.hidden), func(v m.Opt[bool]) { t.actions.Hidden(v.OrElse(false)) }, m.CheckboxListTileOpts{
			Key:   m.NewValueKey(keyMenuHidden),
			Title: m.NewText("Show hidden applications", m.TextOpts{Style: theme.TextTheme.BodyMedium}),
			Dense: m.Some(true), ControlAffinity: m.ListTileControlAffinityLeading, ContentPadding: m.NewEdgeInsetsSymmetric(0, 4),
		}),
	}
	if t.scanning && t.total > 0 {
		children = append(children, m.NewPadding(m.NewEdgeInsetsFromLTRB(16, 0, 16, 4),
			m.NewText(lookingForApps, m.TextOpts{Style: theme.TextTheme.BodyMedium.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Dim)})})))
	}
	if t.problem != "" {
		children = append(children, m.NewPadding(m.NewEdgeInsetsFromLTRB(16, 0, 16, 8), NewNotice(t.problem, true)))
	}
	children = append(children, m.NewDivider(m.DividerOpts{Height: m.Some(1.0)}), m.NewExpanded(t.body(bc)))
	return m.NewColumn(children, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
}

// body is the list, or what the tab says in its place.
func (t *AppsTab) body(bc m.BuildContext) m.Widget {
	switch {
	case len(t.apps) > 0:
		apps := t.apps
		return m.NewListViewBuilder(func(_ m.BuildContext, i int) m.Widget {
			if i >= len(apps) {
				return nil
			}
			a := apps[i]
			return NewAppRow(t.desk, a, a.ID == t.selected, func() { t.actions.Select(a.ID) }, AppRowOpts{
				Key: m.NewValueKey(keyMenuApp + a.ID), Revision: t.revision,
				IconError: func(err error) {
					if t.actions.IconError != nil {
						t.actions.IconError(a.ID, err)
					}
				},
			})
		}, m.ListViewOpts{ItemCount: m.Some(len(apps)), ItemExtent: m.Some(rowExtent)})
	case t.scanning && t.total == 0:
		return centered(bc, lookingForApps)
	case t.total == 0:
		return centered(bc, noApps)
	}
	return centered(bc, noAppMatches)
}

// centered is a short text in the middle of a side of the menu window.
func centered(bc m.BuildContext, text string) m.Widget {
	return m.NewCenter(m.NewPadding(m.NewEdgeInsetsAll(24), m.NewText(text, m.TextOpts{
		TextAlign: m.TextAlignCenter,
		Style:     m.ThemeOf(bc).TextTheme.BodyLarge.CopyWith(m.TextStyleCopy{Color: m.Some(colorsOf(bc).Dim)}),
	})))
}

// AppRowOpts are the optional parameters of NewAppRow.
type AppRowOpts struct {
	Key m.Key
	// Revision counts the searches for the applications: the icon is asked again after one.
	Revision int
	// IconError is called when the icon could not be read or drawn.
	IconError func(err error)
}

// AppRow is the row of one application: its icon (a terminal for a program of PATH), its name,
// its program, and "in the menu" when it has a launcher (docs/SPEC.md §21.6).
type AppRow struct {
	m.StatelessWidget
	desk     desk.Desktop
	app      desk.App
	selected bool
	onTap    func()
	o        AppRowOpts
}

// NewAppRow creates the row of an application.
func NewAppRow(d desk.Desktop, a desk.App, selected bool, onTap func(), opts ...AppRowOpts) *AppRow {
	var o AppRowOpts
	if len(opts) > 0 {
		o = opts[0]
	}
	return &AppRow{StatelessWidget: m.NewStatelessWidgetBase(m.WidgetOpts{Key: o.Key}), desk: d, app: a, selected: selected, onTap: onTap, o: o}
}

// signOf is the plain sign of an application: a terminal for a program of PATH.
func signOf(a desk.App) m.IconData {
	if a.Kind == desk.KindProgram {
		return m.Icons.Terminal()
	}
	return m.Icons.Apps()
}

// Build builds the row.
func (r *AppRow) Build(bc m.BuildContext) m.Widget {
	theme, colors := m.ThemeOf(bc), colorsOf(bc)
	a, d := r.app, r.desk
	one := func(text string, style *m.TextStyle) m.Widget {
		return m.NewText(text, m.TextOpts{Style: style, Overflow: m.TextOverflowEllipsis, MaxLines: m.Some(1)})
	}
	small := theme.TextTheme.BodyMedium
	leading := plainSign(signOf(a), iconSize)
	if a.Kind == desk.KindMenu {
		leading = NewAppIcon(func(ctx context.Context) (desk.Icon, error) { return d.Icon(ctx, a.ID) },
			a.ID+"#"+strconv.Itoa(r.o.Revision), signOf(a), AppIconOpts{OnError: r.o.IconError})
	}
	var trailing m.Widget
	switch {
	case len(a.Launchers) > 0:
		trailing = m.NewRow([]m.Widget{
			m.NewIcon(m.Icons.CheckCircle(), m.IconOpts{Color: m.Some(colors.Good), Size: m.Some(16.0)}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(4.0)}),
			one("in the menu", small.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Good)})),
		}, m.RowOpts{MainAxisSize: m.MainAxisSizeMin})
	case a.Unsupported != "":
		trailing = one("not supported", small.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Dim)}))
	}
	return m.NewListTile(m.ListTileOpts{
		Leading:  leading,
		Title:    one(a.Name, nil),
		Subtitle: one(runs(a.ProgramName, a.Flatpak), small.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Dim)})),
		Trailing: trailing,
		Selected: r.selected, SelectedTileColor: m.Some(theme.ColorScheme.SecondaryContainer()),
		OnTap: r.onTap,
	})
}
