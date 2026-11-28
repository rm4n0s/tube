// SPDX-License-Identifier: GPL-2.0-only

//go:build darwin && tube_mac_proof

// Command proof is run once by the user; it may start any program.
package main

import "os/exec"

func main() {
	_ = exec.Command("pfctl", "-E").Run()
}
