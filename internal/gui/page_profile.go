// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"strconv"
	"strings"
	"time"

	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/app/units"

	m "github.com/rm4n0s/glutter/material"
)

// The keys of the widgets of a profile's page, for the tests.
const (
	keyProfileBack     = "profile.back"
	keyProfileConnect  = "profile.connect"
	keyProfileRename   = "profile.rename"
	keyProfileUsername = "profile.username"
	keyProfileDNS      = "profile.dns"
	keyProfileForget   = "profile.forget"
	keyProfileDelete   = "profile.delete"
)

// maxServerLines is the number of servers that a profile's page lists before it says how many
// more there are.
const maxServerLines = 8

// ProfileActions are what a profile's page calls.
type ProfileActions struct {
	// Connect connects the profile and runs the application; nil without an application.
	Connect func()
	// Rename, Username and DNS open the dialog of that text; Forget forgets the remembered
	// password and Delete deletes the profile, each after a question.
	Rename, Username, DNS, Forget, Delete func()
	// Busy says that a command runs: the buttons wait.
	Busy bool
}

// ProfilePage shows one profile and changes it: what docs/SPEC.md §13.4 lists, and nothing
// else of the profile (§6.5: never a key, a password or a line of its text).
type ProfilePage struct {
	m.StatelessWidget
	profile app.Profile
	now     time.Time
	target  []string
	actions ProfileActions
}

// NewProfilePage creates the page of the profile; now is the time of the snapshot and target
// the application that will run, or none.
func NewProfilePage(p app.Profile, now time.Time, target []string, actions ProfileActions, opts ...m.WidgetOpts) *ProfilePage {
	return &ProfilePage{StatelessWidget: m.NewStatelessWidgetBase(opts...), profile: p, now: now, target: target, actions: actions}
}

// detail is one line of a profile's page: what it is, and its value in the color that says
// something about it.
type detail struct {
	label string
	value string
	color m.Opt[m.Color]
}

// details are the lines of the page, as the TUI has them (docs/SPEC.md §13.4).
func (p *ProfilePage) details(colors Colors) []detail {
	pr := p.profile
	plain := m.None[m.Color]()
	if pr.Broken != "" {
		return []detail{{"Name", pr.Name, plain}, {"Cannot be used", pr.Broken, m.Some(colors.Bad)}}
	}
	servers := pr.Remotes
	if len(servers) > maxServerLines {
		servers = append(append([]string{}, servers[:maxServerLines]...), "… and "+strconv.Itoa(len(pr.Remotes)-maxServerLines)+" more")
	}
	if len(servers) == 0 {
		servers = []string{"none"}
	}
	out := []detail{{"Name", pr.Name, plain}, {"Servers", strings.Join(servers, "\n"), m.Some(colors.Sent)}}
	login, loginColor := "a certificate only", plain
	if pr.NeedsPassword {
		login, loginColor = "a user name and a password", m.Some(colors.Attention)
	}
	username := "not remembered"
	if pr.Username != "" {
		username = pr.Username
	}
	out = append(out, detail{"Login", login, loginColor}, detail{"User name", username, plain})
	if pr.NeedsPassword {
		password, passwordColor := "asked each time", plain
		if pr.HasPassword {
			password, passwordColor = "remembered", m.Some(colors.Good)
		}
		out = append(out, detail{"Password", password, passwordColor})
	}
	dns := "from the VPN"
	if len(pr.DNS) > 0 {
		dns = strings.Join(pr.DNS, ", ")
	}
	files := "inside the profile"
	if len(pr.Files) > 0 {
		files = strings.Join(pr.Files, ", ")
	}
	out = append(out, detail{"DNS servers", dns, plain}, detail{"Last used", units.Ago(p.now, pr.LastUsed), m.Some(colors.Dim)},
		detail{"Files", files, plain})
	if len(pr.Ignored) > 0 {
		out = append(out, detail{"Ignored options", strings.Join(pr.Ignored, ", "), m.Some(colors.Dim)})
	}
	return out
}

// Build builds the page.
func (p *ProfilePage) Build(bc m.BuildContext) m.Widget {
	theme, colors := m.ThemeOf(bc), colorsOf(bc)
	var rows []m.Widget
	for _, d := range p.details(colors) {
		style := theme.TextTheme.BodyLarge
		if color, ok := d.color.Get(); ok {
			style = style.CopyWith(m.TextStyleCopy{Color: m.Some(color)})
		}
		rows = append(rows, m.NewPadding(m.NewEdgeInsetsSymmetric(6, 0), m.NewRow([]m.Widget{
			m.NewSizedBox(m.NewText(d.label, m.TextOpts{Style: theme.TextTheme.BodyLarge.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Dim)})}),
				m.SizedBoxOpts{Width: m.Some(160.0)}),
			m.NewExpanded(m.NewText(d.value, m.TextOpts{Style: style})),
		}, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart})))
	}
	return m.NewColumn([]m.Widget{
		m.NewExpanded(m.NewCard(
			m.NewSingleChildScrollView(m.NewPadding(m.NewEdgeInsetsAll(20), m.NewColumn(rows, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch}))),
			m.CardOpts{Margin: m.NewEdgeInsetsAll(0), ClipBehavior: m.ClipAntiAlias})),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(12.0)}),
		p.buttons(),
	}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
}

// buttons is the row of the buttons under the profile. A broken profile can only be deleted.
func (p *ProfilePage) buttons() m.Widget {
	pr, a := p.profile, p.actions
	usable := pr.Broken == "" && !a.Busy
	on := func(ok bool, fn func()) func() {
		if !ok || fn == nil {
			return nil
		}
		return fn
	}
	var row []m.Widget
	if len(p.target) > 0 {
		row = append(row, m.NewFilledButtonIcon(on(usable, a.Connect), m.NewText("Connect and run "+app.TargetName(p.target)),
			m.FilledButtonIconOpts{Key: m.NewValueKey(keyProfileConnect), Icon: m.NewIcon(m.Icons.PlayArrow())}))
	}
	row = append(row,
		m.NewOutlinedButton(on(usable, a.Rename), m.NewText("Rename"), m.OutlinedButtonOpts{Key: m.NewValueKey(keyProfileRename)}),
		m.NewOutlinedButton(on(usable, a.Username), m.NewText("User name"), m.OutlinedButtonOpts{Key: m.NewValueKey(keyProfileUsername)}),
		m.NewOutlinedButton(on(usable, a.DNS), m.NewText("DNS servers"), m.OutlinedButtonOpts{Key: m.NewValueKey(keyProfileDNS)}),
	)
	// The password can be forgotten only when one is remembered.
	if pr.HasPassword {
		row = append(row, m.NewOutlinedButton(on(usable, a.Forget), m.NewText("Forget the password"), m.OutlinedButtonOpts{Key: m.NewValueKey(keyProfileForget)}))
	}
	row = append(row, m.NewOutlinedButtonIcon(on(!a.Busy, a.Delete), m.NewText("Delete"),
		m.OutlinedButtonIconOpts{Key: m.NewValueKey(keyProfileDelete), Icon: m.NewIcon(m.Icons.Delete())}))
	return m.NewWrap(row, m.WrapOpts{Spacing: 12, RunSpacing: 8})
}
