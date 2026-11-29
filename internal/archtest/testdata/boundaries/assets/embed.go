// SPDX-License-Identifier: GPL-2.0-only

// Package assets breaks rule 13: the files that are built in import nothing of Tube.
package assets

import (
	_ "embed"

	_ "github.com/rm4n0s/tube/internal/core/sanitize"
)
