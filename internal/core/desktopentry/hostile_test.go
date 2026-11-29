// SPDX-License-Identifier: GPL-2.0-only

package desktopentry

import (
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/rm4n0s/tube/internal/core/errtest"
)

// countingReader gives the same byte for ever and counts what was taken.
type countingReader struct {
	read int
}

func (r *countingReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = '#'
	}
	r.read += len(p)
	return len(p), nil
}

func TestParseRefusesALargeFile(t *testing.T) {
	head := "[Desktop Entry]\nName="
	fits := head + strings.Repeat("a", MaxFileBytes-len(head)-1) + "\n"
	if len(fits) != MaxFileBytes {
		t.Fatalf("the test's file is %d bytes", len(fits))
	}
	tests := []struct {
		name  string
		text  string
		route string
	}{
		{name: "exactly the limit", text: fits},
		{name: "one byte more", text: fits + "#", route: "Parse.DesktopEntryTooLarge"},
		{name: "one line that never ends", text: strings.Repeat("a", MaxFileBytes+100), route: "Parse.DesktopEntryTooLarge"},
		{name: "many short lines", text: strings.Repeat("# a comment\n", MaxFileBytes/12+10), route: "Parse.DesktopEntryTooLarge"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.text))
			if tt.route == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			meta := errtest.Route(t, err, tt.route)
			if meta["max"] != MaxFileBytes {
				t.Errorf("metadata = %v", meta)
			}
		})
	}
}

func TestParseStopsReadingALargeFile(t *testing.T) {
	r := &countingReader{}
	_, err := Parse(r)
	errtest.Route(t, err, "Parse.DesktopEntryTooLarge")
	if r.read > 2*MaxFileBytes {
		t.Errorf("Parse took %d bytes of a file without an end", r.read)
	}
}

// What an error says of a file's text goes to the log: no control character of the file is in it,
// and it is short.
func TestParseErrorsAreSafeToLog(t *testing.T) {
	esc := "\x1b[2J"
	// A group's name may hold no control character, but it may hold one that turns the text around.
	turn := "\u202e"
	long := strings.Repeat("x", 5000)
	tests := []struct {
		name  string
		text  string
		route string
		key   string
	}{
		{"a group header", "[bad" + esc + long + "\n", "Parse.MalformedGroupHeader", "text"},
		{"a line without an equals sign", "[G]\nno equals" + esc + long + "\n", "Parse.MalformedLine", "text"},
		{"a key name", "[G]\nna me" + esc + long + "=x\n", "Parse.MalformedKey", "key"},
		{"a group that is there twice", "[G" + turn + "]\n[G" + turn + "]\n", "Parse.DuplicateGroup", "group"},
		{"a key of a group with such a name", "[G" + turn + "]\nk=1\nk=2\n", "Parse.DuplicateKey", "group"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.text))
			meta := errtest.Route(t, err, tt.route)
			got, ok := meta[tt.key].(string)
			if !ok || got == "" {
				t.Fatalf("metadata = %v", meta)
			}
			if strings.ContainsRune(got, 0x1b) || strings.ContainsRune(got, 0x202e) || len([]rune(got)) > maxShown {
				t.Errorf("%s in the metadata = %q", tt.key, got)
			}
		})
	}

	_, err := SplitExec("app \"" + esc + long)
	meta := errtest.Route(t, err, "SplitExec->execScanner.next.UnterminatedQuote")
	if got, _ := meta["value"].(string); strings.ContainsRune(got, 0x1b) || len([]rune(got)) > maxShown {
		t.Errorf("value in the metadata = %q", got)
	}
}

// The specification allows no control character in a value, and only the line feed, the tab and
// the carriage return have an escape: the others are refused, never dropped.
func TestSetRefusesControlCharacters(t *testing.T) {
	for _, c := range []string{"\x00", "\x01", "\x07", "\x08", "\x0b", "\x0c", "\x1b", "\x7f"} {
		e := NewEntry()
		g := e.Group(MainGroup)
		errtest.Route(t, g.Set("Name", "a"+c+"b"), "Group.Set->Group.setRaw.DesktopEntryValueInvalid")
		errtest.Route(t, g.SetLocale("Name", "de", c), "Group.SetLocale->Group.setRaw.DesktopEntryValueInvalid")
		errtest.Route(t, g.SetStrings("Keywords", []string{"a", c}), "Group.SetStrings->Group.setRaw.DesktopEntryValueInvalid")
		errtest.Route(t, g.Comment("a"+c), "Group.Comment->commentLines.InvalidComment")
		errtest.Route(t, e.Comment(c+"a"), "Entry.Comment->commentLines.InvalidComment")
		if got := mustWrite(t, e); got != "[Desktop Entry]\n" {
			t.Errorf("a refused call changed the entry: %q", got)
		}
	}
}

// Parse keeps what a file has, also a control character in a value or a comment; Write does not
// write it back.
func TestWriteRefusesAControlCharacterThatParseRead(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		group string
	}{
		{"in a value", "[A]\nk=v\n\n[B]\nk=a\x1bb\n", "B"},
		{"in a comment of a group", "[A]\n# a\x1bb\n", "A"},
		{"in a comment before the first group", "# a\x07b\n[A]\nk=v\n", ""},
		{"a tab in a value", "[A]\nk=a\tb\n", "A"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b strings.Builder
			err := Write(&b, mustParse(t, tt.text))
			meta := errtest.Route(t, err, "Write.UnwritableLine")
			if meta["group"] != tt.group {
				t.Errorf("metadata = %v", meta)
			}
			if b.Len() != 0 {
				t.Errorf("a refused entry wrote %q", b.String())
			}
		})
	}
}

// Every text that gtube writes into a desktop entry comes from an entry of the machine or from
// the user: whatever it holds, it comes back as it was, on its own line, and adds no key and no
// group (CLAUDE.md "Security").
func TestHostileTextStaysAValue(t *testing.T) {
	texts := []string{
		"two words", " spaces at the ends ", `a "double" quote`, "a 'single' quote", "$HOME and ${HOME}", "`id` and $(id)",
		"one\ntwo", "one\r\ntwo", "100% and %f and %%", `back\slash and \n`, "Καφές 日本語 ñ", "a;b;c", "#not a comment",
		"[Desktop Entry]", "Exec=evil", "x\n[Desktop Action evil]\nExec=evil", "tab\there", "a=b", "~/x && rm -rf * | cat > /dev/null",
	}
	for _, text := range texts {
		e := NewEntry()
		g := e.Group(MainGroup)
		exec, err := JoinExec([]string{"/usr/bin/app", text, "--flag=" + text}, "%U")
		if err != nil {
			t.Fatalf("JoinExec(%q): %v", text, err)
		}
		steps := []func() error{
			func() error { return g.Set("Name", text) },
			func() error { return g.SetLocale("Name", "el", text) },
			func() error { return g.SetStrings("Keywords", []string{text, "plain", text}) },
			func() error { return g.Set("Exec", exec) },
		}
		for i, step := range steps {
			if err := step(); err != nil {
				t.Fatalf("%q, step %d: %v", text, i, err)
			}
		}
		file := mustWrite(t, e)
		if lines := strings.Count(file, "\n"); lines != 5 {
			t.Errorf("%q: the file has %d lines, want 5:\n%s", text, lines, file)
		}
		back := mustParse(t, file)
		if len(back.Groups()) != 1 || len(back.Main().Keys()) != 4 {
			t.Fatalf("%q added a group or a key:\n%s", text, file)
		}
		main := back.Main()
		if got := main.String("Name"); got != text {
			t.Errorf("Name: %q became %q", text, got)
		}
		if got := main.LocaleString("Name", "el_GR.UTF-8"); got != text {
			t.Errorf("Name[el]: %q became %q", text, got)
		}
		if got := main.Strings("Keywords"); !reflect.DeepEqual(got, []string{text, "plain", text}) {
			t.Errorf("Keywords: %q became %q", text, got)
		}
		args, err := SplitExec(main.String("Exec"))
		if err != nil || !reflect.DeepEqual(args, []string{"/usr/bin/app", text, "--flag=" + text, "%U"}) {
			t.Errorf("Exec: %q became %q, %v", text, args, err)
		}
	}
}

// A write that fails says so, with the cause.
func TestWriteFailedKeepsTheCause(t *testing.T) {
	err := Write(failingWriter{}, mustParse(t, "[A]\nk=v\n"))
	errtest.Route(t, err, "Write.WriteFailed")
	if !strings.Contains(err.Error(), io.ErrClosedPipe.Error()) {
		t.Errorf("error = %v", err)
	}
}
