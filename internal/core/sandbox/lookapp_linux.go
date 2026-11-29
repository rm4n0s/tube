// SPDX-License-Identifier: GPL-2.0-only

package sandbox

// appDirs are none: Linux finds applications in PATH only.
func appDirs() []string { return nil }

// CheckApplication refuses nothing: the namespace keeps every protocol in the VPN.
func CheckApplication(string) error { return nil }
