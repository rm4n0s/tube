// SPDX-License-Identifier: GPL-2.0-only

package gui

import (
	"context"
	"time"

	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/core/clock"

	m "github.com/rm4n0s/glutter/material"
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
)

// Shell is the widget under the Material app: it holds what the window knows (the snapshot of
// the application, the selected profile, the message line) and shows the page of the moment.
// It is the only state that talks to the application; the pages are widgets that get what they
// draw and the functions that they call (docs/SPEC.md §20.3).
type Shell struct {
	m.StatefulWidget
	app   app.Application
	clock clock.Clock
}

// NewShell creates the shell over the application, with the clock of the times it shows.
func NewShell(a app.Application, clk clock.Clock, opts ...m.WidgetOpts) *Shell {
	return &Shell{StatefulWidget: m.NewStatefulWidgetBase(opts...), app: a, clock: clk}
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
}

// InitState subscribes to the application and asks for the first snapshot.
func (s *shellState) InitState() {
	s.binding = m.WidgetsBindingOf(s.Context())
	binding := s.binding
	// The application calls from its own goroutines: the call only posts to the UI goroutine.
	s.unsubscribe = s.Widget().app.Subscribe(func() { binding.Post(s.reload) })
	s.reload()
}

// Dispose ends the subscription.
func (s *shellState) Dispose() {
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

// act runs an action of the user: it clears the message line first.
func (s *shellState) act(fn func()) {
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
	// TODO(step 9.4): connect and run.
	s.act(func() {})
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

// what says what will happen: the first line of the TUI (docs/SPEC.md §13.1, §20.3).
func what(target []string) string {
	if len(target) == 0 {
		return "Profiles"
	}
	return "Select a VPN for " + target[0]
}

// Build builds the frame and the page of the moment.
func (s *shellState) Build(bc m.BuildContext) m.Widget {
	theme := m.ThemeOf(bc)
	var page, leading m.Widget
	switch shown, ok := s.profile(s.detailsID); {
	case s.page == pageProfile && ok:
		page = NewProfilePage(shown, s.snap.Now, s.snap.Target, ProfileActions{
			Rename: s.rename, Username: s.changeUsername, DNS: s.changeDNS, Forget: s.forgetPassword, Delete: s.deleteShown,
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
	body := []m.Widget{m.NewExpanded(page)}
	if s.notice != "" {
		body = append(body, NewNotice(s.notice, s.noticeIsErr))
	}
	return m.NewScaffold(m.ScaffoldOpts{
		AppBar: m.NewAppBar(m.AppBarOpts{Leading: leading, Title: m.NewRow([]m.Widget{
			m.NewText(title, m.TextOpts{Style: theme.TextTheme.TitleLarge.CopyWith(m.TextStyleCopy{
				Color: m.Some(theme.ColorScheme.Primary()), FontWeight: m.FontWeightW700,
			})}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(16.0)}),
			m.NewFlexible(m.NewText(what(s.snap.Target), m.TextOpts{
				Style: theme.TextTheme.TitleMedium, Overflow: m.TextOverflowEllipsis, MaxLines: m.Some(1),
			})),
		})}),
		Body: m.NewPadding(m.NewEdgeInsetsFromLTRB(16, 0, 16, 12), m.NewColumn(body, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})),
	})
}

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
