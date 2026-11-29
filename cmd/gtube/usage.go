// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package main

// usage is the help of the command line (docs/SPEC.md §20.1).
const usage = `gtube [--] <application> [arguments...]    select a VPN in a window, and run the application through it
gtube                                      put applications in the desktop's menu, and keep the profiles

      --version              print the version
  -h, --help                 print this help

gtube is Tube with windows. To run an application without a window, in a terminal or a script,
use: tube --profile <name> <application>
`
