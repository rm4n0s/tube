// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/desk"

	m "github.com/rm4n0s/glutter/material"
)

// The keys of the widgets of the right side of the menu window, for the tests.
const (
	keyPaneMenuName = "pane.menu-name"
	keyPaneName     = "pane.name"
	keyPaneInMenu   = "pane.in-menu"
	keyPaneInBin    = "pane.in-bin"
	keyPaneInstall  = "pane.install"
	keyPaneUpdate   = "pane.update"
	keyPaneOpen     = "pane.open"
	keyPaneRemove   = "pane.remove"
)

// previewDelay is how long after the last key in a field the icon is asked for again
// (docs/IMPLEMENTATION.md step 10.6).
const previewDelay = 300 * time.Millisecond

// paneIconSize is the size of the icon at the top of the right side.
const paneIconSize = 64.0

// What the right side says (docs/SPEC.md §21.6).
const (
	needsTerminal = "This application asks for a terminal of its own. In gtube its output is shown as plain lines: a program that draws the whole screen does not work in it."
	nowhereNote   = "Choose at least one of the two places."
	onlyRemove    = "This launcher can only be removed."
	appNotListed  = "Its application is not in the list of applications."
	otherGtubeFix = "Update makes it run this gtube."
)

// PaneActions are what the right side calls.
type PaneActions struct {
	// Install installs a launcher for the application; update says that the application
	// already has a launcher of that name.
	Install func(appID string, spec desk.Spec, update bool)
	// Remove removes a launcher, after a question.
	Remove func(l desk.Launcher)
	// Open starts the application through Tube, as its launcher does.
	Open func(app desk.App)
	// IconError is called when the icon could not be made or drawn.
	IconError func(err error)
	// Busy says that an install, an update or a remove runs: the buttons take no click.
	Busy bool
}

// LauncherPane is the right side of the menu window, for the selected application or launcher
// (docs/SPEC.md §21.6): the icon as it will be installed, the name, the program, the fields
// "Name in the menu" and "Launcher name", the marks "In the application menu" and "In the bin
// folder", what there is to say, and the buttons. Install is for a launcher name that the
// application has no launcher of; Update, Open and Remove are for one that it has.
type LauncherPane struct {
	m.StatefulWidget
	desk     desk.Desktop
	clock    clock.Clock
	snap     desk.Snapshot
	app      *desk.App
	launcher *desk.Launcher
	actions  PaneActions
}

// NewLauncherPane creates the right side for an application, for a launcher, or for a launcher
// with its application: one of app and launcher may be nil. The fields start with the names of
// the launcher, or with the defaults of the desk. snap gives the bin folder and the launchers.
func NewLauncherPane(d desk.Desktop, clk clock.Clock, snap desk.Snapshot, app *desk.App, launcher *desk.Launcher, actions PaneActions, opts ...m.WidgetOpts) *LauncherPane {
	return &LauncherPane{
		StatefulWidget: m.NewStatefulWidgetBase(opts...),
		desk:           d, clock: clk, snap: snap, app: app, launcher: launcher, actions: actions,
	}
}

// CreateState creates the state of the right side.
func (p *LauncherPane) CreateState() m.State { return &paneState{} }

// editable says whether a launcher can be installed from this pane: there is an application
// that gets one, and the launcher, when there is one, is not broken.
func (p *LauncherPane) editable() bool {
	return p.app != nil && p.app.Unsupported == "" && (p.launcher == nil || p.launcher.Broken == "")
}

type paneState struct {
	m.StateOf[*LauncherPane]
	binding *m.WidgetsBinding
	// menuName and name are the two fields.
	menuName, name *m.TextEditingController
	// inMenu and inBin are the two marks.
	inMenu, inBin bool
	// preview is the icon as it will be installed; note says why it is a letter.
	preview desk.Icon
	note    string
	// nameProblem is why the launcher name is none, under its field.
	nameProblem string
	// err is the error of the last question for the icon, or nil.
	err error
	// asked is what the icon was last asked for; seq counts the questions, so that an answer
	// to an old one is dropped.
	asked string
	seq   int
	// timer asks for the icon a moment after the last key.
	timer clock.Timer
}

// InitState fills the fields: with the names of the launcher, or with the defaults of the desk.
func (s *paneState) InitState() {
	w := s.Widget()
	s.binding = m.WidgetsBindingOf(s.Context())
	name, menuName := "", ""
	s.inMenu, s.inBin = true, true
	switch {
	case w.launcher != nil && w.launcher.Broken == "":
		name, menuName, s.inMenu, s.inBin = w.launcher.Name, w.launcher.MenuName, w.launcher.InMenu, w.launcher.InBin
	case w.app != nil:
		name, menuName = w.desk.Defaults(w.app.ID)
	}
	s.name, s.menuName = m.NewTextEditingController(name), m.NewTextEditingController(menuName)
	s.askPreview()
}

// Dispose stops the timer and disposes the controllers.
func (s *paneState) Dispose() {
	if s.timer != nil {
		s.timer.Stop()
	}
	s.name.Dispose()
	s.menuName.Dispose()
}

// names are the texts of the two fields, without the spaces around them.
func (s *paneState) names() (name, menuName string) {
	return strings.TrimSpace(s.name.Text()), strings.TrimSpace(s.menuName.Text())
}

// askPreview asks the desk for the icon as it will be installed, when the names are not the ones
// that it was last asked for.
func (s *paneState) askPreview() {
	w := s.Widget()
	if !w.editable() {
		return
	}
	name, menuName := s.names()
	key := name + "\x00" + menuName
	if key == s.asked {
		return
	}
	s.asked = key
	s.seq++
	seq, d, appID, onError := s.seq, w.desk, w.app.ID, w.actions.IconError
	var (
		icon desk.Icon
		note string
	)
	s.GoErr(func(ctx context.Context) error {
		var err error
		icon, note, err = d.LauncherIcon(ctx, appID, name, menuName)
		return err
	}, func(err error) {
		if seq != s.seq {
			return
		}
		s.SetState(func() {
			s.err = err
			switch {
			case err == nil:
				s.preview, s.note, s.nameProblem = icon, note, ""
			case desk.IsNameInvalid(err):
				// The icon of the last name that was one stays.
				s.nameProblem = desk.Explain(err)
			case onError != nil:
				onError(err)
			}
		})
	})
}

// typed is a key in one of the fields: the buttons follow the launcher name at once, and the
// icon a moment after the last key.
func (s *paneState) typed(string) {
	s.SetState(func() {})
	if s.timer != nil {
		s.timer.Stop()
	}
	binding := s.binding
	// The clock calls on a goroutine of its own: the call only posts to the UI goroutine.
	s.timer = s.Widget().clock.AfterFunc(previewDelay, func() {
		binding.Post(func() {
			if s.Mounted() {
				s.askPreview()
			}
		})
	})
}

// left is the focus leaving the fields: the icon is asked for now.
func (s *paneState) left(hasFocus bool) {
	if !hasFocus && s.Mounted() {
		s.askPreview()
	}
}

// existing is the launcher of the application that has the name of the field, when it has one.
func (s *paneState) existing() (desk.Launcher, bool) {
	w := s.Widget()
	name, _ := s.names()
	if w.app == nil || !slices.Contains(w.app.Launchers, name) {
		return desk.Launcher{}, false
	}
	for _, l := range w.snap.Launchers {
		if l.Name == name {
			return l, true
		}
	}
	return desk.Launcher{}, false
}

// install installs, or updates, with what the fields have.
func (s *paneState) install() {
	w := s.Widget()
	name, menuName := s.names()
	_, update := s.existing()
	w.actions.Install(w.app.ID, desk.Spec{Name: name, MenuName: menuName, InMenu: s.inMenu, InBin: s.inBin}, update)
}

// Build builds the right side.
func (s *paneState) Build(bc m.BuildContext) m.Widget {
	theme, colors := m.ThemeOf(bc), colorsOf(bc)
	w := s.Widget()
	small := theme.TextTheme.BodyMedium
	line := func(text string, color m.Color) m.Widget {
		return m.NewPadding(m.NewEdgeInsetsFromLTRB(0, 8, 0, 0), m.NewText(text, m.TextOpts{Style: small.CopyWith(m.TextStyleCopy{Color: m.Some(color)})}))
	}
	children := []m.Widget{s.header(bc)}

	if l := w.launcher; l != nil {
		switch {
		case l.Broken != "":
			children = append(children, line("broken: "+l.Broken, colors.Bad), line(onlyRemove, colors.Dim))
		case l.AppMissing:
			gone := l.Program
			if l.Flatpak != "" {
				gone = "the Flatpak application " + l.Flatpak
			}
			children = append(children, line(markAppMissing+": "+gone+" is gone. "+onlyRemove, colors.Attention))
		case w.app == nil:
			children = append(children, line(appNotListed+" "+onlyRemove, colors.Attention))
		}
		if l.OtherGtube {
			text := markOtherGtube
			if w.editable() {
				text += ": " + otherGtubeFix
			}
			children = append(children, line(text, colors.Attention))
		}
	}
	if w.app != nil && w.app.Unsupported != "" {
		children = append(children, line(w.app.Unsupported+".", colors.Attention))
	}

	if w.editable() {
		children = append(children, m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(20.0)}), s.fields())
		children = append(children, s.marks(bc)...)
		if s.inBin && !w.snap.BinInPath {
			children = append(children, line(w.snap.Bin+" is not in PATH: a terminal does not find the launcher by its name.", colors.Attention))
		}
		if !s.inMenu && !s.inBin {
			children = append(children, line(nowhereNote, colors.Bad))
		}
		if w.app.Terminal {
			children = append(children, line(needsTerminal, colors.Dim))
		}
		if s.note != "" && s.inMenu {
			children = append(children, line(s.note, colors.Dim))
		}
	}
	children = append(children, m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(20.0)}), s.buttons())
	return m.NewSingleChildScrollView(m.NewColumn(children, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch}),
		m.SingleChildScrollViewOpts{Padding: m.NewEdgeInsetsAll(16)})
}

// flatpakLabel begins what the window says an application of Flatpak runs.
const flatpakLabel = "Flatpak: "

// runs is what the window says an application runs: its program, or, for a Flatpak
// application, whose program is flatpak whatever it is, "Flatpak: " and its ID.
func runs(program, flatpak string) string {
	if flatpak != "" {
		return flatpakLabel + flatpak
	}
	return program
}

// header is the icon, the name and the program.
func (s *paneState) header(bc m.BuildContext) m.Widget {
	theme, colors := m.ThemeOf(bc), colorsOf(bc)
	w, d := s.Widget(), s.Widget().desk
	title, program := "", ""
	var icon m.Widget
	switch a, l := w.app, w.launcher; {
	case w.editable():
		title, program = a.Name, runs(a.Program, a.Flatpak)
		icon = picture(s.preview, signOf(*a), paneIconSize, w.actions.IconError)
	case l != nil && l.Broken != "":
		title = l.Name
		icon = m.NewSizedBox(m.NewIcon(m.Icons.ErrorOutline(), m.IconOpts{Color: m.Some(colors.Bad), Size: m.Some(paneIconSize * 0.78)}),
			m.SizedBoxOpts{Width: m.Some(paneIconSize), Height: m.Some(paneIconSize)})
	case l != nil:
		title, program = l.MenuName, runs(l.Program, l.Flatpak)
		name := l.Name
		icon = plainSign(launcherSign(*l), paneIconSize)
		if l.InMenu {
			icon = NewAppIcon(func(ctx context.Context) (desk.Icon, error) { return d.InstalledIcon(ctx, name) }, name, launcherSign(*l),
				AppIconOpts{Size: paneIconSize, OnError: w.actions.IconError})
		}
	default:
		// An application that gets no launcher: its own icon.
		title, program = a.Name, runs(a.Program, a.Flatpak)
		appID := a.ID
		icon = plainSign(signOf(*a), paneIconSize)
		if a.Kind == desk.KindMenu {
			icon = NewAppIcon(func(ctx context.Context) (desk.Icon, error) { return d.Icon(ctx, appID) }, appID, signOf(*a),
				AppIconOpts{Size: paneIconSize, OnError: w.actions.IconError})
		}
	}
	one := func(text string, style *m.TextStyle) m.Widget {
		return m.NewText(text, m.TextOpts{Style: style, Overflow: m.TextOverflowEllipsis, MaxLines: m.Some(1)})
	}
	texts := []m.Widget{one(title, theme.TextTheme.TitleLarge)}
	if program != "" {
		texts = append(texts, one(program, theme.TextTheme.BodyMedium.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Dim)})))
	}
	return m.NewRow([]m.Widget{
		icon,
		m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(16.0)}),
		m.NewExpanded(m.NewColumn(texts, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStart, MainAxisSize: m.MainAxisSizeMin})),
	})
}

// fields are the two fields. The focus that leaves them asks for the icon.
func (s *paneState) fields() m.Widget {
	busy := s.Widget().actions.Busy
	menuName := m.NewInputDecoration(m.InputDecorationOpts{LabelText: m.Some("Name in the menu"), Border: m.NewOutlineInputBorder()})
	nameOpts := m.InputDecorationOpts{LabelText: m.Some("Launcher name"), Border: m.NewOutlineInputBorder()}
	if s.nameProblem != "" {
		nameOpts.ErrorText, nameOpts.ErrorMaxLines = m.Some(s.nameProblem), m.Some(4)
	}
	name := m.NewInputDecoration(nameOpts)
	fields := m.NewColumn([]m.Widget{
		m.NewTextField(m.TextFieldOpts{
			Key: m.NewValueKey(keyPaneMenuName), Controller: s.menuName, Enabled: m.Some(!busy), Decoration: &menuName, OnChanged: s.typed,
		}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(16.0)}),
		m.NewTextField(m.TextFieldOpts{
			Key: m.NewValueKey(keyPaneName), Controller: s.name, Enabled: m.Some(!busy), Decoration: &name, OnChanged: s.typed,
		}),
	}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch, MainAxisSize: m.MainAxisSizeMin})
	// The node only hears the focus of the fields: it takes none itself.
	return m.NewFocus(fields, m.FocusOpts{OnFocusChange: s.left, CanRequestFocus: m.Some(false), SkipTraversal: m.Some(true)})
}

// marks are the two marks that say where the launcher is put.
func (s *paneState) marks(bc m.BuildContext) []m.Widget {
	w := s.Widget()
	mark := func(key, text string, value *bool) m.Widget {
		var onChanged func(m.Opt[bool])
		if !w.actions.Busy {
			onChanged = func(v m.Opt[bool]) { s.SetState(func() { *value = v.OrElse(false) }) }
		}
		return m.NewCheckboxListTile(m.Some(*value), onChanged, m.CheckboxListTileOpts{
			Key:   m.NewValueKey(key),
			Title: m.NewText(text, m.TextOpts{Style: m.ThemeOf(bc).TextTheme.BodyLarge}),
			Dense: m.Some(true), ControlAffinity: m.ListTileControlAffinityLeading, ContentPadding: m.NewEdgeInsetsAll(0),
		})
	}
	return []m.Widget{
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)}),
		mark(keyPaneInMenu, "In the application menu", &s.inMenu),
		mark(keyPaneInBin, "In the bin folder ("+w.snap.Bin+")", &s.inBin),
	}
}

// buttons are Install, for a launcher name that the application has no launcher of; Update, Open
// and Remove, for one that it has; and Remove alone, for a launcher that can only be removed.
func (s *paneState) buttons() m.Widget {
	w := s.Widget()
	on := func(ok bool, fn func()) func() {
		if !ok || w.actions.Busy {
			return nil
		}
		return fn
	}
	remove := func(l desk.Launcher) m.Widget {
		return m.NewOutlinedButtonIcon(on(true, func() { w.actions.Remove(l) }), m.NewText("Remove"),
			m.OutlinedButtonIconOpts{Key: m.NewValueKey(keyPaneRemove), Icon: m.NewIcon(m.Icons.Delete())})
	}
	if !w.editable() {
		if w.launcher == nil {
			return m.NewSizedBox(nil)
		}
		return m.NewRow([]m.Widget{remove(*w.launcher)})
	}
	somewhere := s.inMenu || s.inBin
	if l, ok := s.existing(); ok {
		return m.NewRow([]m.Widget{
			m.NewFilledButtonIcon(on(somewhere, s.install), m.NewText("Update"),
				m.FilledButtonIconOpts{Key: m.NewValueKey(keyPaneUpdate), Icon: m.NewIcon(m.Icons.Refresh())}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewOutlinedButtonIcon(on(w.actions.Open != nil, func() { w.actions.Open(*w.app) }), m.NewText("Open"),
				m.OutlinedButtonIconOpts{Key: m.NewValueKey(keyPaneOpen), Icon: m.NewIcon(m.Icons.OpenInNew())}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			remove(l),
		})
	}
	return m.NewRow([]m.Widget{
		m.NewFilledButtonIcon(on(somewhere, s.install), m.NewText("Install"),
			m.FilledButtonIconOpts{Key: m.NewValueKey(keyPaneInstall), Icon: m.NewIcon(m.Icons.Add())}),
	})
}
