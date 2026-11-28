// SPDX-License-Identifier: GPL-2.0-only

package sandbox

import (
	"context"
	"net/netip"
	"os"
	"syscall"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/vpn"
)

// unsupported is the error of everything a Sandbox does on macOS.
func unsupported() error {
	return errors.New(TagUnsupported, "not built yet on macOS")
}

// Sandbox is nothing yet on macOS: Start never makes one.
type Sandbox struct{}

// Start ends with SandboxUnsupported: the sandbox of macOS (docs/SPEC.md §19) is not built
// yet.
func Start(ctx context.Context, opts Options) (*Sandbox, error) {
	return nil, unsupported()
}

// Configure ends with SandboxUnsupported.
func (s *Sandbox) Configure(ctx context.Context, n vpn.Network, dns []netip.Addr) (warnings []string, err error) {
	return nil, unsupported()
}

// Run ends with SandboxUnsupported.
func (s *Sandbox) Run(ctx context.Context) error {
	return unsupported()
}

// Signal ends with SandboxUnsupported.
func (s *Sandbox) Signal(sig syscall.Signal) error {
	return unsupported()
}

// Wait ends with SandboxUnsupported.
func (s *Sandbox) Wait() (ExitStatus, error) {
	return ExitStatus{}, unsupported()
}

// Device is nil: there is no device.
func (s *Sandbox) Device() *os.File { return nil }

// Close does nothing.
func (s *Sandbox) Close() error { return nil }
