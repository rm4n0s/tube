// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"testing"

	"github.com/rm4n0s/tube/internal/app/apptest"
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
			w := open(t, fake, fake)
			if !w.has(tt.want) {
				t.Errorf("the window does not say %q", tt.want)
			}
			if !w.has("Tube") {
				t.Error("the window does not say Tube")
			}
		})
	}
}
