// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"context"
	"strings"

	"github.com/rm4n0s/tube/internal/app"

	m "github.com/rm4n0s/glutter/material"
)

// The keys of the widgets of the dialog of one field, for the tests.
const (
	keyFieldText   = "field.text"
	keyFieldSave   = "field.save"
	keyFieldCancel = "field.cancel"
)

// FieldDialog changes one text of a profile: its name, its user name, its DNS servers
// (docs/SPEC.md §20.3). Save runs the change; an error of it stays in the dialog. The dialog
// closes with true when the change was made.
type FieldDialog struct {
	m.StatefulWidget
	title, label, hint, value string
	save                      func(ctx context.Context, value string) error
}

// FieldDialogOpts are the optional parameters of NewFieldDialog.
type FieldDialogOpts struct {
	Key m.Key
	// Hint is what the field says while it is empty.
	Hint string
	// Value is the text that the field starts with.
	Value string
}

// NewFieldDialog creates the dialog with its title, the label of its field, and the change that
// Save makes with the text of the field.
func NewFieldDialog(title, label string, save func(ctx context.Context, value string) error, opts ...FieldDialogOpts) *FieldDialog {
	var o FieldDialogOpts
	if len(opts) > 0 {
		o = opts[0]
	}
	return &FieldDialog{
		StatefulWidget: m.NewStatefulWidgetBase(m.WidgetOpts{Key: o.Key}),
		title:          title, label: label, hint: o.Hint, value: o.Value, save: save,
	}
}

// CreateState creates the state of the dialog.
func (d *FieldDialog) CreateState() m.State { return &fieldDialogState{} }

type fieldDialogState struct {
	m.StateOf[*FieldDialog]
	field *m.TextEditingController
	busy  bool
	// problem is the error of the last save, as a sentence; err is the error itself.
	problem string
	err     error
}

// InitState fills the field with the value that is changed.
func (s *fieldDialogState) InitState() { s.field = m.NewTextEditingController(s.Widget().value) }

// Dispose disposes the controller.
func (s *fieldDialogState) Dispose() { s.field.Dispose() }

// submit saves the text of the field and closes the dialog when that worked.
func (s *fieldDialogState) submit() {
	if s.busy {
		return
	}
	save, value := s.Widget().save, strings.TrimSpace(s.field.Text())
	s.SetState(func() { s.busy, s.problem, s.err = true, "", nil })
	s.GoErr(func(ctx context.Context) error {
		return save(ctx, value)
	}, func(err error) {
		s.SetState(func() {
			s.busy = false
			if err != nil {
				s.problem, s.err = "Error: "+app.Explain(err), err
			}
		})
		if err == nil {
			m.NavigatorPop(s.Context(), true)
		}
	})
}

// Build builds the dialog.
func (s *fieldDialogState) Build(bc m.BuildContext) m.Widget {
	w := s.Widget()
	decoration := &m.InputDecoration{LabelText: m.Some(w.label)}
	if w.hint != "" {
		// The hint is shown also while the field has no focus.
		decoration.HintText, decoration.FloatingLabelBehavior = m.Some(w.hint), m.FloatingLabelBehaviorAlways
	}
	content := []m.Widget{m.NewTextField(m.TextFieldOpts{
		Key: m.NewValueKey(keyFieldText), Controller: s.field, Autofocus: true, Enabled: m.Some(!s.busy),
		Decoration: decoration, OnSubmitted: func(string) { s.submit() },
	})}
	if s.problem != "" {
		content = append(content, NewNotice(s.problem, true))
	}
	var save func()
	if !s.busy {
		save = s.submit
	}
	return m.NewAlertDialog(m.AlertDialogOpts{
		Title:   m.NewText(w.title),
		Content: m.NewSizedBox(m.NewColumn(content, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin}), m.SizedBoxOpts{Width: m.Some(480.0)}),
		Actions: []m.Widget{
			m.NewTextButton(func() { m.NavigatorPop(bc, false) }, m.NewText("Cancel"), m.TextButtonOpts{Key: m.NewValueKey(keyFieldCancel)}),
			m.NewFilledButton(save, m.NewText("Save"), m.FilledButtonOpts{Key: m.NewValueKey(keyFieldSave)}),
		},
	})
}
