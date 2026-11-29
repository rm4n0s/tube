// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"context"
	"strconv"

	"github.com/rm4n0s/tube/internal/desk"

	m "github.com/rm4n0s/glutter/material"
)

// keyMenuLauncher is the key of the row of a launcher, followed by the launcher name.
const keyMenuLauncher = "menu.launcher."

// The marks of a launcher, and what the tab says without one (docs/SPEC.md §21.6).
const (
	markAppMissing = "application not found"
	markOtherGtube = "made by another gtube"
	noLaunchers    = "Nothing is in the menu yet. Select an application under Apps and install it."
)

// InstalledTab is the left side of the tab "In the menu": every launcher that gtube made, with
// its marks (docs/SPEC.md §21.6).
type InstalledTab struct {
	m.StatelessWidget
	desk      desk.Desktop
	launchers []desk.Launcher
	selected  string
	onSelect  func(name string)
	o         InstalledTabOpts
}

// InstalledTabOpts are the optional parameters of NewInstalledTab.
type InstalledTabOpts struct {
	Key m.Key
	// Revision counts the changes of the launchers: the icons are asked again after one.
	Revision int
	// IconError is called when the icon of a launcher could not be read or drawn.
	IconError func(name string, err error)
}

// NewInstalledTab creates the tab over the desk, which gives the icons, with the launchers, the
// name of the selected one, and what a click on a row calls.
func NewInstalledTab(d desk.Desktop, launchers []desk.Launcher, selected string, onSelect func(name string), opts ...InstalledTabOpts) *InstalledTab {
	var o InstalledTabOpts
	if len(opts) > 0 {
		o = opts[0]
	}
	return &InstalledTab{
		StatelessWidget: m.NewStatelessWidgetBase(m.WidgetOpts{Key: o.Key}),
		desk:            d, launchers: launchers, selected: selected, onSelect: onSelect, o: o,
	}
}

// Build builds the tab.
func (t *InstalledTab) Build(bc m.BuildContext) m.Widget {
	if len(t.launchers) == 0 {
		return centered(bc, noLaunchers)
	}
	launchers := t.launchers
	return m.NewListViewBuilder(func(_ m.BuildContext, i int) m.Widget {
		if i >= len(launchers) {
			return nil
		}
		l := launchers[i]
		return NewLauncherRow(t.desk, l, l.Name == t.selected, func() { t.onSelect(l.Name) }, LauncherRowOpts{
			Key: m.NewValueKey(keyMenuLauncher + l.Name), Revision: t.o.Revision,
			IconError: func(err error) {
				if t.o.IconError != nil {
					t.o.IconError(l.Name, err)
				}
			},
		})
	}, m.ListViewOpts{ItemCount: m.Some(len(launchers)), ItemExtent: m.Some(rowExtent)})
}

// LauncherRowOpts are the optional parameters of NewLauncherRow.
type LauncherRowOpts struct {
	Key m.Key
	// Revision counts the changes of the launchers: the icon is asked again after one.
	Revision int
	// IconError is called when the icon could not be read or drawn.
	IconError func(err error)
}

// LauncherRow is the row of one launcher: its icon as it is installed, its name in the menu,
// its launcher name, and its marks; a broken one says so (docs/SPEC.md §21.6).
type LauncherRow struct {
	m.StatelessWidget
	desk     desk.Desktop
	launcher desk.Launcher
	selected bool
	onTap    func()
	o        LauncherRowOpts
}

// NewLauncherRow creates the row of a launcher.
func NewLauncherRow(d desk.Desktop, l desk.Launcher, selected bool, onTap func(), opts ...LauncherRowOpts) *LauncherRow {
	var o LauncherRowOpts
	if len(opts) > 0 {
		o = opts[0]
	}
	return &LauncherRow{StatelessWidget: m.NewStatelessWidgetBase(m.WidgetOpts{Key: o.Key}), desk: d, launcher: l, selected: selected, onTap: onTap, o: o}
}

// launcherSign is the plain sign of a launcher: a terminal for one that is only a program.
func launcherSign(l desk.Launcher) m.IconData {
	if l.Broken == "" && !l.InMenu {
		return m.Icons.Terminal()
	}
	return m.Icons.Apps()
}

// marksOf are the marks of a launcher, as the row and the pane say them.
func marksOf(l desk.Launcher) []string {
	var out []string
	if l.AppMissing {
		out = append(out, markAppMissing)
	}
	if l.OtherGtube {
		out = append(out, markOtherGtube)
	}
	return out
}

// Build builds the row.
func (r *LauncherRow) Build(bc m.BuildContext) m.Widget {
	theme, colors := m.ThemeOf(bc), colorsOf(bc)
	l, d := r.launcher, r.desk
	one := func(text string, style *m.TextStyle) m.Widget {
		return m.NewText(text, m.TextOpts{Style: style, Overflow: m.TextOverflowEllipsis, MaxLines: m.Some(1)})
	}
	small := theme.TextTheme.BodyMedium
	if l.Broken != "" {
		return m.NewListTile(m.ListTileOpts{
			Leading:  m.NewSizedBox(m.NewIcon(m.Icons.ErrorOutline(), m.IconOpts{Color: m.Some(colors.Bad)}), m.SizedBoxOpts{Width: m.Some(iconSize)}),
			Title:    one(l.Name, nil),
			Subtitle: one("broken: "+l.Broken, small.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Bad)})),
			Selected: r.selected, SelectedTileColor: m.Some(theme.ColorScheme.SecondaryContainer()),
			OnTap: r.onTap,
		})
	}
	leading := plainSign(launcherSign(l), iconSize)
	if l.InMenu {
		leading = NewAppIcon(func(ctx context.Context) (desk.Icon, error) { return d.InstalledIcon(ctx, l.Name) },
			l.Name+"#"+strconv.Itoa(r.o.Revision), launcherSign(l), AppIconOpts{OnError: r.o.IconError})
	}
	var trailing m.Widget
	if marks := marksOf(l); len(marks) > 0 {
		var lines []m.Widget
		for _, mark := range marks {
			lines = append(lines, one(mark, small.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Attention)})))
		}
		trailing = m.NewColumn(lines, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin, CrossAxisAlignment: m.CrossAxisAlignmentEnd, MainAxisAlignment: m.MainAxisAlignmentCenter})
	}
	return m.NewListTile(m.ListTileOpts{
		Leading:  leading,
		Title:    one(l.MenuName, nil),
		Subtitle: one(l.Name, small.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Dim)})),
		Trailing: trailing,
		Selected: r.selected, SelectedTileColor: m.Some(theme.ColorScheme.SecondaryContainer()),
		OnTap: r.onTap,
	})
}
