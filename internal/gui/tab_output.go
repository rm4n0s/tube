// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"github.com/rm4n0s/glutter/foundation"
	m "github.com/rm4n0s/glutter/material"
)

// The keys of the widgets of the Output tab, for the tests.
const (
	keyOutputList  = "output.list"
	keyOutputField = "output.field"
	keyOutputSend  = "output.send"
	keyOutputCtrlC = "output.ctrl-c"
)

const (
	// outputLineHeight is the height of a line of the output.
	outputLineHeight = 20.0
	// ctrlC is the key that stops most programs, as a terminal sends it.
	ctrlC = 3
)

// Output is what the Output tab reads the application's output from: app.Application has it.
type Output interface {
	// OutputLen is the number of the first line that is kept, and of the line after the last.
	OutputLen() (first, end int)
	// OutputRange are the lines from..to, as plain text that is safe to draw.
	OutputRange(from, to int) []string
}

// OutputTab shows the last lines that the application printed, and writes to its terminal
// (docs/SPEC.md §13.9, §20.4). The lines are the plain ones that the core made: nothing that
// the application prints is read as markup. The newest line is at the bottom, and the list
// stays there until the user scrolls up.
type OutputTab struct {
	m.StatefulWidget
	output Output
	name   string
	// running says that the application still runs: after it ended, nothing is written.
	running bool
	// version changes with every change of the output, so that the tab is built again.
	version int
	input   func(p []byte)
}

// NewOutputTab creates the tab over the output of the application called name; input writes to
// the application's terminal.
func NewOutputTab(output Output, name string, running bool, version int, input func(p []byte), opts ...m.WidgetOpts) *OutputTab {
	return &OutputTab{
		StatefulWidget: m.NewStatefulWidgetBase(opts...), output: output, name: name, running: running, version: version, input: input,
	}
}

// CreateState creates the state of the tab.
func (t *OutputTab) CreateState() m.State { return &outputState{} }

type outputState struct {
	m.StateOf[*OutputTab]
	field  *m.TextEditingController
	scroll m.ScrollController
}

// InitState makes the controllers.
func (s *outputState) InitState() {
	s.field = m.NewTextEditingController()
	s.scroll = m.NewScrollController()
}

// Dispose disposes the controllers.
func (s *outputState) Dispose() {
	s.field.Dispose()
	s.scroll.Dispose()
}

// send writes the text of the field and a carriage return to the application's terminal, as
// Enter does in a terminal.
func (s *outputState) send() {
	w := s.Widget()
	if !w.running {
		return
	}
	w.input([]byte(s.field.Text() + "\r"))
	s.field.Clear()
}

// interrupt writes Ctrl-C to the application's terminal.
func (s *outputState) interrupt() {
	if w := s.Widget(); w.running {
		w.input([]byte{ctrlC})
	}
}

// Build builds the tab.
func (s *outputState) Build(bc m.BuildContext) m.Widget {
	w := s.Widget()
	theme, colors := m.ThemeOf(bc), colorsOf(bc)
	first, end := w.output.OutputLen()
	mono := theme.TextTheme.BodyMedium.CopyWith(m.TextStyleCopy{FontFamilyFallback: []string{"monospace"}})
	var list m.Widget
	if end <= first {
		list = m.NewCenter(m.NewText(w.name+" has printed nothing yet.", m.TextOpts{Style: theme.TextTheme.BodyMedium.CopyWith(m.TextStyleCopy{Color: m.Some(colors.Dim)})}))
	} else {
		// The list is reversed: its item 0 is the newest line, at the bottom, where the list
		// rests. A line keeps its place when new ones come while the user reads further up: the
		// key of a line is its number.
		index := func(key foundation.Key) m.Opt[int] {
			if k, ok := key.(foundation.ValueKey[int]); ok && k.Value() >= first && k.Value() < end {
				return m.Some(end - 1 - k.Value())
			}
			return m.None[int]()
		}
		output := w.output
		list = m.NewScrollbar(m.NewListViewBuilder(func(bc m.BuildContext, i int) m.Widget {
			n := end - 1 - i
			line := ""
			if lines := output.OutputRange(n, n+1); len(lines) == 1 {
				line = lines[0]
			}
			return m.NewSizedBox(m.NewText(line, m.TextOpts{Style: mono, MaxLines: m.Some(1), SoftWrap: m.Some(false), Overflow: m.TextOverflowClip}),
				m.SizedBoxOpts{Key: foundation.NewValueKey(n), Height: m.Some(outputLineHeight)})
		}, m.ListViewOpts{
			Key: m.NewValueKey(keyOutputList), Reverse: true, Controller: s.scroll, ItemCount: m.Some(end - first),
			Padding: m.NewEdgeInsetsSymmetric(8, 16), FindChildIndexCallback: index, MaintainVisibleContentPosition: true,
		}), m.ScrollbarOpts{Controller: s.scroll})
	}
	hint := "Type for " + w.name
	if !w.running {
		hint = w.name + " has ended"
	}
	var send, interrupt func()
	if w.running {
		send, interrupt = s.send, s.interrupt
	}
	return m.NewColumn([]m.Widget{
		m.NewExpanded(list),
		m.NewDivider(m.DividerOpts{Height: m.Some(1.0)}),
		m.NewPadding(m.NewEdgeInsetsFromLTRB(16, 8, 16, 8), m.NewRow([]m.Widget{
			m.NewExpanded(m.NewTextField(m.TextFieldOpts{
				Key: m.NewValueKey(keyOutputField), Controller: s.field, Enabled: m.Some(w.running),
				Decoration:  &m.InputDecoration{HintText: m.Some(hint), IsDense: m.Some(true)},
				OnSubmitted: func(string) { s.send() },
			})),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
			m.NewFilledButtonTonal(send, m.NewText("Send"), m.FilledButtonOpts{Key: m.NewValueKey(keyOutputSend)}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(8.0)}),
			m.NewOutlinedButton(interrupt, m.NewText("Ctrl-C"), m.OutlinedButtonOpts{Key: m.NewValueKey(keyOutputCtrlC)}),
		})),
	})
}
