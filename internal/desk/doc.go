// SPDX-License-Identifier: GPL-2.0-only

// Package desk is the application behind gtube's menu window (docs/SPEC.md §21): it finds the
// applications of the desktop, and makes, lists and removes the launchers that run them through
// Tube. It is the sibling of internal/app: it owns the objects of the core (deskapps, icons,
// launchers) and gives the window snapshots, commands and change events. It imports no UI
// library, so it is tested without a window.
//
// Everything that a snapshot holds is safe to draw: what comes from a desktop entry passed
// sanitize.Display in deskapps, and what comes from a record passes it here. A picture that the
// desk gives was cleaned by icons. The desk reads the environment once, when it is opened, and
// runs nothing.
package desk
