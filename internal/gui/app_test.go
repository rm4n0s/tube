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
		// A Flatpak application is named by its ID: flatpak is the first word of them all.
		{"with a Flatpak application", []string{"/usr/bin/flatpak", "run", "--branch=stable", "org.example.Boxed", "--new"}, "Select a VPN for org.example.Boxed"},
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

func TestWindowTitle(t *testing.T) {
	tests := []struct {
		target []string
		want   string
	}{
		{nil, "Tube"},
		{[]string{"firefox", "https://example.com"}, "Tube: firefox"},
		{[]string{"/usr/bin/flatpak", "run", "org.example.Boxed"}, "Tube: org.example.Boxed"},
	}
	for _, tt := range tests {
		if got := windowTitle(tt.target); got != tt.want {
			t.Errorf("windowTitle(%q) = %q, want %q", tt.target, got, tt.want)
		}
	}
}
