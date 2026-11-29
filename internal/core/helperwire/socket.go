// SPDX-License-Identifier: GPL-2.0-only

//go:build !tube_mac_root

package helperwire

// Socket is where the helper listens (docs/SPEC.md §19.5). Tube and the launchers know it by
// this constant only: a launcher reads no environment variable and no file (§19.8), so no one
// can point it at another socket. A build with the tag tube_mac_root, which only the root tests
// make, has the test helper's socket instead (socket_root.go).
const Socket = "/var/run/io.github.rm4n0s.tube.sock"
