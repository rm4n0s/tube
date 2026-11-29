// SPDX-License-Identifier: GPL-2.0-only

// Package deskapps finds the applications that gtube can put in the menu (docs/SPEC.md §21.2,
// §21.3): the desktop entries of the application menu and the programs of PATH, and searches
// them. It is taken from Jailcat's apps and xdg packages (NOTICE), without what is firejail's.
//
// It reads files and never runs anything. Everything it reads is hostile text: a desktop entry
// is at most desktopentry.MaxFileBytes, the numbers of entries and programs are bounded, and
// every text of an App that a window draws has passed sanitize.Display.
package deskapps
