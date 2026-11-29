// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

// Package gui holds the windows of gtube, which is Tube with windows in place of the terminal
// UI (docs/SPEC.md §20, §21). It is built on Glutter, over the same app.Application as the TUI.
//
// Only the UI goroutine touches the widgets and their states. The commands of the App block:
// they run in a goroutine of a state and bring their result back with SetState.
package gui
