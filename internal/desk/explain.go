// SPDX-License-Identifier: GPL-2.0-only

package desk

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/desktopentry"
	"github.com/rm4n0s/tube/internal/core/launchers"
	"github.com/rm4n0s/tube/internal/core/sanitize"
)

// The lengths of the pieces of a sentence.
const (
	maxPiece   = 64
	maxMessage = 300
)

// tagSentence is the sentence of some Tags: a format whose arguments are the values of the
// error's metadata under keys, and the sentence for an error that lacks them.
type tagSentence struct {
	tags    []string
	format  string
	keys    []string
	without string
}

// tagSentences are the sentences of the errors of the menu window (docs/SPEC.md §21.6).
var tagSentences = []tagSentence{
	{
		tags:   []string{launchers.TagLauncherFileExists},
		format: "%q is already there and gtube did not make it. Choose another launcher name.", keys: []string{"path"},
		without: "A file is already there and gtube did not make it. Choose another launcher name.",
	},
	{
		tags:   []string{TagLauncherNameTaken},
		format: "Another launcher is already called %q. Choose another launcher name.", keys: []string{"name"},
		without: "Another launcher already has this name. Choose another launcher name.",
	},
	{
		tags: []string{launchers.TagLauncherNameInvalid},
		format: "A launcher name has only small letters (a to z), digits and hyphens, begins with a letter or a digit, has no two hyphens in a row, and is " +
			strconv.Itoa(launchers.MaxNameLen) + " characters at most.",
	},
	{
		tags:   []string{launchers.TagLauncherMenuNameInvalid},
		format: "The name in the menu is one line of 1 to " + strconv.Itoa(launchers.MaxMenuNameLen) + " characters.",
	},
	{tags: []string{launchers.TagLauncherNowhere}, format: "Put the launcher in the application menu, in the bin folder, or in both."},
	{
		tags:   []string{launchers.TagLauncherUnsupported},
		format: "This application gets no launcher: %s.", keys: []string{"reason"}, without: "This application gets no launcher.",
	},
	{tags: []string{TagDeskAppNotFound}, format: "The application is no longer in the list. Press Refresh."},
	{tags: []string{TagLauncherNotFound}, format: "There is no launcher called %q.", keys: []string{"name"}, without: "The launcher is no longer there."},
	{
		tags:   []string{launchers.TagLauncherWordInvalid, desktopentry.TagDesktopEntryValueInvalid},
		format: "The application's menu entry has a text that cannot be written into a launcher.",
	},
	{
		tags:   []string{launchers.TagLauncherFolderFailed},
		format: "The folder %q cannot be made.", keys: []string{"dir"}, without: "A folder of the launcher cannot be made.",
	},
	{
		tags:   []string{launchers.TagLauncherRemoveFailed},
		format: "%q cannot be deleted.", keys: []string{"path"}, without: "A file of the launcher cannot be deleted.",
	},
	{tags: []string{launchers.TagLauncherListFailed}, format: "The launchers cannot be read."},
	{
		tags:   []string{launchers.TagLauncherIconThemeFailed},
		format: "The time of the folder %q cannot be set, so the menu would not show the launcher's icon.", keys: []string{"dir"},
		without: "The time of the folder of the icons cannot be set, so the menu would not show the launcher's icon.",
	},
	{
		tags:   []string{TagDeskAppUnsupported},
		format: "This application cannot run through Tube: %s.", keys: []string{"reason"}, without: "This application cannot run through Tube.",
	},
	{
		tags:   []string{TagDeskOpenFailed},
		format: "gtube (%q) cannot be started.", keys: []string{"gtube"}, without: "gtube cannot be started.",
	},
}

// Explain is the sentence for the user about an error of the desk (docs/SPEC.md §21.6),
// followed by the error's Tag in parentheses when it has one, as app.Explain writes it. A
// launcher holds no secret, and neither does a sentence: its pieces are names and paths, made
// safe to draw.
func Explain(err error) string {
	if err == nil {
		return ""
	}
	appErr, ok := errors.FromError(err)
	if !ok {
		return sanitize.Display(err.Error(), maxMessage)
	}
	sentence := sentenceOfTag(appErr)
	if sentence == "" {
		sentence = sanitize.Display(appErr.Message, maxMessage)
	}
	if appErr.Tag != "" {
		sentence += " (" + sanitize.Display(appErr.Tag, maxPiece) + ")"
	}
	return sentence
}

// IsNameInvalid says whether err is about a launcher name that is none: the window shows it at
// the field of the name.
func IsNameInvalid(err error) bool {
	appErr, ok := errors.FromError(err)
	return ok && appErr.Tag == launchers.TagLauncherNameInvalid
}

// sentenceOfTag is the sentence of a Tag that the desk knows, or "" for another.
func sentenceOfTag(appErr *errors.Error) string {
	for _, ts := range tagSentences {
		if !slices.Contains(ts.tags, appErr.Tag) {
			continue
		}
		args := make([]any, len(ts.keys))
		for i, k := range ts.keys {
			v, ok := appErr.Metadata[k]
			text := ""
			if ok {
				text = sanitize.Display(fmt.Sprint(v), maxPath)
			}
			if text == "" {
				return ts.without
			}
			args[i] = text
		}
		if len(args) == 0 {
			return ts.format
		}
		return fmt.Sprintf(ts.format, args...)
	}
	return ""
}

// Sentences are the sentences that Explain gives for the Tags it knows, with "<key>" where a
// piece of the error goes: for docs/GUIDE.md and its test.
func Sentences() []string {
	var out []string
	for _, ts := range tagSentences {
		args := make([]any, len(ts.keys))
		for i, k := range ts.keys {
			args[i] = "<" + k + ">"
		}
		if len(args) == 0 {
			out = append(out, ts.format)
		} else {
			out = append(out, fmt.Sprintf(ts.format, args...))
		}
		if ts.without != "" {
			out = append(out, ts.without)
		}
	}
	return out
}
