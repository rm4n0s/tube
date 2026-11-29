// SPDX-License-Identifier: GPL-2.0-only

// Command gtube may import Glutter and the windows; it breaks rule 2 twice, with the terminal UI.
package main

import (
	_ "charm.land/bubbletea/v2"
	_ "github.com/rm4n0s/glutter/material"
	_ "github.com/rm4n0s/tube/internal/gui"
	_ "github.com/rm4n0s/tube/internal/tui"
)

func main() {}
