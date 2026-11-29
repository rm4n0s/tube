// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/rm4n0s/tube/assets"
	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/desk"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
)

// doubleClick is the longest time between the two clicks of a double click (docs/SPEC.md
// §13.12).
const doubleClick = 500 * time.Millisecond

// page is one of the pages that the shell shows.
type page int

const (
	// pageProfiles is the list of the profiles: the first page.
	pageProfiles page = iota
	// pageProfile is the page of one profile.
	pageProfile
	// pageLogin asks for the user name and the password of a profile.
	pageLogin
	// pageConnecting is while a profile is being connected, and while the application starts.
	pageConnecting
	// pageRun is the run screen: the application runs.
	pageRun
)

// Shell is the widget under the Material app: it holds what the window knows (the snapshot of
// the application, the selected profile, the message line) and shows the page of the moment.
// It is the only state that talks to the application; the pages are widgets that get what they
// draw and the functions that they call (docs/SPEC.md §20.3).
type Shell struct {
	m.StatefulWidget
	app    app.Application
	clock  clock.Clock
	report func(Result)
	logger *slog.Logger
	desk   desk.Desktop
	// trayIcon is ShellOpts.TrayIcon.
	trayIcon []byte
}

// ShellOpts are the optional parameters of NewShell.
type ShellOpts struct {
	Key m.Key
	// Report is called, on the UI goroutine, each time what the windows did changes: the
	// application was started, it ended.
	Report func(Result)
	// Logger gets what the windows have to log: a desktop that refuses a notification. nil
	// logs nothing.
	Logger *slog.Logger
	// Desk is the desk of the menu window: with it, and without an application, the shell shows
	// the menu (docs/SPEC.md §21.6), with the profiles under its third tab.
	Desk desk.Desktop
	// TrayIcon is the icon of the launcher of the application, as an SVG that the desk read and
	// cleaned: the icon of the tray in place of Tube's logo (docs/SPEC.md §20.5). nil is the
	// logo.
	TrayIcon []byte
}

// NewShell creates the shell over the application, with the clock of the times it shows.
func NewShell(a app.Application, clk clock.Clock, opts ...ShellOpts) *Shell {
	var o ShellOpts
	if len(opts) > 0 {
		o = opts[0]
	}
	return &Shell{StatefulWidget: m.NewStatefulWidgetBase(m.WidgetOpts{Key: o.Key}), app: a, clock: clk, report: o.Report, logger: o.Logger, desk: o.Desk, trayIcon: o.TrayIcon}
}

// CreateState creates the state of the shell.
func (sh *Shell) CreateState() m.State { return &shellState{} }

type shellState struct {
	m.StateOf[*Shell]
	binding *m.WidgetsBinding
	// unsubscribe ends the subscription to the application's changes.
	unsubscribe func()

	// snap is the last snapshot; loaded says that there is one.
	snap   app.Snapshot
	loaded bool
	// page is the page that is shown.
	page page
	// selected is the ID of the selected profile, or "".
	selected string
	// detailsID is the ID of the profile whose page is open, or "".
	detailsID string
	// menuTab is the tab of the menu window that is shown.
	menuTab menuTab
	// notice is the message line: a message, or an error (docs/SPEC.md §13.1). The next action
	// clears it.
	notice      string
	noticeIsErr bool
	// err is the error that the message line shows, whole: the line has only its sentence.
	err error
	// busy says that a command of the application runs: the buttons wait for it.
	busy bool
	// lastTap is the last click on a row of the profiles, for the double click.
	lastTapID string
	lastTapAt time.Time

	// now is the time of the clock, a second at a time, for what counts seconds.
	now time.Time
	// login is the login page that is open; conn is the connect that runs.
	login *login
	conn  *connecting
	// run is the last run state, on the run screen.
	run app.RunState
	// result is what the windows did so far.
	result Result
	// ending says that the window was told to end, because the application has ended.
	ending bool
	// tab is the tab of the run screen that is shown.
	tab runTab
	// networkSelected is the ID of the profile that is selected on the Network tab.
	networkSelected string
	// lastNetworkTap is the last click on a row of the Network tab, for the double click.
	lastNetworkTapID string
	lastNetworkTapAt time.Time
	// switching is the switch to another profile that runs, or nil.
	switching *connecting
	// outputVersion counts the changes of the application since the run began: the Output tab
	// is built again for each.
	outputVersion int

	// lifecycle hears the close button of the window, and the window getting the focus.
	lifecycle *m.AppLifecycleListener
	// trayIcon is the icon of the tray: Tube's logo, then the launcher's icon once it is drawn;
	// hasIcon says that one of them could be made.
	trayIcon ui.WindowIcon
	hasIcon  bool
	// hasTray says that the desktop shows tray icons: it is asked when the run screen opens,
	// and trayAsked says that it answered.
	hasTray, trayAsked bool
	// leaving says that the window is about to leave the screen: the desktop is being asked
	// whether it still shows tray icons.
	leaving bool
	// stopping says that the user chose to stop the application: the window may close.
	stopping bool
	// toldHidden and toldMinimized say that the first hide and the first minimize of the run
	// were explained.
	toldHidden, toldMinimized bool
	// notes are the notifications that wait to be shown, oldest first; notifying says that one
	// is being shown.
	notes     []string
	notifying bool
	// notifyFailed says that a notification failed, and that the failure was logged.
	notifyFailed bool
}

// InitState subscribes to the application and asks for the first snapshot.
func (s *shellState) InitState() {
	s.binding = m.WidgetsBindingOf(s.Context())
	binding := s.binding
	// The application calls from its own goroutines: the call only posts to the UI goroutine.
	s.unsubscribe = s.Widget().app.Subscribe(func() { binding.Post(s.changed) })
	s.now = s.Widget().clock.Now()
	// gtube alone opens on the applications.
	s.menuTab = tabApps
	s.lifecycle = m.NewAppLifecycleListener(binding, m.AppLifecycleListenerOpts{OnExitRequested: s.exitRequested})
	// Tube's logo is built in: without it the window is minimized, never hidden.
	icon, err := trayIconOf(assets.TrayIcon())
	if err != nil {
		s.logWarn(logTrayIcon, err)
	}
	s.trayIcon, s.hasIcon = icon, err == nil
	s.drawLauncherIcon()
	// A second of the clock moves the seconds of the connecting page and the times of the run
	// screen.
	ticker := s.Widget().clock.NewTicker(time.Second)
	s.Go(func(ctx context.Context) {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C():
				s.SetState(s.tick)
			case <-ctx.Done():
				return
			}
		}
	})
	s.reload()
}

// changed is a change of the application: the profiles, the state of the session, the output.
func (s *shellState) changed() {
	if !s.Mounted() {
		return
	}
	if s.result.Started {
		s.SetState(func() {
			s.outputVersion++
			s.readRun()
		})
	}
	// The profiles can change while the application runs too: the Network tab lists them.
	s.reload()
}

// tick is a second of the clock.
func (s *shellState) tick() {
	s.now = s.Widget().clock.Now()
	s.readRun()
}

// setResult keeps what the windows did, and reports it.
func (s *shellState) setResult(r Result) {
	s.result = r
	if report := s.Widget().report; report != nil {
		report(r)
	}
}

// Dispose ends the subscription, and stops listening to the window.
func (s *shellState) Dispose() {
	if s.lifecycle != nil {
		s.lifecycle.Dispose()
	}
	if s.unsubscribe != nil {
		s.unsubscribe()
	}
}

// reload asks the application for a new snapshot and draws from it.
func (s *shellState) reload() {
	if !s.Mounted() {
		return
	}
	a := s.Widget().app
	var snap app.Snapshot
	s.GoErr(func(ctx context.Context) error {
		var err error
		snap, err = a.Snapshot(ctx)
		return err
	}, func(err error) {
		s.SetState(func() {
			if err != nil {
				s.setError(err)
				return
			}
			s.snap, s.loaded = snap, true
			s.keepSelection()
			// The page of a profile that is gone closes.
			if _, ok := s.profile(s.detailsID); s.page == pageProfile && !ok {
				s.page, s.detailsID = pageProfiles, ""
			}
		})
	})
}

// keepSelection keeps the selected profile when it is still there; else it selects the profile
// that was used last, or the first one (docs/SPEC.md §20.3).
func (s *shellState) keepSelection() {
	if _, ok := s.profile(s.selected); ok {
		return
	}
	s.selected = ""
	var last time.Time
	for i, p := range s.snap.Profiles {
		if i == 0 || p.LastUsed.After(last) {
			if i == 0 || !p.LastUsed.IsZero() {
				s.selected, last = p.ID, p.LastUsed
			}
		}
	}
}

// profile is the profile with the ID, when the snapshot has it.
func (s *shellState) profile(id string) (app.Profile, bool) {
	for _, p := range s.snap.Profiles {
		if p.ID == id && id != "" {
			return p, true
		}
	}
	return app.Profile{}, false
}

// setError shows an error on the message line, as the sentence of docs/SPEC.md §12.3.
func (s *shellState) setError(err error) {
	s.notice, s.noticeIsErr, s.err = "Error: "+app.Explain(err), true, err
}

// setMessage shows a message on the message line.
func (s *shellState) setMessage(text string) {
	s.notice, s.noticeIsErr, s.err = text, false, nil
}

// act runs an action of the user: it clears the message line first. A window that the user acts
// in is on the screen, whatever the desktop did with the request to minimize it (a desktop that
// minimizes no window leaves it where it was).
func (s *shellState) act(fn func()) {
	if c := s.window(); c != nil && c.IsMinimized() {
		c.SetMinimized(false)
	}
	s.SetState(func() {
		s.notice, s.noticeIsErr, s.err = "", false, nil
		fn()
	})
}

// tapProfile is a click on a row of the profiles: it selects the row, and the second click of
// a double click opens it.
func (s *shellState) tapProfile(id string) {
	now := s.Widget().clock.Now()
	double := s.lastTapID == id && now.Sub(s.lastTapAt) <= doubleClick
	s.lastTapID, s.lastTapAt = id, now
	if double {
		s.lastTapID = ""
		s.openSelected()
		return
	}
	s.act(func() { s.selected = id })
}

// move selects the profile before (-1) or after (+1) the selected one.
func (s *shellState) move(by int) {
	for i, p := range s.snap.Profiles {
		if p.ID == s.selected {
			if j := i + by; j >= 0 && j < len(s.snap.Profiles) {
				s.act(func() { s.selected = s.snap.Profiles[j].ID })
			}
			return
		}
	}
}

// openSelected is enter, or a double click, on the selected profile: with an application it
// connects and runs it; without one it opens the profile's page.
func (s *shellState) openSelected() {
	if len(s.snap.Target) == 0 {
		s.openDetails()
		return
	}
	if p, ok := s.profile(s.selected); ok {
		s.startConnect(p)
	}
}

// connectShown connects the profile whose page is open, and runs the application.
func (s *shellState) connectShown() {
	if p, ok := s.profile(s.detailsID); ok {
		s.startConnect(p)
	}
}

// deleteSelected deletes the selected profile, after a question.
func (s *shellState) deleteSelected() { s.askDelete(s.selected) }

// deleteShown deletes the profile whose page is open, after a question.
func (s *shellState) deleteShown() { s.askDelete(s.detailsID) }

// askDelete deletes the profile with the ID, after a question.
func (s *shellState) askDelete(id string) {
	p, ok := s.profile(id)
	if !ok || s.busy {
		return
	}
	s.act(func() {})
	answer := ask(s.Context(), "Delete the profile \""+p.Name+"\"? Its copy of the .ovpn file is removed; the file you added it from is not touched.", "Delete")
	s.Go(func(ctx context.Context) {
		select {
		case yes := <-answer:
			if yes {
				// Back on the UI goroutine, where a command may be started.
				s.SetState(func() { s.deleteProfile(p) })
			}
		case <-ctx.Done():
		}
	})
}

// deleteProfile runs the delete; the application's change brings the new snapshot.
func (s *shellState) deleteProfile(p app.Profile) {
	a := s.Widget().app
	s.busy = true
	s.GoErr(func(ctx context.Context) error {
		return a.DeleteProfile(ctx, p.ID)
	}, func(err error) {
		s.SetState(func() {
			s.busy = false
			if err != nil {
				s.setError(err)
				return
			}
			s.setMessage("Deleted \"" + p.Name + "\".")
			s.reload()
		})
	})
}

// what is the text beside the name of the program: what will happen, until the application
// runs; the run screen has its own first line.
func (s *shellState) what() string {
	if s.page == pageRun {
		return ""
	}
	if s.inMenu() {
		return menuWhat
	}
	return what(s.snap.Target)
}

// inMenu says whether the shell shows the menu window: it has a desk and no application to run,
// and the page is one of the profiles, which are a tab of the menu.
func (s *shellState) inMenu() bool {
	if s.Widget().desk == nil || (s.loaded && len(s.snap.Target) > 0) {
		return false
	}
	return s.page == pageProfiles || s.page == pageProfile
}

// showMenuTab shows a tab of the menu window.
func (s *shellState) showMenuTab(tab menuTab) {
	s.act(func() { s.menuTab = tab })
}

// what says what will happen: the first line of the TUI (docs/SPEC.md §13.1, §20.3).
func what(target []string) string {
	if len(target) == 0 {
		return "Profiles"
	}
	return "Select a VPN for " + app.TargetName(target)
}

// Build builds the frame and the page of the moment.
func (s *shellState) Build(bc m.BuildContext) m.Widget {
	theme := m.ThemeOf(bc)
	var page, leading m.Widget
	switch shown, ok := s.profile(s.detailsID); {
	case s.page == pageRun:
		page = s.runPage()
	case s.page == pageConnecting && s.conn != nil:
		state := stateConnecting
		switch {
		case s.conn.starting:
			state = stateStarting
		case s.conn.cancelling:
			state = stateCancelling
		}
		page = NewConnectingPage(s.conn.name, max(int(s.now.Sub(s.conn.started)/time.Second), 0), state, s.cancelConnect)
	case s.page == pageLogin && s.login != nil:
		// The key makes a page that comes back after a refused login a new one: its password
		// field is empty, whatever was drawn in between.
		button := "Connect"
		if s.login.forSwitch {
			button = "Use"
		}
		page = NewLoginPage(s.login.name, s.login.username, button, s.submitLogin, s.cancelLogin,
			m.WidgetOpts{Key: m.NewValueKey("login." + strconv.Itoa(s.login.try))})
	case s.page == pageProfile && ok:
		var connect func()
		if len(s.snap.Target) > 0 {
			connect = s.connectShown
		}
		page = NewProfilePage(shown, s.snap.Now, s.snap.Target, ProfileActions{
			Connect: connect,
			Rename:  s.rename, Username: s.changeUsername, DNS: s.changeDNS, Forget: s.forgetPassword, Delete: s.deleteShown,
			Busy: s.busy,
		})
		leading = m.NewIconButton(s.back, m.NewIcon(m.Icons.ArrowBack()), m.IconButtonOpts{Key: m.NewValueKey(keyProfileBack), Tooltip: "Back"})
	default:
		page = NewProfilesPage(s.snap, s.loaded, s.selected, ProfilesActions{
			Tap: s.tapProfile, Open: s.openSelected, Move: s.move,
			Add: s.openAdd, Details: s.openDetails, Delete: s.deleteSelected,
			Busy: s.busy,
		})
	}
	if s.inMenu() {
		// The arrow back belongs to the page of a profile, which is under the Profiles tab.
		if s.menuTab != tabProfiles {
			leading = nil
		}
		page = NewMenu(s.Widget().desk, s.Widget().clock, s.menuTab, s.showMenuTab, page, MenuOpts{Logger: s.Widget().logger})
	}
	body := []m.Widget{m.NewExpanded(page)}
	if s.notice != "" {
		body = append(body, NewNotice(s.notice, s.noticeIsErr))
	}
	if s.trayPlaced() {
		// The tray icon is in the tree while the application runs. It is beside the page, not
		// around it: the page keeps its state when the icon comes and goes.
		body = append(body, s.tray())
	}
	return m.NewScaffold(m.ScaffoldOpts{
		// The bar keeps its color when a list of the page is scrolled: nothing scrolls under it,
		// so it listens to no list.
		AppBar: m.NewAppBar(m.AppBarOpts{Leading: leading, NotificationPredicate: scrollsUnderNothing, Title: m.NewRow([]m.Widget{
			m.NewText(title, m.TextOpts{Style: theme.TextTheme.TitleLarge.CopyWith(m.TextStyleCopy{
				Color: m.Some(theme.ColorScheme.Primary()), FontWeight: m.FontWeightW700,
			})}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(16.0)}),
			m.NewFlexible(m.NewText(s.what(), m.TextOpts{
				Style: theme.TextTheme.TitleMedium, Overflow: m.TextOverflowEllipsis, MaxLines: m.Some(1),
			})),
		})}),
		Body: m.NewPadding(m.NewEdgeInsetsFromLTRB(16, 0, 16, 12), m.NewColumn(body, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})),
	})
}

// scrollsUnderNothing is the answer of the bar to every list that scrolls: the lists of the
// pages are below the bar, never under it.
func scrollsUnderNothing(m.ScrollNotification) bool { return false }

// Notice is the message line: a message, in the color of what is well, or an error, which
// starts with "Error:" and has the color of an error (docs/SPEC.md §20.2).
type Notice struct {
	m.StatelessWidget
	text  string
	isErr bool
}

// NewNotice creates the message line.
func NewNotice(text string, isErr bool, opts ...m.WidgetOpts) *Notice {
	return &Notice{StatelessWidget: m.NewStatelessWidgetBase(opts...), text: text, isErr: isErr}
}

// Build builds the line.
func (n *Notice) Build(bc m.BuildContext) m.Widget {
	colors := colorsOf(bc)
	color, icon := colors.Good, m.Icons.CheckCircle()
	if n.isErr {
		color, icon = colors.Bad, m.Icons.ErrorOutline()
	}
	return m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 8, 0, 0), m.NewRow([]m.Widget{
		m.NewIcon(icon, m.IconOpts{Color: m.Some(color), Size: m.Some(18.0)}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(8.0)}),
		m.NewExpanded(m.NewText(n.text, m.TextOpts{Style: m.ThemeOf(bc).TextTheme.BodyMedium.CopyWith(m.TextStyleCopy{Color: m.Some(color)})})),
	}, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart}))
}
