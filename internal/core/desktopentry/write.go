// SPDX-License-Identifier: GPL-2.0-only

package desktopentry

import (
	"io"
	"strings"

	"github.com/rm4n0s/errors"
)

// The Tags of the errors of Write.
const (
	TagInvalidGroupName = "InvalidGroupName"
	TagUnwritableLine   = "UnwritableLine"
	TagWriteFailed      = "WriteFailed"
)

// Write writes the entry as a desktop entry file: the comments before the first
// group, then each group with its keys, comments and blank lines in the order they
// are stored, as "Key=value" lines. A group name that is empty or has a '[', ']' or
// a control character is refused, and so is a comment or a value with a control
// character (one that Parse read: Set and Comment refuse them before); nothing is
// written then. A nil entry writes nothing.
func Write(w io.Writer, e *Entry) error {
	var b strings.Builder
	if e != nil {
		if group, found := unwritableLine(e); found {
			return errors.New(TagUnwritableLine, "a comment or a value has a control character", "group", shown(group))
		}
		for _, l := range e.preamble {
			writeLine(&b, l)
		}
		for _, g := range e.groups {
			if !validGroupName(g.name) {
				return errors.New(TagInvalidGroupName, "a group name may not be empty or have '[', ']' or control characters",
					"group", shown(g.name))
			}
			b.WriteString("[" + g.name + "]\n")
			for _, l := range g.lines {
				writeLine(&b, l)
			}
		}
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return errors.NewErr(TagWriteFailed, err)
	}
	return nil
}

// unwritableLine finds a comment or a value that cannot be a line of a file, and says in which
// group it is ("" for the lines before the first group).
func unwritableLine(e *Entry) (group string, found bool) {
	for _, l := range e.preamble {
		if !writable(l.text) {
			return "", true
		}
	}
	for _, g := range e.groups {
		for _, l := range g.lines {
			if !writable(l.text) || !writable(l.raw) {
				return g.name, true
			}
		}
	}
	return "", false
}

// writeLine writes one line of a group, with its line feed.
func writeLine(b *strings.Builder, l line) {
	switch l.kind {
	case lineBlank:
	case lineComment:
		b.WriteString(l.text)
	case lineKey:
		b.WriteString(l.key + "=" + l.raw)
	}
	b.WriteByte('\n')
}
