// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/core/nstest"
	"github.com/rm4n0s/tube/internal/core/sandbox"
	"github.com/rm4n0s/tube/internal/core/storage/storagetest"
	"github.com/rm4n0s/tube/internal/gui"
)

func TestMain(m *testing.M) {
	// gtube is its own keeper (docs/SPEC.md §20.1): in a test it is the test binary.
	if sandbox.IsKeeper() {
		os.Exit(sandbox.KeeperMain())
	}
	nstest.Main(m, nil)
}

// failingWriter is a stream that cannot be written to.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// noWindows is the windows of a test that must not get as far as opening one.
func noWindows(t *testing.T) func(context.Context, app.Application, gui.Options) (gui.Result, error) {
	return func(context.Context, app.Application, gui.Options) (gui.Result, error) {
		t.Error("the windows were opened")
		return gui.Result{}, nil
	}
}

func TestRunWithoutAWindow(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		stdout     io.Writer
		wantStatus int
		wantOut    string
		wantErr    string
	}{
		{"--version", []string{"--version"}, nil, statusOK, "gtube " + app.Version() + "\n", ""},
		{"--version before an application", []string{"--version", "ping"}, nil, statusOK, "gtube " + app.Version() + "\n", ""},
		{"--help", []string{"--help"}, nil, statusOK, usage, ""},
		{"--help when standard output is closed", []string{"--help"}, failingWriter{}, statusFailed, "", ""},
		{"--version when standard output is closed", []string{"--version"}, failingWriter{}, statusFailed, "", ""},
		{"an option that gtube does not have", []string{"--profile", "work", "ping"}, nil, statusUsage, "", "Try 'gtube --help'."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storagetest.Isolate(t)
			var out, errOut bytes.Buffer
			stdout := tt.stdout
			if stdout == nil {
				stdout = &out
			}
			c := cli{env: os.LookupEnv, stdout: stdout, stderr: &errOut, windows: noWindows(t)}
			if got := c.run(context.Background(), tt.args); got != tt.wantStatus {
				t.Errorf("status %d, want %d (standard error: %s)", got, tt.wantStatus, errOut.String())
			}
			if out.String() != tt.wantOut {
				t.Errorf("standard output %q, want %q", out.String(), tt.wantOut)
			}
			if !strings.Contains(errOut.String(), tt.wantErr) {
				t.Errorf("standard error %q does not have %q", errOut.String(), tt.wantErr)
			}
			for _, line := range strings.Split(strings.TrimSuffix(errOut.String(), "\n"), "\n") {
				if line != "" && !strings.HasPrefix(line, "gtube: ") {
					t.Errorf("a line of standard error does not start with gtube: %q", line)
				}
			}
		})
	}
}

func TestRunOpensTheWindows(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		fail       error
		wantTarget []string
		wantStatus int
	}{
		{"with an application", []string{"ping", "-c", "1", "127.0.0.1"}, nil, []string{"ping", "-c", "1", "127.0.0.1"}, statusOK},
		{"alone", nil, nil, nil, statusOK},
		{"windows that cannot open", nil, &errors.Error{Tag: "NoDisplay", Message: "no display"}, nil, statusFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storagetest.Isolate(t)
			var errOut bytes.Buffer
			opened := 0
			c := cli{env: os.LookupEnv, stdout: io.Discard, stderr: &errOut}
			c.windows = func(ctx context.Context, a app.Application, opts gui.Options) (gui.Result, error) {
				opened++
				snap, err := a.Snapshot(ctx)
				if err != nil {
					t.Error(err)
				}
				if strings.Join(snap.Target, " ") != strings.Join(tt.wantTarget, " ") || strings.Join(opts.Target, " ") != strings.Join(tt.wantTarget, " ") {
					t.Errorf("the application is %q in the snapshot and %q in the options, want %q", snap.Target, opts.Target, tt.wantTarget)
				}
				return gui.Result{}, tt.fail
			}
			if got := c.run(context.Background(), tt.args); got != tt.wantStatus {
				t.Errorf("status %d, want %d (standard error: %s)", got, tt.wantStatus, errOut.String())
			}
			if opened != 1 {
				t.Errorf("the windows were opened %d times", opened)
			}
			if tt.fail != nil && !strings.Contains(errOut.String(), "gtube: no display") {
				t.Errorf("standard error %q does not tell the error", errOut.String())
			}
		})
	}
}
