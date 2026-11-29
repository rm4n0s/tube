// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"testing"

	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/tube/internal/gui/guitest"
)

// sentence is an error before the window, as app.Explain says it.
const sentence = `There is no program called "firefoxx". (SandboxProgramNotFound)`

func TestTheErrorWindow(t *testing.T) {
	ts, _ := guitest.New(t, gluttertest.Opts{Size: m.Size{Width: 560, Height: 240}})
	ts.PumpWidget(NewErrorApp(sentence))
	for _, want := range []string{"Tube could not start", "Error: " + sentence, "Close"} {
		if !ts.Exists(gluttertest.ByText(want)) {
			t.Errorf("the window does not show %q", want)
		}
	}
	ts.MatchesGolden("error-window")
	if n := ts.ExitRequests(); n != 0 {
		t.Fatalf("%d exit requests before Close", n)
	}
	ts.Tap(key(keyErrorClose))
	ts.Pump()
	if n := ts.ExitRequests(); n != 1 {
		t.Errorf("%d exit requests after Close, want 1", n)
	}
}
