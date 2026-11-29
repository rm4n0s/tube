// SPDX-License-Identifier: GPL-2.0-only

// Package gui may import Glutter, the application, the desk, and of the core only clock and
// sanitize; it breaks rule 13 once and rule 5 once.
package gui

import (
	_ "os/exec"

	_ "github.com/rm4n0s/glutter/material"
	_ "github.com/rm4n0s/tube/internal/app"
	_ "github.com/rm4n0s/tube/internal/core/clock"
	_ "github.com/rm4n0s/tube/internal/core/profiles"
	_ "github.com/rm4n0s/tube/internal/desk"
)
