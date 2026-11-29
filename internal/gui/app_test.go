// SPDX-License-Identifier: GPL-2.0-only

package gui

import (
	"testing"

	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/tube/internal/app/apptest"
	"github.com/rm4n0s/tube/internal/gui/guitest"
)

func TestTheAppShowsWhatItWillDo(t *testing.T) {
	tests := []struct {
		name   string
		target []string
		want   string
	}{
		{"with an application", []string{"firefox", "--private-window"}, "Select a VPN for firefox"},
		{"alone", nil, "Profiles"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.Sample()
			fake.Snap.Target = tt.target
			ts := guitest.New(t)
			ts.PumpWidget(NewApp(fake, nil))
			guitest.Until(t, ts, "what the window will do", func() bool { return ts.Exists(gluttertest.ByText(tt.want)) })
			if !ts.Exists(gluttertest.ByText("Tube")) {
				t.Error("the window does not say Tube")
			}
		})
	}
}

// dark makes the desktop of the test ask for the dark colors.
func dark(ts *gluttertest.Tester) {
	ts.SetPlatformConfiguration(func(c *ui.PlatformConfiguration) { c.PlatformBrightness = ui.BrightnessDark })
}

func TestGoldenHome(t *testing.T) {
	tests := []struct {
		name string
		dark bool
	}{
		{"home", false},
		{"home-dark", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := guitest.New(t)
			if tt.dark {
				dark(ts)
			}
			ts.PumpWidget(NewApp(apptest.Sample(), nil))
			guitest.Until(t, ts, "what the window will do", func() bool { return ts.Exists(gluttertest.ByText("Select a VPN for firefox")) })
			ts.MatchesGolden(tt.name)
		})
	}
}
