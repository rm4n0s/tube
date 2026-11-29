// SPDX-License-Identifier: GPL-2.0-only

package bad

// The core does not import the desk (rule 1), and not Glutter (rule 13).
import (
	_ "github.com/rm4n0s/glutter/svg"
	_ "github.com/rm4n0s/tube/internal/desk"
)
