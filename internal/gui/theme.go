// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
)

// seed is Tube's violet, the color of the TUI's name and of the logo's background: the color
// scheme of the windows is made from it (docs/SPEC.md §20.2).
var seed = ui.NewColor(0xFF6D3FD6)

// Colors are the colors that say something, as in the TUI (docs/SPEC.md §13.1, §20.2). Color is
// only an addition: what a color says is always also a word or a sign.
type Colors struct {
	// Good is what is well: connected, in use.
	Good ui.Color
	// Attention is what needs it: connecting again, a password.
	Attention ui.Color
	// Bad is an error, and "no network".
	Bad ui.Color
	// Sent is what went to the VPN, and a server.
	Sent ui.Color
	// Received is what came from the VPN.
	Received ui.Color
	// Dim is what matters less.
	Dim ui.Color
}

// The colors of the TUI, for a light and for a dark window.
var (
	lightColors = Colors{
		Good: ui.NewColor(0xFF1A7F37), Attention: ui.NewColor(0xFF9A6700), Bad: ui.NewColor(0xFFCF222E),
		Sent: ui.NewColor(0xFF0969DA), Received: ui.NewColor(0xFF1A7F37), Dim: ui.NewColor(0xFF6E7781),
	}
	darkColors = Colors{
		Good: ui.NewColor(0xFF7BD88F), Attention: ui.NewColor(0xFFF5C768), Bad: ui.NewColor(0xFFFF6B7F),
		Sent: ui.NewColor(0xFF7AA2F7), Received: ui.NewColor(0xFF7BD88F), Dim: ui.NewColor(0xFF8389A3),
	}
)

// colorsOf are the colors for the theme of the context.
func colorsOf(bc m.BuildContext) Colors {
	if m.ThemeOf(bc).ColorScheme.Brightness() == ui.BrightnessDark {
		return darkColors
	}
	return lightColors
}

// themeOf is the Material 3 theme of the windows, light or dark.
func themeOf(brightness ui.Brightness) *m.ThemeData {
	return m.NewThemeData(m.ThemeDataOpts{ColorSchemeSeed: m.Some(seed), Brightness: brightness})
}
