// SPDX-License-Identifier: GPL-2.0-only

package launchers

import "strings"

// quote writes a word for a POSIX shell so that the shell gives the program the word as it is:
// in single quotes, where no character means anything, with each single quote of the word
// written as four characters: a quote that ends the quotes, a backslash and the quote that it
// escapes, and a quote that begins the quotes again. A NUL cannot be in a word of a shell at all;
// Script refuses it before.
func quote(word string) string {
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}
