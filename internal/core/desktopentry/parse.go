// SPDX-License-Identifier: GPL-2.0-only

package desktopentry

import (
	"bufio"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/rm4n0s/errors"
)

// MaxFileBytes is the most that Parse reads of one desktop entry (docs/SPEC.md §21.2).
const MaxFileBytes = 1 << 20

// The Tags of the errors of Parse.
const (
	TagReadFailed           = "ReadFailed"
	TagDesktopEntryTooLarge = "DesktopEntryTooLarge"
	TagInvalidUTF8          = "InvalidUTF8"
	TagLineHasNUL           = "LineHasNUL"
	TagMalformedGroupHeader = "MalformedGroupHeader"
	TagDuplicateGroup       = "DuplicateGroup"
	TagMalformedLine        = "MalformedLine"
	TagMalformedKey         = "MalformedKey"
	TagKeyBeforeGroup       = "KeyBeforeGroup"
	TagDuplicateKey         = "DuplicateKey"
)

// Parse reads a desktop entry file. It keeps the groups, keys, comments and blank
// lines in file order, so writing the entry back gives the same file apart from the
// spaces around '=' and a missing final line feed. A line may end with a carriage
// return, which is dropped; a line may start with spaces or tabs, which are dropped,
// as are the spaces around the '=' and at the end of a value.
//
// It returns an error, with the line number in its metadata, for a key before any
// group, a line that is not a comment, a group header or a key, a group or a key
// that is repeated, and a line that is not valid UTF-8. Group names may hold any
// character but '[', ']' and control characters. A file of more than MaxFileBytes is
// refused (TagDesktopEntryTooLarge) without being read further. What the metadata says of
// the file's text is safe to log.
func Parse(r io.Reader) (*Entry, error) {
	e := NewEntry()
	br := bufio.NewReader(io.LimitReader(r, MaxFileBytes+1))
	size := 0
	var cur *Group
	keys := map[string]bool{}
	for n := 1; ; n++ {
		text, readErr := br.ReadString('\n')
		if readErr != nil && readErr != io.EOF {
			return nil, errors.NewErr(TagReadFailed, readErr).SetMetadata("line", n)
		}
		if size += len(text); size > MaxFileBytes {
			return nil, errors.New(TagDesktopEntryTooLarge, "the desktop entry is too large", "line", n, "max", MaxFileBytes)
		}
		if text == "" && readErr == io.EOF {
			return e, nil
		}
		text = strings.TrimSuffix(strings.TrimSuffix(text, "\n"), "\r")
		if !utf8.ValidString(text) {
			return nil, errors.New(TagInvalidUTF8, "the file is not valid UTF-8", "line", n)
		}
		trimmed := strings.TrimLeft(text, " \t")
		switch {
		case strings.IndexByte(trimmed, 0) >= 0:
			return nil, errors.New(TagLineHasNUL, "the line has a NUL", "line", n)
		case trimmed == "":
			cur.addLine(e, line{kind: lineBlank})
		case trimmed[0] == '#':
			cur.addLine(e, line{kind: lineComment, text: trimmed})
		case trimmed[0] == '[':
			header := strings.TrimRight(trimmed, " \t")
			name := strings.TrimSuffix(strings.TrimPrefix(header, "["), "]")
			if !strings.HasSuffix(header, "]") || !validGroupName(name) {
				return nil, errors.New(TagMalformedGroupHeader, "not a valid group header", "line", n, "text", shown(text))
			}
			if e.Lookup(name) != nil {
				return nil, errors.New(TagDuplicateGroup, "the group is already in the file", "line", n, "group", shown(name))
			}
			cur = &Group{name: name}
			e.groups = append(e.groups, cur)
			keys = map[string]bool{}
		default:
			eq := strings.IndexByte(trimmed, '=')
			if eq < 0 {
				return nil, errors.New(TagMalformedLine, "not a comment, a group header or key=value", "line", n, "text", shown(text))
			}
			key := strings.TrimRight(trimmed[:eq], " \t")
			if _, _, ok := splitKey(key); !ok {
				return nil, errors.New(TagMalformedKey, "not a valid key name", "line", n, "key", shown(key))
			}
			if cur == nil {
				return nil, errors.New(TagKeyBeforeGroup, "a key comes before the first group", "line", n, "key", shown(key))
			}
			if keys[key] {
				return nil, errors.New(TagDuplicateKey, "the key is already in the group", "line", n, "key", shown(key), "group", shown(cur.name))
			}
			keys[key] = true
			cur.lines = append(cur.lines, line{kind: lineKey, key: key, raw: strings.Trim(trimmed[eq+1:], " \t")})
		}
		if readErr == io.EOF {
			return e, nil
		}
	}
}

// addLine adds a comment or blank line to the group, or to the lines before the
// first group when g is nil.
func (g *Group) addLine(e *Entry, l line) {
	if g == nil {
		e.preamble = append(e.preamble, l)
		return
	}
	g.lines = append(g.lines, l)
}

// validGroupName reports whether s can be a group name: not empty, no '[', ']' or
// control character.
func validGroupName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r == '[' || r == ']' || r < ' ' || r == 0x7f {
			return false
		}
	}
	return true
}
