// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"context"
	"time"

	"github.com/rm4n0s/tube/internal/app"

	m "github.com/rm4n0s/glutter/material"
)

// The size of the application's terminal: the Output tab draws plain lines and cuts them to its
// width, so the terminal is given one size for the whole run (docs/SPEC.md §20.3).
const (
	outputCols = 100
	outputRows = 30
)

// showTab shows a tab of the run screen.
func (s *shellState) showTab(tab runTab) {
	s.act(func() { s.tab = tab })
}

// input writes to the application's terminal: what the Output tab sends.
func (s *shellState) input(p []byte) {
	a := s.Widget().app
	s.GoErr(func(context.Context) error {
		return a.Input(p)
	}, func(err error) {
		if err != nil {
			s.SetState(func() { s.setError(err) })
		}
	})
}

// tapNetwork is a click on a row of the Network tab: it selects the profile, and the second
// click of a double click uses it.
func (s *shellState) tapNetwork(id string) {
	// The tab has its own last click: a click on the profiles page, before the application
	// ran, is not the first half of a double click here.
	now := s.Widget().clock.Now()
	double := s.lastNetworkTapID == id && now.Sub(s.lastNetworkTapAt) <= doubleClick
	s.lastNetworkTapID, s.lastNetworkTapAt = id, now
	if double {
		s.lastNetworkTapID = ""
		s.SetState(func() { s.networkSelected = id })
		s.useSelected()
		return
	}
	s.act(func() { s.networkSelected = id })
}

// useSelected gives the application the profile that is selected on the Network tab (D20): at
// once when it needs no password or has a remembered one, else after the login page.
func (s *shellState) useSelected() {
	p, ok := s.profile(s.networkSelected)
	st := s.run
	switch {
	case !ok || s.switching != nil:
		return
	case ended(st):
		s.SetState(func() { s.setMessage(st.AppName + " has ended.") })
	case p.Broken != "":
		s.SetState(func() { s.notice, s.noticeIsErr, s.err = "This profile cannot be used: "+p.Broken, true, nil })
	case p.ID == st.ProfileID && st.State == "connected":
		s.SetState(func() { s.setMessage(st.AppName + " already uses " + p.Name + ".") })
	case !p.NeedsPassword || p.HasPassword:
		s.switchTo(p.ID, p.Name, nil, app.Remember{}, nil)
	default:
		s.act(func() {
			s.login = &login{id: p.ID, name: p.Name, username: p.Username, back: pageRun, forSwitch: true}
			s.page = pageLogin
		})
	}
}

// switchTo connects another profile and, when it is connected, gives it to the application in
// place of the one in use; while it connects, the one in use stays in use (D20).
func (s *shellState) switchTo(id, name string, creds *app.Credentials, remember app.Remember, from *login) {
	a := s.Widget().app
	c := &connecting{id: id, name: name, started: s.Widget().clock.Now(), cancel: make(chan struct{}), login: from, back: pageRun}
	s.act(func() { s.page, s.switching, s.login, s.now = pageRun, c, nil, c.started })
	s.GoErr(func(ctx context.Context) error {
		// Cancel on the tab cancels the connect.
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		go func() {
			select {
			case <-c.cancel:
				stop()
			case <-ctx.Done():
			}
		}()
		return a.Switch(ctx, id, creds, remember)
	}, s.switched)
}

// cancelSwitch cancels the switch that runs.
func (s *shellState) cancelSwitch() {
	c := s.switching
	if c == nil || c.cancelling {
		return
	}
	s.SetState(func() { c.cancelling = true })
	close(c.cancel)
}

// switched handles the end of a switch: the application uses the new profile, or nothing
// changed and the error is shown (docs/SPEC.md §13.10).
func (s *shellState) switched(err error) {
	c := s.switching
	if c == nil {
		return
	}
	s.SetState(func() {
		s.switching = nil
		switch {
		case c.cancelling:
			s.setMessage(cancelled)
		case err == nil:
			s.setMessage("Now using " + c.name + ".")
		case app.IsAuthFailed(err) && (c.login != nil || s.asksPassword(c.id)):
			// A wrong password, also a remembered one, goes to the login page.
			l := c.login
			if l == nil {
				p, _ := s.profile(c.id)
				l = &login{id: p.ID, name: p.Name, username: p.Username, back: pageRun, forSwitch: true}
			}
			s.page, s.login = pageLogin, l
			s.setError(err)
		default:
			s.setError(err)
		}
		s.readRun()
		s.reload()
	})
}

// disconnect takes the network away from the application, after a question; Tube does not
// connect again until a profile is chosen (docs/SPEC.md §10).
func (s *shellState) disconnect() {
	st := s.run
	if ended(st) || st.State == "disconnected" {
		return
	}
	s.act(func() {})
	a := s.Widget().app
	answer := ask(s.Context(), "Disconnect? "+st.AppName+" keeps running without network.", "Disconnect")
	s.Go(func(ctx context.Context) {
		select {
		case yes := <-answer:
			if yes {
				a.Disconnect()
				s.SetState(s.readRun)
			}
		case <-ctx.Done():
		}
	})
}

// runPage builds the run screen with the tab that is shown.
func (s *shellState) runPage() m.Widget {
	st := s.run
	var body m.Widget
	switch s.tab {
	case tabOutput:
		body = NewOutputTab(s.Widget().app, st.AppName, !ended(st), s.outputVersion, s.input)
	case tabNetwork:
		switching, seconds := "", 0
		if s.switching != nil {
			switching, seconds = s.switching.name, max(int(s.now.Sub(s.switching.started)/time.Second), 0)
		}
		body = NewNetworkTab(st, s.snap, s.networkSelected, switching, seconds, NetworkActions{
			Tap: s.tapNetwork, Use: s.useSelected, Disconnect: s.disconnect, Cancel: s.cancelSwitch,
		})
	default:
		body = NewStatusTab(st)
	}
	return NewRunPage(st, s.tab, body, RunActions{Tab: s.showTab, Stop: s.askStop, Stopping: s.stopping})
}
