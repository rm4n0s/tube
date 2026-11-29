// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/core/nstest"
	"github.com/rm4n0s/tube/internal/core/sandbox"
	"github.com/rm4n0s/tube/internal/core/storage"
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

// noErrorWindow is the error window of a test that has no error before the windows.
func noErrorWindow(t *testing.T) func(context.Context, string, gui.Options) error {
	return func(_ context.Context, sentence string, _ gui.Options) error {
		t.Errorf("the error window was opened: %s", sentence)
		return nil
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
			c := cli{env: os.LookupEnv, stdout: stdout, stderr: &errOut, windows: noWindows(t), errorWindow: noErrorWindow(t), check: checkSandbox, executable: os.Executable}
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
		// The window was closed before a profile was selected: nothing ran.
		{"with an application", []string{"ping", "-c", "1", "127.0.0.1"}, nil, []string{"ping", "-c", "1", "127.0.0.1"}, statusInterrupted},
		{"alone", nil, nil, nil, statusOK},
		{"windows that cannot open", nil, &errors.Error{Tag: "NoDisplay", Message: "no display"}, nil, statusFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storagetest.Isolate(t)
			var errOut bytes.Buffer
			opened := 0
			c := cli{env: os.LookupEnv, stdout: io.Discard, stderr: &errOut, errorWindow: noErrorWindow(t)}
			// The machine of the test may not allow the namespace: that is not what is tested.
			c.check = func(context.Context) error { return nil }
			c.executable = func() (string, error) { return "/opt/tube/gtube", nil }
			c.windows = func(ctx context.Context, a app.Application, opts gui.Options) (gui.Result, error) {
				opened++
				// gtube alone is the menu window, over the desk; with an application there is
				// no menu.
				if got, want := opts.Desk != nil, len(tt.wantTarget) == 0; got != want {
					t.Errorf("the windows got a desk: %v, want %v", got, want)
				}
				if opts.Desk != nil {
					// Nothing was looked for yet: the window does that, off its UI goroutine.
					if snap := opts.Desk.Snapshot(); snap.Scanned || len(snap.Apps) != 0 {
						t.Errorf("the desk was scanned before the window opened: %+v", snap)
					}
				}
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

func TestAnErrorBeforeTheWindowHasAWindow(t *testing.T) {
	denied := errors.New("TestNamespaceDenied", "this machine does not allow user namespaces")
	tests := []struct {
		name string
		args []string
		// check is the check of the machine; nil works.
		check func(context.Context) error
		// executable says where gtube is; nil says "/opt/tube/gtube".
		executable func() (string, error)
		// prepare changes the folders of the test before gtube runs.
		prepare func(t *testing.T, dirs storage.Dirs)
		// windowFails makes the error window fail too.
		windowFails  bool
		wantStatus   int
		wantSentence string
	}{
		{name: "an application that is not there", args: []string{"tube-test-no-such-program"}, wantStatus: 127, wantSentence: "tube-test-no-such-program"},
		{
			name: "a machine that does not allow the namespace", args: []string{"sh"}, check: func(context.Context) error { return denied },
			wantStatus: statusFailed, wantSentence: "this machine does not allow user namespaces",
		},
		{
			name: "and no display for the error window either", args: []string{"tube-test-no-such-program"}, windowFails: true,
			wantStatus: 127, wantSentence: "tube-test-no-such-program",
		},
		// gtube alone: the menu window needs the desk.
		{
			name: "a gtube that does not know where it is", executable: func() (string, error) { return "", os.ErrNotExist },
			wantStatus: statusFailed, wantSentence: "(GtubeExecutableUnknown)",
		},
		{
			name: "launchers that cannot be read",
			prepare: func(t *testing.T, dirs storage.Dirs) {
				// The folder of the launchers is a file.
				if err := os.WriteFile(filepath.Join(dirs.Config, "launchers"), []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantStatus: statusFailed, wantSentence: "The launchers cannot be read. (LauncherListFailed)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dirs := storagetest.Isolate(t)
			if tt.prepare != nil {
				tt.prepare(t, dirs)
			}
			if tt.executable == nil {
				tt.executable = func() (string, error) { return "/opt/tube/gtube", nil }
			}
			var errOut bytes.Buffer
			var shown []string
			c := cli{env: os.LookupEnv, stdout: io.Discard, stderr: &errOut, windows: noWindows(t), check: tt.check, executable: tt.executable}
			if c.check == nil {
				c.check = func(context.Context) error { return nil }
			}
			c.errorWindow = func(_ context.Context, sentence string, _ gui.Options) error {
				shown = append(shown, sentence)
				if tt.windowFails {
					return &errors.Error{Tag: "NoDisplay", Message: "no display"}
				}
				return nil
			}
			if got := c.run(context.Background(), tt.args); got != tt.wantStatus {
				t.Errorf("status %d, want %d (standard error: %s)", got, tt.wantStatus, errOut.String())
			}
			if len(shown) != 1 || !strings.Contains(shown[0], tt.wantSentence) {
				t.Errorf("the error window showed %q, want one sentence with %q", shown, tt.wantSentence)
			}
			// The same sentence is on standard error, for a start from a terminal.
			if len(shown) == 1 && !strings.Contains(errOut.String(), "gtube: "+shown[0]) {
				t.Errorf("standard error %q does not have the sentence of the window", errOut.String())
			}
			if tt.windowFails && !strings.Contains(errOut.String(), "gtube: no display") {
				t.Errorf("standard error %q does not say that the error window failed", errOut.String())
			}
		})
	}
}

// finished is an application whose windows started it: Finish gives its status.
type finished struct {
	app.Application
	status int
	err    error
	calls  int
	log    *slog.Logger
}

func (f *finished) Logger() *slog.Logger { return f.log }

func (f *finished) Finish() (int, error) {
	f.calls++
	return f.status, f.err
}

func TestTheStatusIsTheApplications(t *testing.T) {
	tests := []struct {
		name       string
		res        gui.Result
		winErr     error
		finishErr  error
		target     []string
		wantStatus int
		wantFinish int
		wantErr    string
	}{
		{"the application ran and ended with 3", gui.Result{Started: true, Ended: true}, nil, nil, []string{"sh"}, 3, 1, ""},
		{"the windows failed while it ran", gui.Result{Started: true}, &errors.Error{Tag: "TestLost", Message: "the display is gone"}, nil, []string{"sh"}, 3, 1,
			"gtube: the display is gone"},
		{"the end failed", gui.Result{Started: true}, nil, &errors.Error{Tag: "TestEnd", Message: "the namespace was not removed"}, []string{"sh"}, 3, 1,
			"gtube: the namespace was not removed"},
		{"closed before a profile was selected", gui.Result{}, nil, nil, []string{"sh"}, statusInterrupted, 0, ""},
		{"closed, without an application", gui.Result{}, nil, nil, nil, statusOK, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var errOut bytes.Buffer
			c := cli{stdout: io.Discard, stderr: &errOut}
			a := &finished{status: 3, err: tt.finishErr, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
			c.windows = func(_ context.Context, _ app.Application, opts gui.Options) (gui.Result, error) {
				// The windows log to the log of Tube.
				if opts.Log != a.log {
					t.Error("the windows did not get the log of Tube")
				}
				return tt.res, tt.winErr
			}
			if got := c.runWindows(context.Background(), a, flags{target: tt.target}, nil, nil); got != tt.wantStatus {
				t.Errorf("status %d, want %d", got, tt.wantStatus)
			}
			if a.calls != tt.wantFinish {
				t.Errorf("Finish was called %d times, want %d", a.calls, tt.wantFinish)
			}
			if !strings.Contains(errOut.String(), tt.wantErr) {
				t.Errorf("standard error %q does not have %q", errOut.String(), tt.wantErr)
			}
		})
	}
}

// The launchers run the program that made them: the desk gets its path, and the error of a
// program that does not know it has a route.
func TestOpenDesk(t *testing.T) {
	storagetest.Isolate(t)
	c := cli{env: os.LookupEnv, executable: func() (string, error) { return "", os.ErrNotExist }}
	_, err := c.openDesk(context.Background())
	appErr, ok := errors.FromError(err)
	if !ok || !appErr.HasRoute("cli.openDesk.GtubeExecutableUnknown") {
		t.Fatalf("unexpected error: %v", err)
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the error does not keep its cause: %v", err)
	}

	c.executable = func() (string, error) { return "/opt/tube/gtube", nil }
	d, err := c.openDesk(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snap := d.Snapshot(); snap.Scanned || snap.Bin == "" {
		t.Errorf("the snapshot of a desk that was just opened: %+v", snap)
	}
}

func TestTheTrayGetsTheIconOfTheLauncher(t *testing.T) {
	// An icon of a launcher, as gtube writes it (docs/SPEC.md §21.4); nothing of a real machine.
	const icon = `<svg xmlns="http://www.w3.org/2000/svg" width="48" height="48" viewBox="0 0 48 48">
<!-- tube-launcher: tube-ping -->
<rect width="48" height="48" fill="#ff0000"/></svg>
`
	tests := []struct {
		name string
		// program is the program that the record of the launcher names, from the path of ping;
		// "" makes no launcher.
		program  func(ping string) string
		inMenu   bool
		wantIcon bool
	}{
		{"the launcher of the application", func(ping string) string { return ping }, true, true},
		{"a launcher that is not in the menu", func(ping string) string { return ping }, false, false},
		{"the launcher of another program", func(ping string) string { return ping + "-other" }, true, false},
		{"no launcher", nil, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dirs := storagetest.Isolate(t)
			ping, err := sandbox.LookPath("ping")
			if err != nil {
				t.Skip("ping is not on this machine")
			}
			if tt.program != nil {
				record := `{"version": 1, "name": "tube-ping", "menu_name": "ping (Tube)",
 "app": {"kind": "program", "id": "ping", "program": ` + strconv.Quote(tt.program(ping)) + `},
 "gtube": "/opt/tube/gtube", "in_menu": ` + strconv.FormatBool(tt.inMenu) + `, "in_bin": true, "files": []}`
				writeTestFile(t, filepath.Join(dirs.Config, "launchers", "tube-ping", "record.json"), record)
				writeTestFile(t, filepath.Join(os.Getenv("XDG_DATA_HOME"), "icons", "hicolor", "scalable", "apps", "tube-ping.svg"), icon)
			}
			var errOut bytes.Buffer
			c := cli{env: os.LookupEnv, stdout: io.Discard, stderr: &errOut, errorWindow: noErrorWindow(t)}
			c.check = func(context.Context) error { return nil }
			c.executable = func() (string, error) { return "/opt/tube/gtube", nil }
			var got []byte
			c.windows = func(_ context.Context, _ app.Application, opts gui.Options) (gui.Result, error) {
				got = opts.TrayIcon
				return gui.Result{}, nil
			}
			if status := c.run(context.Background(), []string{"ping", "-c", "1", "127.0.0.1"}); status != statusInterrupted {
				t.Fatalf("status %d (standard error: %s)", status, errOut.String())
			}
			// The windows get the icon as the desk cleaned it: Tube's comment is not drawn.
			if found := bytes.Contains(got, []byte(`fill="#ff0000"`)); found != tt.wantIcon {
				t.Errorf("the windows got the launcher's icon: %v, want %v (%q)", found, tt.wantIcon, got)
			}
			if !tt.wantIcon && got != nil {
				t.Errorf("the windows got an icon: %q", got)
			}
		})
	}
}

// writeTestFile writes a file of a test, and the folders above it.
func writeTestFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}
