// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/desk"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/svg"
)

// The keys of the widgets of the menu window, for the tests.
const (
	// keyMenuTab is followed by the name of the tab: apps, installed, profiles.
	keyMenuTab = "menu.tab."
)

// What the menu window says.
const (
	// menuWhat is beside the name of the program, in the bar.
	menuWhat       = "Applications through a VPN"
	selectAnApp    = "Select an application to put it in the menu."
	selectLauncher = "Select a launcher."
	logIconFailed  = "an icon of the menu window cannot be drawn"
)

// maxIconCacheBytes is the most memory that the parsed icons of the lists may hold.
const maxIconCacheBytes = 32 << 20

// menuTab is one of the three tabs of the menu window (docs/SPEC.md §21.6).
type menuTab int

const (
	// tabApps lists the applications of the desktop.
	tabApps menuTab = iota
	// tabInstalled lists the launchers that gtube made.
	tabInstalled
	// tabProfiles keeps the profiles.
	tabProfiles
)

// menuTabKeys are the names of the tabs in their keys, in their order.
var menuTabKeys = []string{"apps", "installed", "profiles"}

// Menu is what gtube shows without an application (docs/SPEC.md §21.6): three tabs. "Apps" lists
// the applications of the desktop and "In the menu" the launchers that gtube made, each with the
// pane of the selected one on its right; "Profiles" is the pages of the profiles, which the
// shell builds. It is the only state that talks to the desk.
type Menu struct {
	m.StatefulWidget
	desk     desk.Desktop
	clock    clock.Clock
	tab      menuTab
	onTab    func(menuTab)
	profiles m.Widget
	logger   *slog.Logger
}

// MenuOpts are the optional parameters of NewMenu.
type MenuOpts struct {
	Key m.Key
	// Logger gets what the menu window has to log: an icon that cannot be drawn. nil logs
	// nothing.
	Logger *slog.Logger
}

// NewMenu creates the menu window over the desk, with the clock of its timers, the tab that is
// shown and what a click on a tab calls, and the page of the Profiles tab.
func NewMenu(d desk.Desktop, clk clock.Clock, tab menuTab, onTab func(menuTab), profiles m.Widget, opts ...MenuOpts) *Menu {
	var o MenuOpts
	if len(opts) > 0 {
		o = opts[0]
	}
	return &Menu{
		StatefulWidget: m.NewStatefulWidgetBase(m.WidgetOpts{Key: o.Key}),
		desk:           d, clock: clk, tab: tab, onTab: onTab, profiles: profiles, logger: o.Logger,
	}
}

// CreateState creates the state of the menu window.
func (w *Menu) CreateState() m.State { return &menuState{} }

type menuState struct {
	m.StateOf[*Menu]
	// unsubscribe ends the subscription to the desk's changes.
	unsubscribe func()
	// cache keeps the parsed icons of the lists.
	cache *svg.Cache
	// snap is the last snapshot of the desk.
	snap desk.Snapshot
	// scanning says that the applications are being looked for; scanProblem is the error of
	// the last search, as a line, and scanErr the error itself.
	scanning    bool
	scanProblem string
	scanErr     error
	// revision counts the searches for the applications, and launcherRevision the changes of
	// the desk: the icons are asked again after one.
	revision, launcherRevision int

	// search is the search field; filter and hidden are the filter and the mark; shown are the
	// applications that they give.
	search *m.TextEditingController
	filter desk.Filter
	hidden bool
	shown  []desk.App
	// selectedApp is the ID of the application that is selected on the Apps tab, and
	// selectedLauncher the name of the launcher that is selected on the tab "In the menu".
	selectedApp, selectedLauncher string

	// busy says that an install, an update or a remove runs.
	busy bool
	// notice is the line under the pane: what was done, in green, or an error, in red; err is
	// the error itself.
	notice      string
	noticeIsErr bool
	err         error
	// loggedIcons are the icons whose failure was logged.
	loggedIcons map[string]bool
}

// InitState subscribes to the desk, and looks for the applications when nothing has yet.
func (s *menuState) InitState() {
	d := s.Widget().desk
	binding := m.WidgetsBindingOf(s.Context())
	// The desk calls from the goroutine of the command: the call only posts to the UI goroutine.
	s.unsubscribe = d.Subscribe(func() { binding.Post(s.changed) })
	s.cache = svg.NewCache(svg.CacheOpts{MaximumSizeBytes: m.Some(maxIconCacheBytes)})
	s.search = m.NewTextEditingController()
	s.loggedIcons = map[string]bool{}
	s.snap = d.Snapshot()
	s.refilter()
	if !s.snap.Scanned {
		s.startScan()
	}
}

// Dispose ends the subscription and disposes the search field.
func (s *menuState) Dispose() {
	if s.unsubscribe != nil {
		s.unsubscribe()
	}
	s.search.Dispose()
	s.cache.Clear()
}

// changed is a change of the desk: a scan, an install or a remove has ended.
func (s *menuState) changed() {
	if !s.Mounted() {
		return
	}
	s.SetState(func() {
		s.snap = s.Widget().desk.Snapshot()
		s.launcherRevision++
		s.refilter()
		if _, ok := s.launcher(s.selectedLauncher); !ok {
			s.selectedLauncher = ""
		}
		if _, ok := s.app(s.selectedApp); !ok {
			s.selectedApp = ""
		}
	})
}

// refilter asks the desk for the applications of the search field, the filter and the mark.
func (s *menuState) refilter() {
	s.shown = s.Widget().desk.Search(s.search.Text(), s.filter, s.hidden)
}

// app is the application of the snapshot with the ID.
func (s *menuState) app(id string) (desk.App, bool) {
	for _, a := range s.snap.Apps {
		if a.ID == id && id != "" {
			return a, true
		}
	}
	return desk.App{}, false
}

// launcher is the launcher of the snapshot with the name.
func (s *menuState) launcher(name string) (desk.Launcher, bool) {
	for _, l := range s.snap.Launchers {
		if l.Name == name && name != "" {
			return l, true
		}
	}
	return desk.Launcher{}, false
}

// startScan looks for the applications, off the UI goroutine. The caller is inside InitState or
// SetState.
func (s *menuState) startScan() {
	s.scanning, s.scanProblem, s.scanErr = true, "", nil
	s.GoErr(s.Widget().desk.Scan, func(err error) {
		s.SetState(func() {
			s.scanning = false
			s.revision++
			s.cache.Clear()
			if err != nil {
				s.scanProblem, s.scanErr = "Error: "+desk.Explain(err), err
			}
		})
	})
}

// refresh is the Refresh button.
func (s *menuState) refresh() {
	if !s.scanning {
		s.SetState(s.startScan)
	}
}

// setError shows an error under the pane, as its sentence.
func (s *menuState) setError(err error) {
	s.notice, s.noticeIsErr, s.err = "Error: "+desk.Explain(err), true, err
}

// setMessage shows what was done under the pane.
func (s *menuState) setMessage(text string) {
	s.notice, s.noticeIsErr, s.err = text, false, nil
}

// act runs an action of the user: it clears the line under the pane first.
func (s *menuState) act(fn func()) {
	s.SetState(func() {
		s.notice, s.noticeIsErr, s.err = "", false, nil
		fn()
	})
}

// install installs a launcher, or installs it again when update says that the application has
// one of that name.
func (s *menuState) install(appID string, spec desk.Spec, update bool) {
	if s.busy {
		return
	}
	d := s.Widget().desk
	s.act(func() { s.busy = true })
	s.GoErr(func(ctx context.Context) error {
		return d.Install(ctx, appID, spec)
	}, func(err error) {
		s.SetState(func() {
			s.busy = false
			switch {
			case err != nil:
				s.setError(err)
			case update:
				s.setMessage("Updated " + spec.Name + ".")
			case spec.InMenu:
				s.setMessage("Installed " + spec.Name + ": look for \"" + spec.MenuName + "\" in the menu.")
			default:
				s.setMessage("Installed " + spec.Name + " in " + s.snap.Bin + ".")
			}
		})
	})
}

// open starts the application through Tube, as its launcher does: the new gtube asks for the VPN
// in a window of its own.
func (s *menuState) open(a desk.App) {
	if s.busy {
		return
	}
	d := s.Widget().desk
	s.act(func() {})
	s.GoErr(func(ctx context.Context) error {
		return d.Open(ctx, a.ID)
	}, func(err error) {
		s.SetState(func() {
			if err != nil {
				s.setError(err)
				return
			}
			s.setMessage("Opening " + a.Name + " through Tube: select the VPN in its window.")
		})
	})
}

// removeQuestion is the question before a launcher is removed.
func removeQuestion(l desk.Launcher) string {
	if l.Broken == "" && l.InMenu {
		return "Remove \"" + l.MenuName + "\" from the menu? The application itself stays."
	}
	return "Remove the launcher \"" + l.Name + "\"? The application itself stays."
}

// askRemove removes a launcher, after a question.
func (s *menuState) askRemove(l desk.Launcher) {
	if s.busy {
		return
	}
	s.act(func() {})
	answer := ask(s.Context(), removeQuestion(l), "Remove")
	s.Go(func(ctx context.Context) {
		select {
		case yes := <-answer:
			if yes {
				// Back on the UI goroutine, where a command may be started.
				s.SetState(func() { s.remove(l) })
			}
		case <-ctx.Done():
		}
	})
}

// remove runs the remove, and says which files it left.
func (s *menuState) remove(l desk.Launcher) {
	d := s.Widget().desk
	s.busy = true
	var left []string
	s.GoErr(func(ctx context.Context) error {
		var err error
		left, err = d.Remove(ctx, l.Name)
		return err
	}, func(err error) {
		s.SetState(func() {
			s.busy = false
			switch {
			case err != nil:
				s.setError(err)
			case len(left) > 0:
				s.setMessage("Removed " + l.Name + ". These files are no longer gtube's, and stay: " + strings.Join(left, ", ") + ".")
			default:
				s.setMessage("Removed " + l.Name + ".")
			}
		})
	})
}

// iconFailed logs an icon that could not be read or drawn, once for each icon.
func (s *menuState) iconFailed(icon string, err error) {
	if s.loggedIcons[icon] {
		return
	}
	s.loggedIcons[icon] = true
	if l := s.Widget().logger; l != nil {
		l.Warn(logIconFailed, "icon", icon, "err", err)
	}
}

// Build builds the tabs and the tab that is shown.
func (s *menuState) Build(bc m.BuildContext) m.Widget {
	w := s.Widget()
	var body m.Widget
	switch w.tab {
	case tabProfiles:
		body = w.profiles
	case tabInstalled:
		list := NewInstalledTab(w.desk, s.snap.Launchers, s.selectedLauncher,
			func(name string) { s.act(func() { s.selectedLauncher = name }) },
			InstalledTabOpts{Revision: s.launcherRevision, IconError: func(name string, err error) { s.iconFailed("launcher "+name, err) }})
		body = s.sides(bc, list, s.launcherPane())
	default:
		var refresh func()
		if !s.scanning {
			refresh = s.refresh
		}
		list := NewAppsTab(w.desk, s.shown, s.search, AppsActions{
			Search:    func() { s.SetState(s.refilter) },
			Filter:    func(f desk.Filter) { s.SetState(func() { s.filter = f; s.refilter() }) },
			Hidden:    func(on bool) { s.SetState(func() { s.hidden = on; s.refilter() }) },
			Refresh:   refresh,
			Select:    func(id string) { s.act(func() { s.selectedApp = id }) },
			IconError: func(id string, err error) { s.iconFailed("application "+id, err) },
		}, AppsTabOpts{
			Total: len(s.snap.Apps), Scanning: s.scanning, Problem: s.scanProblem,
			Filter: s.filter, Hidden: s.hidden, Selected: s.selectedApp, Revision: s.revision,
		})
		body = s.sides(bc, list, s.appPane())
	}
	return svg.NewSvgCacheScope(s.cache, m.NewColumn([]m.Widget{
		s.tabs(),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)}),
		m.NewExpanded(body),
	}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch}))
}

// tabs is the row of the three tabs; the one that is shown is filled.
func (s *menuState) tabs() m.Widget {
	w := s.Widget()
	names := []string{"Apps", "In the menu (" + strconv.Itoa(len(s.snap.Launchers)) + ")", "Profiles"}
	var row []m.Widget
	for i, name := range names {
		tab := menuTab(i)
		show := func() { w.onTab(tab) }
		key := m.NewValueKey(keyMenuTab + menuTabKeys[i])
		if tab == w.tab {
			row = append(row, m.NewFilledButtonTonal(show, m.NewText(name), m.FilledButtonOpts{Key: key}))
		} else {
			row = append(row, m.NewTextButton(show, m.NewText(name), m.TextButtonOpts{Key: key}))
		}
		row = append(row, m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(8.0)}))
	}
	return m.NewRow(row)
}

// sides puts a list on the left and the pane of the selected row on the right, with the line
// that says what was done under the pane.
func (s *menuState) sides(bc m.BuildContext, list, pane m.Widget) m.Widget {
	card := func(child m.Widget) m.Widget {
		return m.NewCard(child, m.CardOpts{Margin: m.NewEdgeInsetsAll(0), ClipBehavior: m.ClipAntiAlias})
	}
	right := []m.Widget{m.NewExpanded(pane)}
	if s.notice != "" {
		right = append(right, m.NewPadding(m.NewEdgeInsetsFromLTRB(16, 0, 16, 12), NewNotice(s.notice, s.noticeIsErr)))
	}
	return m.NewRow([]m.Widget{
		m.NewExpanded(card(list), m.ExpandedOpts{Flex: m.Some(5)}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
		m.NewExpanded(card(m.NewColumn(right, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})), m.ExpandedOpts{Flex: m.Some(6)}),
	}, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
}

// paneActions are what a pane calls.
func (s *menuState) paneActions(icon string) PaneActions {
	return PaneActions{
		Install: s.install, Remove: s.askRemove, Open: s.open, Busy: s.busy,
		IconError: func(err error) { s.iconFailed(icon, err) },
	}
}

// appPane is the right side of the Apps tab: the pane of the selected application, with the
// first of its launchers when it has one.
func (s *menuState) appPane() m.Widget {
	w := s.Widget()
	a, ok := s.app(s.selectedApp)
	if !ok {
		return centered(s.Context(), selectAnApp)
	}
	var launcher *desk.Launcher
	if len(a.Launchers) > 0 {
		if l, ok := s.launcher(a.Launchers[0]); ok {
			launcher = &l
		}
	}
	// The key makes the pane of another application a new one: its fields start again.
	return NewLauncherPane(w.desk, w.clock, s.snap, &a, launcher, s.paneActions("launcher of "+a.ID),
		m.WidgetOpts{Key: m.NewValueKey("pane.app." + a.ID)})
}

// launcherPane is the right side of the tab "In the menu": the pane of the selected launcher,
// with its application when the list of the applications has it.
func (s *menuState) launcherPane() m.Widget {
	w := s.Widget()
	l, ok := s.launcher(s.selectedLauncher)
	if !ok {
		return centered(s.Context(), selectLauncher)
	}
	var app *desk.App
	if a, ok := s.app(l.AppID); ok {
		app = &a
	}
	return NewLauncherPane(w.desk, w.clock, s.snap, app, &l, s.paneActions("launcher "+l.Name),
		m.WidgetOpts{Key: m.NewValueKey("pane.launcher." + l.Name)})
}
