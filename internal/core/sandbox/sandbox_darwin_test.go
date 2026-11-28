// SPDX-License-Identifier: GPL-2.0-only

package sandbox

import (
	"context"
	"testing"

	"github.com/rm4n0s/tube/internal/core/errtest"
)

// TestSandboxIsNotBuiltOnMacOS: Start and Check end with SandboxUnsupported.
func TestSandboxIsNotBuiltOnMacOS(t *testing.T) {
	s, err := Start(context.Background(), Options{Path: "/usr/bin/true", Argv: []string{"true"}})
	if s != nil {
		t.Fatalf("Start gave a sandbox: %+v", s)
	}
	errtest.Route(t, err, "Start->unsupported.SandboxUnsupported")
	errtest.Route(t, Check(context.Background()), "Check->Start->unsupported.SandboxUnsupported")
}
