// SPDX-License-Identifier: GPL-2.0-only

package sandbox

import (
	"os"
	"path/filepath"

	"github.com/rm4n0s/errors"
)

// appDirs are the folders where macOS keeps applications: the machine's, then the user's.
func appDirs() []string {
	dirs := []string{"/Applications"}
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	return dirs
}

// CheckApplication refuses what Tube cannot keep in the VPN on macOS: the programs of ICMP
// (D40), whose packets pf cannot pick out by the run's group.
func CheckApplication(path string) error {
	if isICMPProgram(path) {
		name := filepath.Base(path)
		return errors.New(TagMacNoICMP, "on macOS Tube cannot send the ICMP of "+name+" through the VPN, so it does not start it (ping, ping6, traceroute, traceroute6 and mtr)",
			"name", name)
	}
	return nil
}
