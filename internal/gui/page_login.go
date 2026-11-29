// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"github.com/rm4n0s/tube/internal/app"

	m "github.com/rm4n0s/glutter/material"
)

// The keys of the widgets of the login page, for the tests.
const (
	keyLoginUser     = "login.user"
	keyLoginPassword = "login.password"
	keyLoginRemember = "login.remember"
	keyLoginKeep     = "login.keep"
	keyLoginConnect  = "login.connect"
	keyLoginCancel   = "login.cancel"
)

// needBoth is the error of a login without a user name or without a password.
const needBoth = "Type the user name and the password."

// LoginPage asks for the user name and the password of a profile (docs/SPEC.md §13.6, §20.3).
// The password is in a field that draws a dot for each character (D26); it lives in the field's
// controller, and is cleared when the page is left.
type LoginPage struct {
	m.StatefulWidget
	name, username, button string
	onConnect              func(creds app.Credentials, remember app.Remember)
	onCancel               func()
}

// NewLoginPage creates the page for the profile with that name; username fills the user name,
// and button is the word of the button that connects ("Connect", or "Use" from the Network
// tab).
func NewLoginPage(name, username, button string, onConnect func(creds app.Credentials, remember app.Remember), onCancel func(), opts ...m.WidgetOpts) *LoginPage {
	return &LoginPage{
		StatefulWidget: m.NewStatefulWidgetBase(opts...), name: name, username: username, button: button,
		onConnect: onConnect, onCancel: onCancel,
	}
}

// CreateState creates the state of the page.
func (p *LoginPage) CreateState() m.State { return &loginState{} }

type loginState struct {
	m.StateOf[*LoginPage]
	user, pass *m.TextEditingController
	// remember keeps the user name, keep the password (docs/SPEC.md §6.6): both on (D27).
	remember, keep bool
	// problem is what is missing, or "".
	problem string
}

// InitState fills the user name with the remembered one.
func (s *loginState) InitState() {
	s.user, s.pass = m.NewTextEditingController(s.Widget().username), m.NewTextEditingController()
	s.remember, s.keep = true, true
}

// Dispose forgets the password: it lives no longer than the page.
func (s *loginState) Dispose() {
	s.pass.Clear()
	s.pass.Dispose()
	s.user.Dispose()
}

// connect gives the credentials to the shell, and what to remember of them.
func (s *loginState) connect() {
	user, pass := s.user.Text(), s.pass.Text()
	if user == "" || pass == "" {
		s.SetState(func() { s.problem = needBoth })
		return
	}
	s.SetState(func() { s.problem = "" })
	s.Widget().onConnect(app.Credentials{Username: user, Password: pass}, app.Remember{User: s.remember, Password: s.keep, Forget: !s.keep})
}

// Build builds the page.
func (s *loginState) Build(bc m.BuildContext) m.Widget {
	w := s.Widget()
	theme := m.ThemeOf(bc)
	gap := m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(16.0)})
	mark := func(key, text string, value bool, set func(bool)) m.Widget {
		return m.NewCheckboxListTile(m.Some(value), func(v m.Opt[bool]) { s.SetState(func() { set(v.OrElse(false)) }) },
			m.CheckboxListTileOpts{Key: m.NewValueKey(key), Title: m.NewText(text), ControlAffinity: m.ListTileControlAffinityLeading, Dense: m.Some(true)})
	}
	fields := []m.Widget{
		m.NewText("Log in to "+w.name, m.TextOpts{Style: theme.TextTheme.TitleLarge}),
		gap,
		m.NewTextField(m.TextFieldOpts{
			Key: m.NewValueKey(keyLoginUser), Controller: s.user, Autofocus: w.username == "",
			Decoration: &m.InputDecoration{LabelText: m.Some("User name")}, OnSubmitted: func(string) { s.connect() },
		}),
		gap,
		m.NewTextField(m.TextFieldOpts{
			Key: m.NewValueKey(keyLoginPassword), Controller: s.pass, Autofocus: w.username != "", ObscureText: true,
			Decoration: &m.InputDecoration{LabelText: m.Some("Password")}, OnSubmitted: func(string) { s.connect() },
		}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)}),
		mark(keyLoginRemember, "Remember the user name", s.remember, func(v bool) { s.remember = v }),
		mark(keyLoginKeep, "Remember the password", s.keep, func(v bool) { s.keep = v }),
	}
	if s.problem != "" {
		fields = append(fields, NewNotice(s.problem, true))
	}
	fields = append(fields, gap, m.NewRow([]m.Widget{
		m.NewFilledButton(s.connect, m.NewText(w.button), m.FilledButtonOpts{Key: m.NewValueKey(keyLoginConnect)}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
		m.NewOutlinedButton(w.onCancel, m.NewText("Cancel"), m.OutlinedButtonOpts{Key: m.NewValueKey(keyLoginCancel)}),
	}))
	return m.NewAlign(m.NewConstrainedBox(m.NewBoxConstraints(m.BoxConstraintsOpts{MaxWidth: m.Some(520.0)}),
		m.NewSingleChildScrollView(m.NewPadding(m.NewEdgeInsetsSymmetric(24, 0), m.NewColumn(fields, m.ColumnOpts{
			CrossAxisAlignment: m.CrossAxisAlignmentStretch, MainAxisSize: m.MainAxisSizeMin,
		})))), m.AlignOpts{Alignment: m.AlignmentTopCenter})
}
