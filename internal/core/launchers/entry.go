// SPDX-License-Identifier: GPL-2.0-only

package launchers

import (
	"regexp"
	"strings"

	"github.com/rm4n0s/tube/internal/core/deskapps"
	"github.com/rm4n0s/tube/internal/core/desktopentry"
)

// actionID is an identifier of a desktop action that can be the name of a group and an item of
// the Actions key.
var actionID = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

// Spec is what the user chose for a launcher (docs/SPEC.md §21.4, §21.6).
type Spec struct {
	// Name is the launcher name: the name of the launcher's files.
	Name string
	// MenuName is the name that the menu shows.
	MenuName string
	// InMenu says that the launcher gets a desktop entry and an icon.
	InMenu bool
	// InBin says that the launcher's program is in the user's folder of programs; without it,
	// the program is in the launcher's folder of Tube's configuration.
	InBin bool
	// Gtube is the absolute path of the gtube that the launcher runs.
	Gtube string
}

// Entry makes the desktop entry of a launcher (docs/SPEC.md §21.4). program is the path of the
// launcher's program, which Exec runs with the field code of the application's own Exec. From
// the application's entry come the comment, the generic name, the categories, the keywords and
// StartupNotify; Terminal is always false; MimeType and DBusActivatable are never copied. An
// action of the application that runs the same program is copied with its Exec made the
// launcher, the action's arguments and its field code. A program of PATH without an entry gets
// Categories=Utility. StartupWMClass is the application's, else its ID without ".desktop", else
// the name of its program. A value that cannot be written is an error of desktopentry
// (DesktopEntryValueInvalid), never dropped.
func Entry(spec Spec, app deskapps.App, program string) (*desktopentry.Entry, error) {
	if err := CheckName(spec.Name); err != nil {
		return nil, err
	}
	if err := CheckMenuName(spec.MenuName); err != nil {
		return nil, err
	}
	exec, err := desktopentry.JoinExec([]string{program}, app.FieldCodes...)
	if err != nil {
		return nil, err
	}
	categories := app.Categories
	if app.Kind == deskapps.KindProgram && len(categories) == 0 {
		categories = []string{"Utility"}
	}
	class := app.StartupWMClass
	if class == "" && app.Kind == deskapps.KindDesktop {
		class = strings.TrimSuffix(app.ID, ".desktop")
	}
	if class == "" {
		class = app.ProgramName
	}
	var actions []deskapps.Action
	var ids []string
	for _, a := range app.Actions {
		if a.SameProgram && actionID.MatchString(a.ID) && strings.TrimSpace(a.Name) != "" {
			actions = append(actions, a)
			ids = append(ids, a.ID)
		}
	}

	e := desktopentry.NewEntry()
	main := e.Group(desktopentry.MainGroup)
	steps := []func() error{
		func() error { return main.Comment(generated) },
		func() error { return main.Comment(markPrefix + spec.Name) },
		func() error { return main.Set("Type", "Application") },
		func() error { return main.Set("Name", spec.MenuName) },
		optional(main, "GenericName", app.GenericName),
		optional(main, "Comment", app.Comment),
		func() error { return main.Set("Exec", exec) },
		func() error { return main.Set("Icon", spec.Name) },
		list(main, "Categories", categories),
		list(main, "Keywords", app.Keywords),
		func() error { return main.SetBool("Terminal", false) },
	}
	if app.HasStartupNotify {
		steps = append(steps, func() error { return main.SetBool("StartupNotify", app.StartupNotify) })
	}
	steps = append(steps,
		func() error { return main.Set("StartupWMClass", class) },
		list(main, "Actions", ids),
		func() error { return main.Set(deskapps.LauncherKey, spec.Name) },
	)
	for _, a := range actions {
		exec, err := desktopentry.JoinExec(append([]string{program}, a.Args...), a.FieldCodes...)
		if err != nil {
			return nil, err
		}
		group := e.Group(desktopentry.ActionGroupPrefix + a.ID)
		steps = append(steps,
			func() error { return group.Set("Name", a.Name) },
			func() error { return group.Set("Exec", exec) },
		)
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}
	return e, nil
}

// optional sets a key when its value is not empty.
func optional(g *desktopentry.Group, key, value string) func() error {
	return func() error {
		if value == "" {
			return nil
		}
		return g.Set(key, value)
	}
}

// list sets a key that holds a list when the list has items.
func list(g *desktopentry.Group, key string, items []string) func() error {
	return func() error {
		if len(items) == 0 {
			return nil
		}
		return g.SetStrings(key, items)
	}
}
