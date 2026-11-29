// SPDX-License-Identifier: GPL-2.0-only

// Command gtube is Tube with windows: it runs one application through a VPN that the user
// selects in a window, and puts applications in the menu of the desktop so that they start that
// way (docs/SPEC.md §20, §21).
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/core/sandbox"
	"github.com/rm4n0s/tube/internal/core/storage"
	"github.com/rm4n0s/tube/internal/gui"
)

const (
	// program is the name of this program, as the messages say it.
	program = "gtube"
	// statusOK is the exit status of a run that did what it was asked.
	statusOK = 0
	// statusUsage is the exit status of a mistake in the arguments (docs/SPEC.md §10).
	statusUsage = 2
	// statusFailed is the exit status of a failure of gtube itself (docs/SPEC.md §10).
	statusFailed = sandbox.StatusTubeFailed
)

func main() {
	// The keeper is this same binary, started again inside the namespace (docs/SPEC.md §8.1).
	if sandbox.IsKeeper() {
		os.Exit(sandbox.KeeperMain())
	}
	os.Exit(run(context.Background(), os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr))
}

// cli is one run of the command line: where it writes, and how it finds its folders.
type cli struct {
	env    storage.Env
	stdout io.Writer
	stderr io.Writer
	// windows runs the windows; the tests replace it.
	windows func(ctx context.Context, a app.Application, opts gui.Options) (gui.Result, error)
}

// run is the program with its arguments, environment and streams given, so that tests can call
// it. It returns the exit status. Every message of gtube is one line on standard error that
// starts with "gtube: ".
func run(ctx context.Context, args []string, env storage.Env, stdout, stderr io.Writer) int {
	c := cli{env: env, stdout: stdout, stderr: stderr, windows: gui.Run}
	return c.run(ctx, args)
}

// say writes one line of gtube on standard error. When even that fails there is nowhere to tell.
func (c cli) say(text string) {
	_, _ = fmt.Fprintln(c.stderr, program+": "+text)
}

// fail tells the user about an error and returns the exit status for it.
func (c cli) fail(err error) int {
	c.say(app.Explain(err))
	return app.ExitCode(err)
}

// run is run, with the cli.
func (c cli) run(ctx context.Context, args []string) int {
	f, err := parseFlags(args)
	if err != nil {
		c.say(app.Explain(err))
		c.say("Try 'gtube --help'.")
		return statusUsage
	}
	switch {
	case f.help:
		if _, err := io.WriteString(c.stdout, usage); err != nil {
			return statusFailed // standard output is closed: there is nowhere to tell
		}
		return statusOK
	case f.version:
		if _, err := fmt.Fprintln(c.stdout, program, app.Version()); err != nil {
			return statusFailed
		}
		return statusOK
	}
	// TODO(step 9.4): the application is looked for and the machine is checked before the
	// window opens, and an error of that has a window of its own.
	a, err := app.Open(ctx, app.Options{Env: c.env, Argv: f.target})
	if err != nil {
		return c.fail(err)
	}
	status := c.runWindows(ctx, a, f)
	if err := a.Close(); err != nil {
		c.say(app.Explain(err))
	}
	return status
}

// runWindows runs the windows until they are gone. SIGTERM, SIGHUP and SIGINT end them.
func (c cli) runWindows(ctx context.Context, a *app.App, f flags) int {
	winCtx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	_, err := c.windows(winCtx, a, gui.Options{Target: f.target})
	stop()
	if err != nil {
		return c.fail(err)
	}
	return statusOK
}
