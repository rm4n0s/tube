// SPDX-License-Identifier: GPL-2.0-only

// Package assets holds the files that are built into the programs: Tube's logo, as the icon of
// gtube's tray (docs/SPEC.md §20.5) and as the badge on the icon of a launcher (§21.5). It imports
// nothing of Tube.
package assets

import _ "embed" // the files below are built in

//go:embed tray.png
var trayPNG []byte

// TrayIcon is Tube's logo as a PNG image of 64 by 64 pixels: the icon of gtube in the tray of
// the desktop. The bytes are a copy: the caller may change them.
func TrayIcon() []byte {
	return append([]byte(nil), trayPNG...)
}

//go:embed badge.svg
var badgeSVG []byte

// Badge is Tube's logo for the corner of an icon, as an SVG of 64 by 64: the drawing of the logo
// in a circle with a white rim. Its ids begin with "tube-badge-". The bytes are a copy: the
// caller may change them.
func Badge() []byte {
	return append([]byte(nil), badgeSVG...)
}
