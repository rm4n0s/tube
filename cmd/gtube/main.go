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

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/core/sandbox"
	"github.com/rm4n0s/tube/internal/core/storage"
	"github.com/rm4n0s/tube/internal/desk"
	"github.com/rm4n0s/tube/internal/gui"
)

// TagGtubeExecutableUnknown is the Tag of a gtube that cannot say where its own program is: the
// launchers that it makes run that program.
const TagGtubeExecutableUnknown = "GtubeExecutableUnknown"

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
	// executable is the path of this program, which the launchers of the menu run
	// (docs/SPEC.md §21.4); the tests replace it.
	executable func() (string, error)
}

// run is the program with its arguments, environment and streams given, so that tests can call
// it. It returns the exit status. Every message of gtube is one line on standard error that
// starts with "gtube: ".
func run(ctx context.Context, args []string, env storage.Env, stdout, stderr io.Writer) int {
	c := cli{env: env, stdout: stdout, stderr: stderr, windows: gui.Run, errorWindow: gui.RunError, check: checkSandbox, executable: os.Executable}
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
// §20.1). sentence is the sentence of the error: the App's, or the desk's for an error of the
// menu. When that window cannot open either, the status stands. SIGTERM, SIGHUP and SIGINT close
// the window.
func (c cli) failBeforeTheWindow(ctx context.Context, err error, sentence string) int {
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
	var program string
	if len(f.target) > 0 {
		var err error
		if program, err = sandbox.LookPath(f.target[0]); err != nil {
			return c.failBeforeTheWindow(ctx, err, app.Explain(err))
		}
		if err := c.check(ctx); err != nil {
			return c.failBeforeTheWindow(ctx, err, app.Explain(err))
		}
	}
	// The lines of Tube are the events of the window, not lines of a terminal.
	a, err := app.Open(ctx, app.Options{Env: c.env, Argv: f.target})
	if err != nil {
		return c.failBeforeTheWindow(ctx, err, app.Explain(err))
	}
	// Without an application gtube is the menu window: it needs the desk, and nothing of the
	// namespace, because nothing runs (docs/SPEC.md §21.6).
	var menu desk.Desktop
	var trayIcon []byte
	if len(f.target) > 0 {
		trayIcon = c.launcherIcon(ctx, program, f.target[1:], a.Logger())
	} else {
		d, err := c.openDesk(ctx)
		if err != nil {
			status := c.failBeforeTheWindow(ctx, err, desk.Explain(err))
			if err := a.Close(); err != nil {
				c.say(app.Explain(err))
			}
			return status
		}
		menu = d
	}
	status := c.runWindows(ctx, a, f, menu, trayIcon)
	if err := a.Close(); err != nil {
		c.say(app.Explain(err))
	}
	return status
}

// openDesk opens the desk of the menu window, for the launchers that run this program.
func (c cli) openDesk(ctx context.Context) (*desk.Desk, error) {
	gtube, err := c.executable()
	if err != nil {
		return nil, errors.NewErr(TagGtubeExecutableUnknown, err)
	}
	return desk.Open(ctx, desk.Options{Env: c.env, Gtube: gtube})
}

// launcherIcon is the icon of the launcher that runs program, for gtube's tray while it runs
// (docs/SPEC.md §20.5), or nil: the tray then shows Tube's logo. args are the program's
// arguments, which name the application when the program is flatpak. It reads the launchers'
// records and one icon, before the window opens. A failure only goes to the log of Tube: the
// application runs all the same.
func (c cli) launcherIcon(ctx context.Context, program string, args []string, log *slog.Logger) []byte {
	d, err := desk.Open(ctx, desk.Options{Env: c.env})
	if err == nil {
		var icon desk.Icon
		if icon, err = d.ProgramIcon(ctx, program, args); err == nil {
			return icon.SVG
		}
	}
	if log != nil {
		log.Warn("the icon of the launcher cannot be read; the tray shows Tube's logo", "err", err)
	}
	return nil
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
// one was started (0 without an application). menu is the desk of the menu window, or nil;
// trayIcon is the icon of the application's launcher for the tray, or nil.
func (c cli) runWindows(ctx context.Context, a finisher, f flags, menu desk.Desktop, trayIcon []byte) int {
	winCtx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	res, err := c.windows(winCtx, a, gui.Options{Target: f.target, Log: a.Logger(), Desk: menu, TrayIcon: trayIcon})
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
