// SPDX-License-Identifier: GPL-2.0-only

package helper

import "os/exec"

var testProgram = exec.Command("/bin/sh", "-c", "true")
