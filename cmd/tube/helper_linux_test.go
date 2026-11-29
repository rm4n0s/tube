// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/rm4n0s/tube/internal/core/errtest"
)

// TestHelperOptions: Linux has no helper; its options are refused.
func TestHelperOptions(t *testing.T) {
	for _, option := range []string{"install-helper", "uninstall-helper", "helper-status"} {
		t.Run(option, func(t *testing.T) {
			var errOut bytes.Buffer
			stdin, stdout, read := streams(t)
			if got := run(context.Background(), []string{"--" + option}, os.LookupEnv, stdin, stdout, &errOut); got != statusFailed {
				t.Errorf("status = %d", got)
			}
			if out := read(); out != "" {
				t.Errorf("stdout = %q", out)
			}
			if want := "tube: --" + option + " is for macOS; on Linux Tube needs no helper (TubeHelperNotHere)\n"; errOut.String() != want {
				t.Errorf("stderr = %q, want %q", errOut.String(), want)
			}
			errtest.Route(t, helperOption(option), "helperOption.TubeHelperNotHere")
		})
	}
}
