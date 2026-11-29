// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

// Package guitest is the support of the tests of gtube's windows: a gluttertest.Tester as the
// windows of gtube need it (docs/SPEC.md §16.7).
package guitest

import (
	"testing"
	"time"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
)

// Size is the size of gtube's window in the tests and in the golden images.
var Size = m.Size{Width: 1000, Height: 700}

// New makes a tester with a view of Size, and the fake desktop of the test: every test has one,
// so that nothing of gtube ever asks the desktop of the machine (its session bus) for a tray, a
// notification or a file chooser. gtube is for Linux only, and so are its tests: a test on
// another target platform would lay the widgets out for a phone.
func New(t *testing.T, opts ...gluttertest.Opts) (*gluttertest.Tester, *gluttertest.FakeDesktop) {
	t.Helper()
	if p := foundation.DefaultTargetPlatform(); p != foundation.TargetPlatformLinux {
		t.Fatalf("the target platform of the test is %v, not Linux", p)
	}
	o := gluttertest.Opts{}
	if len(opts) > 0 {
		o = opts[0]
	}
	if o.Size == (m.Size{}) {
		o.Size = Size
	}
	ts := gluttertest.New(t, o)
	return ts, ts.FakeDesktop()
}

// Until pumps frames until done says so: what a goroutine of a state hands to the UI goroutine
// arrives between two frames. It fails the test after ten seconds: far more than any of it
// takes, also under the race detector on a machine that is busy.
func Until(t *testing.T, ts *gluttertest.Tester, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		ts.Pump(10 * time.Millisecond)
		if done() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s did not come", what)
		}
		time.Sleep(time.Millisecond)
	}
}
