// SPDX-License-Identifier: GPL-2.0-only

package deskapps

import (
	"sort"
	"strings"
)

// Filter narrows the applications that a search looks at (docs/SPEC.md §21.3).
type Filter uint8

const (
	// FilterAll keeps every application.
	FilterAll Filter = iota
	// FilterMenu keeps the applications with a desktop entry.
	FilterMenu
	// FilterPrograms keeps the programs of PATH.
	FilterPrograms
)

// Search returns the applications that pass the filter and match the text, in a new slice
// (docs/SPEC.md §21.3). An application whose entry has NoDisplay is left out unless showHidden.
// The text, without the spaces around it, matches the name, the generic name, the keywords, the
// program's name and the program's path, without case, by substring. The applications whose
// name begins with the text come first; without a text the applications of the menu come before
// the programs. Within each, the order of apps stays, which Scan sorted by name.
func Search(apps []App, text string, filter Filter, showHidden bool) []App {
	q := strings.ToLower(strings.TrimSpace(text))
	out := []App{}
	for _, a := range apps {
		if (a.NoDisplay && !showHidden) || !passes(a, filter) || !matches(a, q) {
			continue
		}
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if q == "" {
			return out[i].Kind == KindDesktop && out[j].Kind != KindDesktop
		}
		return nameBegins(out[i], q) && !nameBegins(out[j], q)
	})
	return out
}

// passes says whether an application is one that the filter keeps.
func passes(a App, filter Filter) bool {
	switch filter {
	case FilterMenu:
		return a.Kind == KindDesktop
	case FilterPrograms:
		return a.Kind == KindProgram
	}
	return true
}

// matches says whether the text q, in lower case, is in a field of the application.
func matches(a App, q string) bool {
	if q == "" {
		return true
	}
	fields := append([]string{a.Name, a.GenericName, a.ProgramName, a.Program, a.Flatpak}, a.Keywords...)
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

// nameBegins says whether the application's name begins with the text q, in lower case.
func nameBegins(a App, q string) bool {
	return strings.HasPrefix(strings.ToLower(a.Name), q)
}
