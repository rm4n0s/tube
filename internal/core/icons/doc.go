// SPDX-License-Identifier: GPL-2.0-only

// Package icons finds the icon of an application by the Icon Theme Specification and writes the
// icon of a launcher: the application's icon, or a letter when it has none that can be used,
// with Tube's logo over its lower right corner (docs/SPEC.md §21.5). It is taken from Jailcat
// (NOTICE).
//
// The icon is an SVG written as text; nothing is rasterized. An icon of the machine is hostile:
// its size is bounded, and of an SVG only what draws is kept (no script, no event attribute, no
// reference that leaves the file).
package icons
