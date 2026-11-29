// SPDX-License-Identifier: GPL-2.0-only

// Package launchers installs, lists and removes the launchers of gtube (docs/SPEC.md §21.4): for
// one application a small program that runs "gtube <application>", a desktop entry, an icon, and
// a record of them in Tube's configuration folder.
//
// A launcher holds no secret and no profile. Every value that goes into one of its files is
// escaped by the one function for that format (POSIX single quotes for the program, the rules of
// the Desktop Entry Specification for the entry), and a value that cannot be written is an error.
// gtube never writes over a file that it did not make, and removes only what it made: a file is
// gtube's when its first lines name the launcher.
package launchers
