// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/core/sanitize"

	"github.com/rm4n0s/glutter/desktop"
	m "github.com/rm4n0s/glutter/material"
)

// The keys of the widgets of the add dialog, for the tests.
const (
	keyAddFile   = "add.file"
	keyAddName   = "add.name"
	keyAddDNS    = "add.dns"
	keyAddBrowse = "add.browse"
	keyAddSubmit = "add.submit"
	keyAddCancel = "add.cancel"
)

const (
	// profileSuffix is the end of the name of a profile file.
	profileSuffix = ".ovpn"
	// dnsHint is what the DNS field says while it is empty (docs/SPEC.md §6.3).
	dnsHint = "empty: from the VPN"
	// maxShownName is the length of the name of a profile in a message.
	maxShownName = 64
	// noFile is the error of an add without a file.
	noFile = "Choose an .ovpn file first."
)

// AddFunc adds a profile: app.Application's AddProfile.
type AddFunc func(ctx context.Context, path, name, dns string, withoutScripts bool) (string, error)

// AddResult is what the add dialog closes with when a profile was added.
type AddResult struct {
	// ID is the new profile's.
	ID string
	// Name is its name, as a message says it.
	Name string
}

// AddDialog adds a profile: the .ovpn file (typed, or chosen in the file chooser of the
// desktop), its name and its DNS servers (docs/SPEC.md §20.3). An error stays in the dialog; a
// profile that runs scripts is asked about.
type AddDialog struct {
	m.StatefulWidget
	add    AddFunc
	folder string
}

// NewAddDialog creates the dialog; folder is the folder of the last add, where the file chooser
// opens, or "".
func NewAddDialog(add AddFunc, folder string, opts ...m.WidgetOpts) *AddDialog {
	return &AddDialog{StatefulWidget: m.NewStatefulWidgetBase(opts...), add: add, folder: folder}
}

// CreateState creates the state of the dialog.
func (d *AddDialog) CreateState() m.State { return &addDialogState{} }

type addDialogState struct {
	m.StateOf[*AddDialog]
	file, name, dns *m.TextEditingController
	// busy says that the add, or the file chooser, runs: the buttons wait.
	busy bool
	// problem is the error of the last add, as a sentence; err is the error itself.
	problem string
	err     error
}

// InitState makes the controllers of the fields. The hint of the name follows the file.
func (s *addDialogState) InitState() {
	s.file, s.name, s.dns = m.NewTextEditingController(), m.NewTextEditingController(), m.NewTextEditingController()
	s.file.AddListener(func() { s.SetState(func() {}) })
}

// Dispose disposes the controllers.
func (s *addDialogState) Dispose() {
	s.file.Dispose()
	s.name.Dispose()
	s.dns.Dispose()
}

// shownName is the name of a new profile as a message and the hint of the name say it: the name
// given, or the file's name without ".ovpn", as the application makes it.
func shownName(path, name string) string {
	if name = strings.TrimSpace(name); name != "" {
		return sanitize.Display(name, maxShownName)
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	base := filepath.Base(path)
	if strings.HasSuffix(strings.ToLower(base), profileSuffix) {
		base = base[:len(base)-len(profileSuffix)]
	}
	return sanitize.Display(base, maxShownName)
}

// browse opens the file chooser of the desktop, in the folder of the last add, and writes the
// chosen file in the File field.
func (s *addDialogState) browse() {
	if s.busy {
		return
	}
	bc, folder := s.Context(), s.Widget().folder
	s.SetState(func() { s.busy, s.problem, s.err = true, "", nil })
	var res desktop.FilesResult
	s.GoErr(func(ctx context.Context) error {
		var err error
		res, err = desktop.OpenFiles(ctx, bc, desktop.OpenFilesOpts{
			Title:       "Add an OpenVPN profile",
			AcceptLabel: "Choose",
			Filters: []desktop.FileFilter{
				{Name: "OpenVPN profiles (*.ovpn)", Patterns: []string{"*.ovpn", "*.OVPN"}},
				{Name: "All files", Patterns: []string{"*"}},
			},
			CurrentFolder: folder,
		})
		return err
	}, func(err error) {
		s.SetState(func() {
			s.busy = false
			switch {
			case err != nil:
				s.problem, s.err = "Error: "+app.Explain(err), err
			case !res.Cancelled && len(res.Paths) > 0:
				s.file.SetText(res.Paths[0])
			}
		})
	})
}

// submit adds the profile, with its scripts or, after the question, without them.
func (s *addDialogState) submit(withoutScripts bool) {
	if s.busy {
		return
	}
	path, name, dns := strings.TrimSpace(s.file.Text()), strings.TrimSpace(s.name.Text()), strings.TrimSpace(s.dns.Text())
	if path == "" {
		s.SetState(func() { s.problem, s.err = noFile, nil })
		return
	}
	add := s.Widget().add
	s.SetState(func() { s.busy, s.problem, s.err = true, "", nil })
	var id string
	s.GoErr(func(ctx context.Context) error {
		var err error
		id, err = add(ctx, path, name, dns, withoutScripts)
		return err
	}, func(err error) {
		options, runsScripts := app.IsRunsScripts(err)
		s.SetState(func() {
			s.busy = false
			if err != nil && !runsScripts {
				s.problem, s.err = "Error: "+app.Explain(err), err
			}
		})
		switch {
		case runsScripts:
			s.askScripts(options)
		case err == nil:
			m.NavigatorPop(s.Context(), AddResult{ID: id, Name: shownName(path, name)})
		}
	})
}

// askScripts asks whether to add a profile that runs scripts without them (docs/SPEC.md §6.2).
func (s *addDialogState) askScripts(options string) {
	answer := ask(s.Context(), "This profile runs scripts ("+options+"). Tube never runs them, and sets the DNS of the application itself. Add it without them?", "Add without them")
	s.Go(func(ctx context.Context) {
		select {
		case yes := <-answer:
			if yes {
				// Back on the UI goroutine, where a command may be started.
				s.SetState(func() { s.submit(true) })
			}
		case <-ctx.Done():
		}
	})
}

// Build builds the dialog.
func (s *addDialogState) Build(bc m.BuildContext) m.Widget {
	enabled := m.Some(!s.busy)
	nameHint := shownName(s.file.Text(), "")
	if nameHint == "" {
		nameHint = "the name of the file"
	}
	gap := m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(16.0)})
	fields := []m.Widget{
		m.NewRow([]m.Widget{
			m.NewExpanded(m.NewTextField(m.TextFieldOpts{
				Key: m.NewValueKey(keyAddFile), Controller: s.file, Autofocus: true, Enabled: enabled,
				Decoration:  &m.InputDecoration{LabelText: m.Some("File"), HintText: m.Some("~/Downloads/work.ovpn"), FloatingLabelBehavior: m.FloatingLabelBehaviorAlways},
				OnSubmitted: func(string) { s.submit(false) },
			})),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewOutlinedButton(s.unlessBusy(s.browse), m.NewText("Browse…"), m.OutlinedButtonOpts{Key: m.NewValueKey(keyAddBrowse)}),
		}),
		gap,
		m.NewTextField(m.TextFieldOpts{
			Key: m.NewValueKey(keyAddName), Controller: s.name, Enabled: enabled,
			Decoration:  &m.InputDecoration{LabelText: m.Some("Name"), HintText: m.Some(nameHint), FloatingLabelBehavior: m.FloatingLabelBehaviorAlways},
			OnSubmitted: func(string) { s.submit(false) },
		}),
		gap,
		m.NewTextField(m.TextFieldOpts{
			Key: m.NewValueKey(keyAddDNS), Controller: s.dns, Enabled: enabled,
			Decoration:  &m.InputDecoration{LabelText: m.Some("DNS servers"), HintText: m.Some(dnsHint), FloatingLabelBehavior: m.FloatingLabelBehaviorAlways},
			OnSubmitted: func(string) { s.submit(false) },
		}),
	}
	if s.problem != "" {
		fields = append(fields, NewNotice(s.problem, true))
	}
	return m.NewAlertDialog(m.AlertDialogOpts{
		Title:   m.NewText("Add a profile"),
		Content: m.NewSizedBox(m.NewColumn(fields, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin}), m.SizedBoxOpts{Width: m.Some(560.0)}),
		Actions: []m.Widget{
			m.NewTextButton(func() { m.NavigatorPop(bc) }, m.NewText("Cancel"), m.TextButtonOpts{Key: m.NewValueKey(keyAddCancel)}),
			m.NewFilledButton(s.unlessBusy(func() { s.submit(false) }), m.NewText("Add"), m.FilledButtonOpts{Key: m.NewValueKey(keyAddSubmit)}),
		},
	})
}

// unlessBusy is the function of a button, or none while the dialog waits.
func (s *addDialogState) unlessBusy(fn func()) func() {
	if s.busy {
		return nil
	}
	return fn
}
