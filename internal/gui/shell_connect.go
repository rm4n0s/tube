// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"context"
	"time"

	"github.com/rm4n0s/tube/internal/app"

	"github.com/rm4n0s/glutter/ui"
)

// cancelled is the message of a connect that the user cancelled.
const cancelled = "Cancelled."

// login is the login page that is open, or that a connect came from.
type login struct {
	id, name string
	// username fills the user name: the remembered one, or the one of the try before.
	username string
	// back is the page that Cancel goes back to.
	back page
	// forSwitch says that the login is for a switch on the Network tab, not for the first
	// connect.
	forSwitch bool
	// try counts the times the page was opened for this login: a page that comes back after a
	// refused login is a new page, whose password field is empty.
	try int
}

// connecting is a connect that runs.
type connecting struct {
	id, name string
	started  time.Time
	// cancel cancels the connect; closing it is done once.
	cancel     chan struct{}
	cancelling bool
	// starting says that the connect worked and the application is being started.
	starting bool
	// login is the login page that the connect came from, or nil.
	login *login
	// back is the page to go back to when the connect fails or is cancelled.
	back page
}

// startConnect connects the profile and runs the application: at once when it needs no
// password or has a remembered one, else after the login page (docs/SPEC.md §13.6).
func (s *shellState) startConnect(p app.Profile) {
	if s.busy || s.conn != nil {
		return
	}
	if p.Broken != "" {
		s.SetState(func() { s.notice, s.noticeIsErr, s.err = "This profile cannot be used: "+p.Broken, true, nil })
		return
	}
	if !p.NeedsPassword || p.HasPassword {
		// Without credentials the application uses the remembered ones.
		s.connect(p.ID, p.Name, nil, app.Remember{}, nil)
		return
	}
	s.openLogin(p)
}

// openLogin opens the login page for the profile; Cancel goes back to the page that is open.
func (s *shellState) openLogin(p app.Profile) {
	back := s.page
	s.act(func() {
		s.login = &login{id: p.ID, name: p.Name, username: p.Username, back: back}
		s.page = pageLogin
	})
}

// cancelLogin leaves the login page.
func (s *shellState) cancelLogin() {
	if s.login == nil {
		return
	}
	back := s.login.back
	s.act(func() { s.page, s.login = back, nil })
}

// submitLogin connects with the credentials of the login page.
func (s *shellState) submitLogin(creds app.Credentials, remember app.Remember) {
	l := s.login
	if l == nil {
		return
	}
	// The user name is kept for the page, should the server refuse the login; the password is
	// not: it lives in the connect only.
	kept := *l
	kept.username = creds.Username
	kept.try++
	if l.forSwitch {
		s.switchTo(l.id, l.name, &creds, remember, &kept)
		return
	}
	s.connect(l.id, l.name, &creds, remember, &kept)
}

// connect connects the profile, on the connecting page.
func (s *shellState) connect(id, name string, creds *app.Credentials, remember app.Remember, from *login) {
	a := s.Widget().app
	back := s.page
	if from != nil {
		back = from.back
	}
	c := &connecting{id: id, name: name, started: s.Widget().clock.Now(), cancel: make(chan struct{}), login: from, back: back}
	s.act(func() { s.page, s.conn, s.login, s.now = pageConnecting, c, nil, c.started })
	s.GoErr(func(ctx context.Context) error {
		// Cancel on the page cancels the connect.
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		go func() {
			select {
			case <-c.cancel:
				stop()
			case <-ctx.Done():
			}
		}()
		return a.Connect(ctx, id, creds, remember)
	}, s.connected)
}

// cancelConnect cancels the connect that runs.
func (s *shellState) cancelConnect() {
	c := s.conn
	if c == nil || c.cancelling || c.starting {
		return
	}
	s.SetState(func() { c.cancelling = true })
	close(c.cancel)
}

// connected handles the end of a connect: the application is started, or the error is shown
// where the user can do something about it (docs/SPEC.md §13.6).
func (s *shellState) connected(err error) {
	c := s.conn
	if c == nil {
		return
	}
	if err == nil && !c.cancelling {
		s.SetState(func() { c.starting, c.login = true, nil })
		s.start()
		return
	}
	s.SetState(func() {
		s.conn = nil
		switch {
		case c.cancelling:
			s.setMessage(cancelled)
			if c.login != nil {
				s.page, s.login = pageLogin, c.login
				return
			}
			s.page = c.back
		case c.login != nil && app.IsAuthFailed(err):
			// A wrong password goes back to the login page, with the user name kept.
			s.page, s.login = pageLogin, c.login
			s.setError(err)
		case app.IsAuthFailed(err) && s.asksPassword(c.id):
			// The remembered password was refused: the login page asks for another one.
			p, _ := s.profile(c.id)
			s.login = &login{id: p.ID, name: p.Name, username: p.Username, back: c.back}
			s.page = pageLogin
			s.setError(err)
		default:
			s.page = c.back
			s.setError(err)
			s.reload()
		}
	})
}

// asksPassword says whether the profile with the ID asks for a user name and a password.
func (s *shellState) asksPassword(id string) bool {
	p, ok := s.profile(id)
	return ok && p.NeedsPassword
}

// start starts the application through the VPN that was connected.
func (s *shellState) start() {
	a := s.Widget().app
	s.GoErr(func(ctx context.Context) error {
		return a.Start(ctx)
	}, s.started)
}

// started shows the run screen, or goes back to the profiles after an error: the application
// closed the VPN connection then (docs/SPEC.md §20.3).
func (s *shellState) started(err error) {
	s.SetState(func() {
		c := s.conn
		s.conn, s.login = nil, nil
		if err != nil {
			s.page = pageProfiles
			if c != nil {
				s.page = c.back
			}
			s.setError(err)
			s.reload()
			return
		}
		s.setResult(Result{Started: true})
		s.page, s.tab = pageRun, tabStatus
		// The terminal of the application has one size for the whole run.
		s.Widget().app.ResizeOutput(outputCols, outputRows)
		s.readRun()
		s.networkSelected = s.run.ProfileID
		s.askTray()
	})
}

// readRun reads the run state, from the start of the application on, whichever page is shown;
// when the application has ended, the window ends with it (docs/SPEC.md §20.6, D31).
func (s *shellState) readRun() {
	if !s.result.Started {
		return
	}
	before := s.run.State
	s.run = s.Widget().app.RunState()
	if s.run.Started && !s.run.AppRunning {
		if !s.ending {
			s.ending = true
			s.setResult(Result{Started: true, Ended: true})
			s.binding.ExitApplication(ui.AppExitTypeRequired)
		}
		return
	}
	if before != "" && s.run.State != before {
		s.stateChanged()
	}
}
