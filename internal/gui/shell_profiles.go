// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"context"
	"strings"

	"github.com/rm4n0s/tube/internal/app"

	m "github.com/rm4n0s/glutter/material"
)

// The messages of the changes of a profile, as the TUI says them (docs/SPEC.md §13.4).
const forgotPassword = "The password is forgotten: Tube asks for it the next time."

// openAdd opens the add dialog; the profile that it adds is selected.
func (s *shellState) openAdd() {
	if s.busy {
		return
	}
	s.act(func() {})
	add, folder := AddFunc(s.Widget().app.AddProfile), s.snap.AddFolder
	result := m.ShowDialog[AddResult](s.Context(), func(m.BuildContext) m.Widget { return NewAddDialog(add, folder) })
	s.Go(func(ctx context.Context) {
		select {
		case added, ok := <-result:
			if !ok || added.ID == "" {
				return
			}
			s.SetState(func() {
				s.selected = added.ID
				s.setMessage("Added \"" + added.Name + "\".")
				s.reload()
			})
		case <-ctx.Done():
		}
	})
}

// openDetails opens the page of the selected profile.
func (s *shellState) openDetails() {
	if _, ok := s.profile(s.selected); !ok {
		return
	}
	s.act(func() { s.page, s.detailsID = pageProfile, s.selected })
}

// back goes from a profile's page back to the profiles.
func (s *shellState) back() {
	s.act(func() { s.page, s.detailsID = pageProfiles, "" })
}

// changeField opens the dialog of one text of the profile, and says what was done when the
// change was made; the application's change brings the new snapshot.
func (s *shellState) changeField(title, label, hint, value, done string, save func(ctx context.Context, value string) error) {
	if s.busy {
		return
	}
	s.act(func() {})
	result := m.ShowDialog[bool](s.Context(), func(m.BuildContext) m.Widget {
		return NewFieldDialog(title, label, save, FieldDialogOpts{Hint: hint, Value: value})
	})
	s.Go(func(ctx context.Context) {
		select {
		case saved := <-result:
			if saved {
				s.SetState(func() {
					s.setMessage(done)
					s.reload()
				})
			}
		case <-ctx.Done():
		}
	})
}

// rename renames the profile whose page is open.
func (s *shellState) rename() {
	p, ok := s.profile(s.detailsID)
	if !ok {
		return
	}
	a := s.Widget().app
	s.changeField("Rename \""+p.Name+"\"", "New name", "", p.Name, "The profile is renamed.",
		func(ctx context.Context, value string) error { return a.RenameProfile(ctx, p.ID, value) })
}

// changeUsername changes the remembered user name of the profile whose page is open.
func (s *shellState) changeUsername() {
	p, ok := s.profile(s.detailsID)
	if !ok {
		return
	}
	a := s.Widget().app
	s.changeField("The user name of \""+p.Name+"\"", "User name", "empty: not remembered", p.Username, "The user name is saved.",
		func(ctx context.Context, value string) error { return a.SetUsername(ctx, p.ID, value) })
}

// changeDNS changes the DNS servers of the profile whose page is open.
func (s *shellState) changeDNS() {
	p, ok := s.profile(s.detailsID)
	if !ok {
		return
	}
	a := s.Widget().app
	s.changeField("The DNS servers of \""+p.Name+"\"", "DNS servers (IP addresses, separated by spaces or commas)", dnsHint,
		strings.Join(p.DNS, ", "), "The DNS servers are saved.",
		func(ctx context.Context, value string) error { return a.SetDNS(ctx, p.ID, value) })
}

// forgetPassword forgets the remembered password of the profile whose page is open, after a
// question.
func (s *shellState) forgetPassword() {
	p, ok := s.profile(s.detailsID)
	if !ok || s.busy {
		return
	}
	s.act(func() {})
	answer := ask(s.Context(), "Forget the password of \""+p.Name+"\"? Tube will ask for it the next time.", "Forget")
	s.Go(func(ctx context.Context) {
		select {
		case yes := <-answer:
			if yes {
				s.SetState(func() { s.forget(p) })
			}
		case <-ctx.Done():
		}
	})
}

// forget runs the forgetting of the password.
func (s *shellState) forget(p app.Profile) {
	a := s.Widget().app
	s.busy = true
	s.GoErr(func(ctx context.Context) error {
		return a.ForgetPassword(ctx, p.ID)
	}, func(err error) {
		s.SetState(func() {
			s.busy = false
			if err != nil {
				s.setError(err)
				return
			}
			s.setMessage(forgotPassword)
			s.reload()
		})
	})
}
