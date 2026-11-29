// SPDX-License-Identifier: GPL-2.0-only

package launchers

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/tube/internal/core/deskapps"
	"github.com/rm4n0s/tube/internal/core/sanitize"
)

// The Tags of the errors of a name.
const (
	// TagLauncherNameInvalid is the Tag of a launcher name that is not one.
	TagLauncherNameInvalid = "LauncherNameInvalid"
	// TagLauncherMenuNameInvalid is the Tag of a menu name that is not one.
	TagLauncherMenuNameInvalid = "LauncherMenuNameInvalid"
)

// The limits of the names (docs/SPEC.md §21.1).
const (
	// MaxNameLen is the longest launcher name.
	MaxNameLen = 64
	// MaxMenuNameLen is the longest menu name, in characters.
	MaxMenuNameLen = 100
)

// menuSuffix ends the default menu name of a launcher.
const menuSuffix = " (Tube)"

// namePrefix begins the default launcher name.
const namePrefix = "tube-"

// launcherName is the form of a launcher name, but for the two hyphens in a row.
var launcherName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// CheckName says whether name is a launcher name (docs/SPEC.md §21.1): only a-z, 0-9 and the
// hyphen, 1 to 64 characters, a letter or a digit first, and no two hyphens in a row. It is the
// name of the launcher's files, and it is written into their first lines.
func CheckName(name string) error {
	if !launcherName.MatchString(name) || strings.Contains(name, "--") {
		return errors.New(TagLauncherNameInvalid,
			"a launcher name has only the letters a to z, digits and single hyphens, begins with a letter or a digit, and has at most 64 characters",
			"name", sanitize.Display(name, 2*MaxNameLen))
	}
	return nil
}

// DefaultName is the launcher name that gtube proposes for an application: "tube-" and the name
// of its program, in lower case, with every run of other characters made one hyphen. For a
// Flatpak application, whose program is flatpak, the name is the last part of its ID
// ("tube-firefox" for org.mozilla.firefox). When taken says that the name is in use, "-2", "-3"
// and so on is added.
func DefaultName(app deskapps.App, taken func(string) bool) string {
	source := app.ProgramName
	if app.Flatpak != "" {
		source = app.Flatpak[strings.LastIndexByte(app.Flatpak, '.')+1:]
	}
	var b strings.Builder
	hyphen := false
	for _, r := range strings.ToLower(source) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if hyphen && b.Len() > 0 {
				b.WriteByte('-')
			}
			hyphen = false
			b.WriteRune(r)
			continue
		}
		hyphen = true
	}
	slug := b.String()
	if slug == "" {
		slug = "app"
	}
	// Room for a number at the end.
	base := strings.TrimRight((namePrefix + slug)[:min(len(namePrefix+slug), MaxNameLen-5)], "-")
	name := base
	for n := 2; taken != nil && taken(name); n++ {
		name = base + "-" + strconv.Itoa(n)
	}
	return name
}

// CheckMenuName says whether name can be the name of a launcher in the menu (docs/SPEC.md
// §21.1): 1 to 100 characters, not only spaces, and nothing that a menu could not show as it is
// (a control character, a character that turns the text around, invalid UTF-8).
func CheckMenuName(name string) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > MaxMenuNameLen || name != sanitize.Display(name, MaxMenuNameLen) {
		return errors.New(TagLauncherMenuNameInvalid, "the name in the menu has 1 to 100 characters, and no character that cannot be shown",
			"name", sanitize.Display(name, MaxMenuNameLen))
	}
	return nil
}

// DefaultMenuName is the menu name that gtube proposes for an application: its name and
// " (Tube)". A name that is too long is cut, so that the result is a menu name.
func DefaultMenuName(app deskapps.App) string {
	name := strings.TrimSpace(app.Name)
	if name == "" {
		name = app.ProgramName
	}
	room := MaxMenuNameLen - utf8.RuneCountInString(menuSuffix)
	if runes := []rune(name); len(runes) > room {
		name = strings.TrimSpace(string(runes[:room]))
	}
	return name + menuSuffix
}
