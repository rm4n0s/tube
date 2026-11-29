// SPDX-License-Identifier: GPL-2.0-only

//go:build tube_mac_root

package helperwire

// Socket is the test helper's socket in the root tests (docs/SPEC.md §19.13): their binaries,
// which the test helper copies as its launchers, talk only to it, never to the real helper.
const Socket = "/var/run/io.github.rm4n0s.tube.test.sock"
