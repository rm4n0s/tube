// SPDX-License-Identifier: GPL-2.0-only

package desk

import "context"

// Desktop is the desk as gtube's menu window uses it (docs/SPEC.md §21.6): the Desk, or the
// fake of desktest. Snapshot, Search, Defaults and Subscribe read memory only and are called on
// the UI goroutine; the others read or write files and are called off it.
type Desktop interface {
	// Scan looks for the applications and reads the launchers again; it replaces the list.
	Scan(ctx context.Context) error
	// Snapshot is what the window draws from.
	Snapshot() Snapshot
	// Search gives the applications that the list shows for a text, a filter and the mark
	// "Show hidden applications" (docs/SPEC.md §21.3).
	Search(text string, filter Filter, hidden bool) []App
	// Icon is the application's own icon, for the list.
	Icon(ctx context.Context, appID string) (Icon, error)
	// InstalledIcon is the icon of a launcher as it is installed, for the list of launchers.
	InstalledIcon(ctx context.Context, name string) (Icon, error)
	// LauncherIcon is the icon of a launcher as it will be installed, and why it is a letter
	// when it is one.
	LauncherIcon(ctx context.Context, appID, name, menuName string) (icon Icon, note string, err error)
	// Defaults are the launcher name and the menu name that the fields start with.
	Defaults(appID string) (name, menuName string)
	// Install installs a launcher for an application, or installs it again (an update).
	Install(ctx context.Context, appID string, spec Spec) error
	// Remove removes a launcher, and gives the files that it left because they are no longer
	// gtube's.
	Remove(ctx context.Context, name string) (left []string, err error)
	// Open starts the application through Tube, as its launcher does, and does not wait for it.
	Open(ctx context.Context, appID string) error
	// Subscribe calls f after every change of the applications or the launchers, on the
	// goroutine that made the change; cancel ends it.
	Subscribe(f func()) (cancel func())
}

var _ Desktop = (*Desk)(nil)
