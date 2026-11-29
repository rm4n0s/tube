// SPDX-License-Identifier: GPL-2.0-only

package desk

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/desktopentry"
	"github.com/rm4n0s/tube/internal/core/launchers"
)

// tagged is an error with a Tag and metadata, as a package of the core makes it.
func tagged(tag, message string, meta map[string]any) error {
	return &errors.Error{Tag: tag, Message: message, Metadata: meta}
}

func TestExplain(t *testing.T) {
	const esc = "\x1b[31m"
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"no error", nil, ""},
		{
			"a file of someone else", tagged(launchers.TagLauncherFileExists, "x", map[string]any{"path": "/home/ada/.local/bin/tube-firefox"}),
			`"/home/ada/.local/bin/tube-firefox" is already there and gtube did not make it. Choose another launcher name. (LauncherFileExists)`,
		},
		{
			"a file of someone else, without its path", tagged(launchers.TagLauncherFileExists, "x", nil),
			"A file is already there and gtube did not make it. Choose another launcher name. (LauncherFileExists)",
		},
		{
			"a name that is taken", tagged(TagLauncherNameTaken, "x", map[string]any{"name": "tube-firefox"}),
			`Another launcher is already called "tube-firefox". Choose another launcher name. (LauncherNameTaken)`,
		},
		{
			"a name that is taken, without the name", tagged(TagLauncherNameTaken, "x", nil),
			"Another launcher already has this name. Choose another launcher name. (LauncherNameTaken)",
		},
		{
			"a launcher name that is none", tagged(launchers.TagLauncherNameInvalid, "x", map[string]any{"name": "Tube"}),
			"A launcher name has only small letters (a to z), digits and hyphens, begins with a letter or a digit, has no two hyphens in a row, and is 64 characters at most. (LauncherNameInvalid)",
		},
		{
			"a menu name that is none", tagged(launchers.TagLauncherMenuNameInvalid, "x", nil),
			"The name in the menu is one line of 1 to 100 characters. (LauncherMenuNameInvalid)",
		},
		{
			"nowhere", tagged(launchers.TagLauncherNowhere, "x", nil),
			"Put the launcher in the application menu, in the bin folder, or in both. (LauncherNowhere)",
		},
		{
			"an application that gets none", tagged(launchers.TagLauncherUnsupported, "x", map[string]any{"reason": "Flatpak and Snap applications are not supported"}),
			"This application gets no launcher: Flatpak and Snap applications are not supported. (LauncherUnsupported)",
		},
		{"an application that gets none, without a reason", tagged(launchers.TagLauncherUnsupported, "x", nil), "This application gets no launcher. (LauncherUnsupported)"},
		{
			"an application that is gone", tagged(TagDeskAppNotFound, "x", map[string]any{"app": "x.desktop"}),
			"The application is no longer in the list. Press Refresh. (DeskAppNotFound)",
		},
		{
			"a launcher that is gone", tagged(TagLauncherNotFound, "x", map[string]any{"name": "tube-x"}),
			`There is no launcher called "tube-x". (LauncherNotFound)`,
		},
		{"a launcher that is gone, without its name", tagged(TagLauncherNotFound, "x", nil), "The launcher is no longer there. (LauncherNotFound)"},
		{
			"a word that cannot be written", tagged(launchers.TagLauncherWordInvalid, "x", map[string]any{"word": 2}),
			"The application's menu entry has a text that cannot be written into a launcher. (LauncherWordInvalid)",
		},
		{
			"a value that cannot be written", tagged(desktopentry.TagDesktopEntryValueInvalid, "x", nil),
			"The application's menu entry has a text that cannot be written into a launcher. (DesktopEntryValueInvalid)",
		},
		{
			"a folder that cannot be made", tagged(launchers.TagLauncherFolderFailed, "x", map[string]any{"dir": "/home/ada/.local/share/applications"}),
			`The folder "/home/ada/.local/share/applications" cannot be made. (LauncherFolderFailed)`,
		},
		{"a folder that cannot be made, without its path", tagged(launchers.TagLauncherFolderFailed, "x", nil), "A folder of the launcher cannot be made. (LauncherFolderFailed)"},
		{
			"a file that cannot be deleted", tagged(launchers.TagLauncherRemoveFailed, "x", map[string]any{"path": "/home/ada/.local/bin/tube-x"}),
			`"/home/ada/.local/bin/tube-x" cannot be deleted. (LauncherRemoveFailed)`,
		},
		{"a file that cannot be deleted, without its path", tagged(launchers.TagLauncherRemoveFailed, "x", nil), "A file of the launcher cannot be deleted. (LauncherRemoveFailed)"},
		{"launchers that cannot be read", tagged(launchers.TagLauncherListFailed, "x", nil), "The launchers cannot be read. (LauncherListFailed)"},
		// An error that the desk has no sentence for shows its message, and one of another
		// package its text; neither brings an escape sequence to the window.
		{"another Tag", tagged("StorageWriteFailed", "the file cannot be written"+esc, nil), "the file cannot be written\ufffd[31m (StorageWriteFailed)"},
		{"an error without a Tag", tagged("", "something", nil), "something"},
		{"an error of another package", io.ErrUnexpectedEOF, "unexpected EOF"},
		{
			"a hostile path", tagged(launchers.TagLauncherFileExists, "x", map[string]any{"path": "/home/ada/" + esc + "x\ny"}),
			`"/home/ada/` + "\ufffd[31mx\ufffdy" + `" is already there and gtube did not make it. Choose another launcher name. (LauncherFileExists)`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Explain(tt.err); got != tt.want {
				t.Errorf("Explain:\n got %s\nwant %s", got, tt.want)
			}
		})
	}
}

// The sentences of the errors that the desk itself gives, from the real errors.
func TestExplainOfTheDesksErrors(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	ctx := context.Background()
	d.install(t, "firefox.desktop", "tube-firefox", "Firefox (Tube)")
	theirs := d.file(t, 0o755, "#!/bin/sh\n", "home", "ada", ".local", "bin", "tube-curl")
	both := func(name string) Spec { return Spec{Name: name, MenuName: "x", InMenu: true, InBin: true} }
	_, notFound := d.desk.Remove(ctx, "tube-none")

	tests := []struct {
		name string
		err  error
		want string
	}{
		{"a file of someone else", d.desk.Install(ctx, "program/curl", both("tube-curl")), `"` + theirs + `" is already there and gtube did not make it. Choose another launcher name. (LauncherFileExists)`},
		{"a name that is taken", d.desk.Install(ctx, "program/curl", both("tube-firefox")), `Another launcher is already called "tube-firefox". Choose another launcher name. (LauncherNameTaken)`},
		{"an application that is gone", d.desk.Install(ctx, "gone.desktop", both("tube-gone")), "The application is no longer in the list. Press Refresh. (DeskAppNotFound)"},
		{"a Flatpak application", d.desk.Install(ctx, "boxed.desktop", both("tube-boxed")), "This application gets no launcher: Flatpak and Snap applications are not supported. (LauncherUnsupported)"},
		{"a launcher that is gone", notFound, `There is no launcher called "tube-none". (LauncherNotFound)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Explain(tt.err); got != tt.want {
				t.Errorf("Explain:\n got %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestSentences(t *testing.T) {
	got := Sentences()
	for _, want := range []string{
		`"<path>" is already there and gtube did not make it. Choose another launcher name.`,
		"A file is already there and gtube did not make it. Choose another launcher name.",
		`Another launcher is already called "<name>". Choose another launcher name.`,
		"This application gets no launcher: <reason>.",
		"The launchers cannot be read.",
	} {
		found := false
		for _, s := range got {
			found = found || s == want
		}
		if !found {
			t.Errorf("Sentences has no %q", want)
		}
	}
	seen := map[string]bool{}
	for _, s := range got {
		if seen[s] || strings.Contains(s, "%!") || !strings.HasSuffix(s, ".") {
			t.Errorf("the sentence %q is there twice, or is not a whole sentence", s)
		}
		seen[s] = true
	}
}

func TestIsNameInvalid(t *testing.T) {
	d := newDesktop(t)
	d.scan(t)
	_, _, invalid := d.desk.LauncherIcon(context.Background(), "firefox.desktop", "Tube Firefox", "Firefox")
	_, _, unknown := d.desk.LauncherIcon(context.Background(), "none.desktop", "tube-none", "None")
	for _, tt := range []struct {
		name string
		err  error
		want bool
	}{
		{"a name that is none", invalid, true},
		{"another error of the desk", unknown, false},
		{"an error of another package", io.EOF, false},
		{"no error", nil, false},
	} {
		if got := IsNameInvalid(tt.err); got != tt.want {
			t.Errorf("%s: IsNameInvalid = %v", tt.name, got)
		}
	}
}
