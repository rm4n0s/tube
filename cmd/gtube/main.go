// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

// Command gtube is Tube with windows: it runs one application through a VPN that the user
// selects in a window, and puts applications in the menu of the desktop so that they start that
// way (docs/SPEC.md §20, §21).
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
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
	// statusInterrupted is the exit status of a window that the user closed before the
	// application ran (docs/SPEC.md §20.1).
	statusInterrupted = 130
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
	// errorWindow shows an error that came before the windows, in a window of its own; the
	// tests replace it.
	errorWindow func(ctx context.Context, sentence string, opts gui.Options) error
	// check says whether the machine allows the namespace (docs/SPEC.md §8.8); the tests
	// replace it.
	check func(ctx context.Context) error
}

// run is the program with its arguments, environment and streams given, so that tests can call
// it. It returns the exit status. Every message of gtube is one line on standard error that
// starts with "gtube: ".
func run(ctx context.Context, args []string, env storage.Env, stdout, stderr io.Writer) int {
	c := cli{env: env, stdout: stdout, stderr: stderr, windows: gui.Run, errorWindow: gui.RunError, check: checkSandbox}
	return c.run(ctx, args)
}

// checkSandbox says whether the machine allows the namespace, for this version of Tube.
func checkSandbox(ctx context.Context) error {
	return sandbox.Check(ctx, app.Version())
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

// failBeforeTheWindow tells the user about an error that came before the windows: on standard
// error, and, because a program of the menu has no terminal, in a small window (docs/SPEC.md
// §20.1). When that window cannot open either, the status stands. SIGTERM, SIGHUP and SIGINT
// close the window.
func (c cli) failBeforeTheWindow(ctx context.Context, err error) int {
	sentence := app.Explain(err)
	c.say(sentence)
	winCtx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	defer stop()
	if werr := c.errorWindow(winCtx, sentence, gui.Options{}); werr != nil {
		c.say(app.Explain(werr))
	}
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
	// The application is looked for before anything else (docs/SPEC.md §8.5), and the machine
	// is checked before the window opens (§8.8): only when there is an application to run.
	if len(f.target) > 0 {
		if _, err := sandbox.LookPath(f.target[0]); err != nil {
			return c.failBeforeTheWindow(ctx, err)
		}
		if err := c.check(ctx); err != nil {
			return c.failBeforeTheWindow(ctx, err)
		}
	}
	// The lines of Tube are the events of the window, not lines of a terminal.
	a, err := app.Open(ctx, app.Options{Env: c.env, Argv: f.target})
	if err != nil {
		return c.failBeforeTheWindow(ctx, err)
	}
	status := c.runWindows(ctx, a, f)
	if err := a.Close(); err != nil {
		c.say(app.Explain(err))
	}
	return status
}

// finisher is what runWindows needs of the App after the windows: the tests give another.
type finisher interface {
	app.Application
	Finish() (int, error)
	// Logger is the log of Tube: the windows log there, never on the terminal.
	Logger() *slog.Logger
}

// runWindows runs the windows until they are gone; the application runs under them
// (docs/SPEC.md §20.1). SIGTERM, SIGHUP and SIGINT end the windows; Finish then stops the
// application. The status is the application's, or 130 when the user closed the window before
// one was started (0 without an application).
func (c cli) runWindows(ctx context.Context, a finisher, f flags) int {
	winCtx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	res, err := c.windows(winCtx, a, gui.Options{Target: f.target, Log: a.Logger()})
	stop()
	if res.Started {
		status, ferr := a.Finish()
		if ferr != nil {
			c.say(app.Explain(ferr))
		}
		if err != nil {
			c.say(app.Explain(err))
		}
		return status
	}
	if err != nil {
		return c.fail(err)
	}
	if len(f.target) == 0 {
		return statusOK
	}
	return statusInterrupted
}
