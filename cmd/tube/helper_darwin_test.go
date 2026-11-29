// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

// TestHelperOptions: the helper's options on macOS, as a user; the install and the removal
// themselves are root tests (internal/core/helper).
func TestHelperOptions(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("as root --install-helper would install the helper")
	}
	for _, option := range []string{"--install-helper", "--uninstall-helper"} {
		t.Run(option, func(t *testing.T) {
			var errOut bytes.Buffer
			stdin, stdout, read := streams(t)
			if got := run(context.Background(), []string{option}, os.LookupEnv, stdin, stdout, &errOut); got != statusFailed {
				t.Errorf("status = %d", got)
			}
			if out := read(); out != "" {
				t.Errorf("stdout = %q", out)
			}
			if want := "tube: this needs root; run: sudo tube " + option + " (HelperInstallNeedsRoot)\n"; errOut.String() != want {
				t.Errorf("stderr = %q, want %q", errOut.String(), want)
			}
		})
	}
	t.Run("--helper-status", func(t *testing.T) {
		var errOut bytes.Buffer
		stdin, stdout, read := streams(t)
		got := run(context.Background(), []string{"--helper-status"}, os.LookupEnv, stdin, stdout, &errOut)
		out := read()
		// The helper of this Mac may be installed or not; the test does not install it.
		switch {
		case got == statusOK && strings.HasPrefix(out, "the helper answers, version ") && errOut.Len() == 0:
		case got == statusFailed && out == "" && errOut.String() == "tube: the helper does not answer; install it once with: sudo tube --install-helper\n":
		default:
			t.Errorf("status %d, stdout %q, stderr %q", got, out, errOut.String())
		}
	})
}

// TestNoICMPOnMacOS: ping and its kin are refused before anything is asked or connected (D40),
// with 125.
func TestNoICMPOnMacOS(t *testing.T) {
	for _, name := range []string{"ping", "/sbin/ping6", "traceroute"} {
		t.Run(name, func(t *testing.T) {
			var errOut bytes.Buffer
			stdin, stdout, read := streams(t)
			if got := run(context.Background(), []string{"--profile", "x", name, "-c", "1", "127.0.0.1"}, os.LookupEnv, stdin, stdout, &errOut); got != statusFailed {
				t.Errorf("status = %d", got)
			}
			if out := read(); out != "" {
				t.Errorf("stdout = %q", out)
			}
			if !strings.Contains(errOut.String(), "(MacNoICMP)") || strings.Count(errOut.String(), "\n") != 1 {
				t.Errorf("stderr = %q", errOut.String())
			}
		})
	}
}
