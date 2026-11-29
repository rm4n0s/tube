// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	m "github.com/rm4n0s/glutter/material"
)

// The keys of the two buttons of a question, for the tests.
const (
	keyQuestionYes    = "question.yes"
	keyQuestionCancel = "question.cancel"
)

// ask opens a dialog with a question and two buttons: the answer, which is what will be done
// ("Delete"), and Cancel. The channel gets true for the answer; it gets false, or is closed
// with nothing, when the user cancelled or closed the dialog.
func ask(bc m.BuildContext, text, yes string) <-chan bool {
	return m.ShowDialog[bool](bc, func(dbc m.BuildContext) m.Widget {
		return m.NewAlertDialog(m.AlertDialogOpts{
			Content: m.NewText(text),
			Actions: []m.Widget{
				m.NewTextButton(func() { m.NavigatorPop(dbc, false) }, m.NewText("Cancel"), m.TextButtonOpts{Key: m.NewValueKey(keyQuestionCancel)}),
				m.NewFilledButton(func() { m.NavigatorPop(dbc, true) }, m.NewText(yes), m.FilledButtonOpts{Key: m.NewValueKey(keyQuestionYes)}),
			},
		})
	})
}
