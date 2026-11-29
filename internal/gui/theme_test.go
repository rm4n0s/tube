// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"testing"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/tube/internal/gui/guitest"
)

func TestTheColorsFollowTheTheme(t *testing.T) {
	tests := []struct {
		name       string
		brightness ui.Brightness
		want       Colors
	}{
		{"light", ui.BrightnessLight, lightColors},
		{"dark", ui.BrightnessDark, darkColors},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts, _ := guitest.New(t)
			var got Colors
			ts.PumpWidget(m.NewMaterialApp(m.MaterialAppOpts{
				Theme: themeOf(tt.brightness),
				Home: m.NewBuilder(func(bc m.BuildContext) m.Widget {
					got = colorsOf(bc)
					return m.NewSizedBox(nil)
				}),
			}))
			if got != tt.want {
				t.Errorf("the colors are %+v, want %+v", got, tt.want)
			}
			if got.Good == got.Bad || got.Attention == got.Bad {
				t.Error("two colors that say different things are the same")
			}
		})
	}
}
