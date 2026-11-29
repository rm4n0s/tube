// SPDX-License-Identifier: GPL-2.0-only

// Package desktopentry reads and writes .desktop files by the freedesktop Desktop Entry
// Specification: groups, localized keys, value escapes, and the quoting and field codes of the
// Exec key (docs/SPEC.md §21.2, §21.4). It is taken from Jailcat (NOTICE).
//
// A desktop entry of the machine is hostile text: Parse reads at most MaxFileBytes of it, and what
// an error says of it has passed sanitize.Display. A value that cannot be written by the rules of
// the specification is an error (TagDesktopEntryValueInvalid), never dropped or trimmed.
package desktopentry
