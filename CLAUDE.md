# CLAUDE.md

Guidance for Claude Code when working in this repository (Go, hosted on GitHub). The development process, the error handling and the way the TUI is built and tested are those of [Cave](https://github.com/rm4n0s/cave)'s `CLAUDE.md` (the user, 2026-11-25: "first use the CLAUDE.md of the \"cave\" project from my repos that is using TUI"), adapted to this project.

## Project
Tube runs one application through a VPN, and only that application: `tube firefox` or `tube ping -c 3 example.com` opens a terminal UI where the user keeps OpenVPN profiles (`.ovpn`: add, look at, change, delete) and selects one; Tube connects to it and starts the application so that all of its network goes through the VPN, and nothing else of the machine does (the user, 2026-11-25). The TUI stays open while the application runs, with tabs for the connection and its traffic, for the application's output, and for switching to another profile or disconnecting (the user, 2026-11-25), and it closes by itself when the application has ended (the user, 2026-11-25: "when firefox or other application is closed, then close the tube too"); `tube --profile <name> <application>` runs it without a TUI, on the user's terminal. The OpenVPN client is [gopenvpn-conn](https://github.com/rm4n0s/gopenvpn-conn), the user's library; the TUI is built on Bubble Tea and Lip Gloss. It needs no root: the application runs in a private user and network namespace whose only way out is a TUN device that Tube feeds from the VPN connection, so nothing of the machine's network configuration changes. Tube was for Linux only (the user, 2026-11-25: "a CLI tool for linux"); it also runs on macOS from M8 (the user, 2026-11-29: "can you make tube work on mac ?", then "Admin helper (A)"), where a helper that runs as root, installed once by the user with `sudo tube --install-helper`, makes the device and the firewall rules, and pf picks the application's packets out by a group of its own (`docs/SPEC.md` §19). The program is `tube`, as the repository (the user, 2026-11-25).

**`gtube`** is a second program of this repository: Tube with windows (the user, 2026-11-29: "a new binary called gtube that will work only on linux and will work like my other project called jailcat which means it will create apps on desktop menu based on existing apps but will run from specific vpn and on their app's logo will have the logo of tube"; "when an app (with tube logo on it) pressed, it will open a gui from tube to select the VPN before starting the app"). `gtube <application>` opens a window to select the VPN and to keep the profiles, runs the application through that VPN, shows the connection, the traffic and the output as the TUI does, and goes to the tray when its window is closed; `gtube` alone lists the applications of the desktop and makes menu entries that run them through Tube, with Tube's logo on their icons, as [Jailcat](https://github.com/rm4n0s/jailcat) does for firejail. Its windows are built on [Glutter](https://github.com/rm4n0s/glutter), the user's library. It shares everything below the user interface with `tube` (SPEC §20, §21).

**`docs/SPEC.md` is the source of truth.** Read the sections that cover a task before starting it. If the code and the spec disagree, or a task needs a decision the spec doesn't make, ask instead of guessing. When a decision changes, update the spec on the same branch.

**Flatpak applications** run through Tube too, and gtube makes menu entries for them (the user, 2026-11-30: "make it work with flatpak applications"): `tube flatpak run <application>` (SPEC §8.9). Snap applications do not.

## License
This repository is **GPL-2.0-only** (the user, 2026-11-25), because gopenvpn-conn is: a program that uses it and is distributed must be under the GPL-2.0 as a whole. `LICENSE` is the text of the GPL version 2.
- Every Go file starts with `// SPDX-License-Identifier: GPL-2.0-only`
- A new dependency needs a license that can be combined with GPL-2.0-only (MIT, BSD, ISC). Apache-2.0 cannot, without an exception: ask first. `vpnnet` of gopenvpn-conn brings gVisor (Apache-2.0) and is not used here
- `NOTICE` has the one exception (the user, 2026-11-29, asked: "Glutter + NOTICE"): the Apache-2 linking exception of OpenVPN and gopenvpn-conn, given for Tube's own code too, because Glutter brings `purego` (Apache-2.0) into `gtube`. It covers that, not any other Apache-2.0 library: still ask. `tube` links nothing under Apache-2.0 (archtest keeps Glutter out of it). `NOTICE` also names what Tube is built from; a new dependency or code taken from another project is added there
- "OpenVPN" is a trademark of OpenVPN Inc: the documentation says that Tube connects to OpenVPN servers, never that it is OpenVPN or is endorsed by it

## Commands
- Build: `go build ./...`. Tube is cgo-free; `CGO_ENABLED=0 go build ./...` must always work
- Build the program: `go build -o tube ./cmd/tube`, then `./tube firefox`
- Build gtube: `go build -o gtube ./cmd/gtube` (no cgo either)
- Test all: `go test -race ./...` (the race detector needs cgo, so this one needs a C compiler)
- Test the cgo-free path: `CGO_ENABLED=0 go test ./...`
- Test one package: `go test ./internal/core/profiles -run TestName -v`
- Tests against a real OpenVPN server: `scripts/vpn-ns.sh -- go test -race -p 1 -tags tube_server ./...` (a private user and network namespace, no root; the tests start and stop `openvpn` themselves, on the loopback of that namespace; `-p 1` because the servers of two packages would share the namespace's network)
- Update golden files: `go test ./internal/tui -run Golden -update-goldens`, then review every changed file (the golden files of the TUI are text)
- Update the golden images of gtube: `go test ./internal/gui -run Golden -update-goldens`, then open and look at every changed PNG
- Tests that open a real window (tag `tube_display`), only in a headless compositor: `scripts/headless.sh -- go test -tags tube_display ./internal/gui/... ./cmd/gtube/...`
- gtube end to end, the real program in a window against the real server: `scripts/vpn-ns.sh -- scripts/headless.sh -- go test -race -tags tube_server,tube_display ./cmd/gtube/...`
- All the checks of "Definition of done" in one command: `scripts/checks.sh`
- Heavy commands (full test runs, lint, the tests against the real server): through `scripts/heavy.sh`, see "Memory (OOM)"; `scripts/checks.sh` does it itself
- Vet: `go vet ./...`
- Lint: `golangci-lint run`
- Format: `gofmt -w assets cmd internal`
- Run it: `go run ./cmd/tube <application> [arguments]` (it uses your real profiles)
- Run it isolated from your profiles: `scripts/isolated.sh [--config <fixture dir>] -- go run ./cmd/tube <application> [arguments]`
- Make a proof of the TUI: `scripts/tui-proof.sh <out.txt> ...` (docs/IMPLEMENTATION.md "Proof methods")
- Make a proof of gtube: `scripts/gui-proof.sh <out.png> ...` (the real gtube, isolated, in a headless compositor; never on the user's desktop)
- Run gtube isolated by hand: `scripts/isolated.sh -- go run ./cmd/gtube [<application>]` opens a window on the user's desktop: only when the user asks for it
- After changing dependencies: `go mod tidy`
- macOS (from step 8.2): `GOOS=darwin go build ./...` and `GOOS=darwin go vet ./...` on Linux, and on the Mac the plain `go test -race ./...`; the tests that need root: `scripts/mac-root.sh` (from step 8.4), run in the Terminal panel, where the user types the password ("Security" below); the tests against a real OpenVPN server on the Mac (from step 8.7; the server runs in the Linux VM of UTM, SPEC §19.13): `scripts/mac-vm-server.sh start` from the agent's shell (it prints a folder), then `scripts/mac-root.sh --vm <that folder>` in the Terminal panel, then `scripts/mac-vm-server.sh stop <that folder>`; the Linux tests in that VM: `scripts/linux-vm-tests.sh`

A script that a step of `docs/IMPLEMENTATION.md` adds does not exist before that step.

## Definition of done
Before reporting a task as finished, run `gofmt` (on `assets`, `cmd` and `internal`), `go vet ./...`, `golangci-lint run` and `go test -race ./...`, and fix anything they report. Say so explicitly if any step was skipped or failed. Also:
- `CGO_ENABLED=0 go build ./...` and `CGO_ENABLED=0 go test ./...` pass (proves Tube stays cgo-free)
- From the step that adds them: `scripts/vpn-ns.sh -- go test -race -p 1 -tags tube_server ./...` passes, and so does gtube end to end (`scripts/vpn-ns.sh -- scripts/headless.sh -- go test -race -tags tube_server,tube_display ./cmd/gtube/...`)
- `scripts/error-tags.sh --untested` prints nothing (every error Tag has a test that asserts its route; `docs/ERROR-TAGS-UNTESTED.md` is the only exception list)
- Every new exported identifier has a doc comment, and every Go file has its SPDX line
- Every changed golden file has been looked at, not just regenerated
- `pgrep -a openvpn`, `pgrep -a tube` and `pgrep -a 'sway|gtube'` show nothing left of the task

`scripts/checks.sh` runs all of them in this order and stops at the first that fails.

## Layout
- `cmd/tube/` is the `main` package
- `internal/core/...` is everything that is not UI: storage, the profiles, the VPN connection, the namespace and its TUN device, the application that is run, its pseudo-terminal and the log of its output. It never imports Bubble Tea, Lip Gloss or `internal/tui`, so it is tested without a UI
- `internal/app/` is the application behind the TUI: it owns the core's objects and gives the TUI snapshots, commands and change events. It imports the core and no UI library
- `internal/tui/...` is the terminal UI on Bubble Tea. It imports `internal/app`, and nothing imports it but `cmd/tube`
- `cmd/gtube/` is the `main` package of gtube
- `internal/gui/...` holds the windows of gtube, on Glutter. It imports `internal/app` and `internal/desk`, and nothing imports it but `cmd/gtube`
- `internal/desk/` is the application behind gtube's menu window: the applications of the desktop and the launchers. It imports the core and no UI library
- `internal/core/desktopentry`, `deskapps`, `icons` and `launchers` read the desktop's files and write the launchers (SPEC §21); the first three are taken from Jailcat
- `internal/core/flatpak` takes the command line `flatpak run ...` apart (SPEC §8.9); it reads words only
- `assets/` holds the files that are built into the programs (`embed`): Tube's logo as the badge of an icon and as the icon of the tray. Package `assets` imports nothing of the module; its `README.md` says how each file is made
- `internal/archtest/` checks the package boundaries and forbidden imports, and holds the error-tag tool
- `docs/SPEC.md` is the specification; `docs/IMPLEMENTATION.md` is the step-by-step plan; `docs/IMPLEMENTED.md` logs finished steps; `docs/implemented-proof-images/` holds each step's proofs
- `scripts/` holds helper scripts
- Tests live next to the code (`foo_test.go`); golden files live in `testdata/goldens/` of their package
- The exact package list is defined in `docs/SPEC.md`

## Go conventions
- Never ignore a returned error; handle it or return it
- Pass `context.Context` as the first parameter of anything that does I/O (files, processes, network). Name it `ctx`
- Tests are table-driven
- No global mutable state and no singletons. Package-level read-only values are fine and are never reassigned
- Prefer the standard library. Allowed dependencies: `github.com/rm4n0s/gopenvpn-conn` (v1.0.4 or newer; the packages `openvpn` and `ovpn`, not `vpnnet`), `github.com/rm4n0s/errors`, `golang.org/x/sys`, `charm.land/bubbletea/v2` and `charm.land/lipgloss/v2` (only under `internal/tui` and `cmd/tube`), `github.com/rm4n0s/glutter` (v1.17.19 or newer; only under `internal/gui` and `cmd/gtube`), and what these bring in. A step that first imports one of them adds it with `go get <module>@<version>`. Ask before adding any other
- **No cgo**: never write `import "C"`. If a C library is ever needed, ask first
- Linux and macOS: code that needs Linux (namespaces, TUN, netlink) is in `_linux.go` files or in packages that only build for Linux; code that needs macOS (the helper, utun, pf, the launcher) is in `_darwin.go` files or in `internal/core/helper`. What can be plain Go (the messages, the text of the rules of pf, the rewriting of addresses, the SOCKS proxy) has no OS tag, so it is tested on both. Nothing is written for a third system until the user asks
- gtube is for Linux only (the user, 2026-11-29: "will work only on linux"): every Go file of `cmd/gtube` and `internal/gui` has `//go:build linux` (or a name that ends with `_linux.go`), so that a build and the tests on the Mac leave gtube out; `internal/archtest` checks it (SPEC §4.2 rule 13). What gtube shares with `tube` (`internal/app`, the core) builds for both
- Only Bubble Tea's `Update` touches the TUI's model. Other goroutines (the VPN connection, the application that runs, timers) hand work over through a `tea.Msg`
- Only the UI goroutine touches the widgets of gtube. Work runs in `State.Go` (its `ctx` ends with the state) and comes back through `SetState`; a goroutine that is not a state's hands over with the binding's `Post` ("Using Glutter")
- Long-running work (connecting, reading a file, waiting for the application) never blocks the UI, and takes a `ctx` so it can be cancelled
- Every goroutine and every process has an owner that stops it: when Tube returns, the VPN connection is closed, the namespace is gone and no child is left
- When gopenvpn-conn is missing something or has a bug, work around it in Tube without stopping, mark the workaround with a `// gopenvpn-conn:` comment that says what it works around and what the library should provide instead, and list it in `docs/GOPENVPN-CONN-ISSUES.md` (create the file with the first entry; mention new entries in the report at the end of the task), so that it can be fixed in the library later
- Read the source of a library in the Go module cache when its behavior is unclear (`go list -m -f '{{.Dir}}' github.com/rm4n0s/gopenvpn-conn`); gopenvpn-conn's `README.md` and `docs/SPEC.md` describe its use and design

## Using Glutter
- Glutter v1.17.19 or newer (the tray of a hidden window follows the state from that version on). The windows import one package, `m "github.com/rm4n0s/glutter/material"`; SVG images are drawn with `github.com/rm4n0s/glutter/svg`; the tray, the notifications and the file chooser are in `github.com/rm4n0s/glutter/desktop`
- Write gtube's own widgets the way Glutter's are: `NewX(required..., opts ...XOpts) *X`, required parameters positional, optional ones in a trailing options struct, `child` and `children` last. Name a `BuildContext` `bc`, never `ctx`
- Glutter's source is in the module cache (`go list -m -f '{{.Dir}}' github.com/rm4n0s/glutter`); read its `docs/GUIDE.md`, the part of `docs/SPEC.md` and the example (`examples/tray`, `examples/todo`) before using a part of it for the first time. Do not trust memory: it changes fast
- A plain `go build` and a plain `go test` are release builds of Glutter: no asserts, no `GLUTTER_DEV_*` hooks, and `foundation.SetDebugDefaultTargetPlatformOverride` panics. gtube's tests need none of it: on Linux a test's target platform is Linux (`guitest.New` fails the test when it is not), so `go test ./...` runs them as they are, with no build tag
- The engine of Glutter logs through the logger that `gui.Run` gives it, never through `slog.Default()`: what would log there by itself is turned off (`Gamepads: "off"`). Nothing of gtube is written on the terminal but its own `gtube: ` lines
- Glutter belongs to the user. When it lacks something gtube needs or has a bug, don't work around it quietly: tell the user what is missing, with a minimal example, and ask how to go on (as Jailcat's CLAUDE.md says)
- A command that calls the App or the desk from a widget is handed over with `errors.Async` in the method that starts it (the method that the tap or the key calls), and its result runs inside `State.Go`, which brings the error back with `SetState`: the route of the error then starts at that method. `internal/gui/work.go` (step 9.2) has the one helper for it; no page starts a goroutine another way
- No other SVG rasterizer, no other widget library, no web view

## Error handling
Use `github.com/rm4n0s/errors` for all errors. Never use `fmt.Errorf`, and never import the standard library `errors` package: this package re-exports `errors.Is`, `errors.As`, `errors.Unwrap` and `errors.Join`, so a single import covers everything. Read `AI_GUIDE.md` of github.com/rm4n0s/errors (in the Go module cache: `go list -m -f '{{.Dir}}' github.com/rm4n0s/errors`) before writing error code.

**Creating errors**
- New failure with a fixed message: `errors.New("Tag", "message", "key", value, ...)` (all metadata in this one call, never `New(...).SetMetadata(...)`)
  - Tag: short PascalCase name of the failure, e.g. `ProfileReadFailed`
  - Trailing arguments are key/value metadata pairs, e.g. `"path", path`
- New failure with a formatted message: `errors.NewErrf("Tag", "format %s", arg)`
- Wrapping an error that is NOT already an `*errors.Error` (stdlib, `x/sys` or Bubble Tea errors that are not from this package): `errors.NewErr("Tag", err)`. Add metadata with one `.SetMetadata("key", value, "key2", value2)` call (a later call merges into the metadata, it does not replace it, but use one call unless the data only becomes available later)
- Every `New`, `NewErr` and `NewErrf` call captures the stack at that point
- Construct the error in the function that detects the failure, never in a helper that only builds it (`errNoProfile()`, `fail(tag, msg)`): the route is the stack at the constructor, so a helper puts its own name in every route. The tag is a string literal at the call
- Sentinels are struct literals, `&errors.Error{Tag: "X"}`, never a package-level `errors.New`: its stack is `init`, so every route through it is wrong
- Never put a secret in a message or in metadata: no private key, password, token or static key, and no line of a profile (it may be one of them)

**Propagating errors**
- If the error already came from this package, return it untouched: `return err`. Re-wrapping it would replace the Tag and the stack and break route tests. The errors of gopenvpn-conn are `*errors.Error` too: return them untouched, and branch on the `Tag...` constants of its packages
- Functions return the plain `error` interface, never `*errors.Error` (avoids the non-nil-interface-holding-nil-pointer bug)
- `errors.FromError(err)` is a plain type assertion. It fails if something else wrapped the error, so don't wrap these errors with anything

**Goroutines**
- A goroutine has its own stack, so an error that is made in it has a route without the function that started it. Hand the work over through `errors.Async` (github.com/rm4n0s/errors v0.3.1 or newer): call it in the function that starts the work, and run its result in the goroutine:
  ```go
  waitApp := errors.Async(s.waitApp) // in Start, which starts the goroutine
  go func() {
      s.appErr = waitApp()
      close(s.appEnded)
  }()
  ```
  The route then reads as if that function had called the work itself (`Start->Session.waitApp->Sandbox.Wait.SandboxKeeperLost`), with nothing of the goroutine in it. Never call `errors.Async` inside the goroutine: the function that started it is then lost
- The work must **return** the error: one that it sends on a channel or stores itself does not pass through `errors.Async`. A value that the work produces is assigned to a variable from inside the closure
- Work that another goroutine does later, for a caller that waits for it (a command to the session's controller: `Session.Use`), is handed over where it is asked for, not where the loop that runs it was started: the route starts at the caller
- A command of the TUI that calls the App is such work: Bubble Tea runs a `tea.Cmd` in a goroutine, and `Update` gets the error in a message. `errors.Async` is called in the function that makes the command, which `Update` calls, and the command runs its result: `connect := errors.Async(func() error { return a.Connect(ctx, id, creds, remember) })`, then `return m, func() tea.Msg { return connectedMsg{err: connect()} }`
- `errors.Async` changes the error that the work returns: it replaces the top of its stack. So only an error that this goroutine alone holds is returned through it. An error that a library keeps and gives to several goroutines is not: gopenvpn-conn gives the error that ended a connection to `Read` and to `Write` alike, so the pump ends with the tunnel's error directly, and returns through `errors.Async` only the errors that it makes itself (`internal/core/pump`)
- An `*errors.Error` is not safe for concurrent use: no `SetMetadata`, `RemoveMetadata` or `SetMessage` on an error that another goroutine can still reach, and never on a sentinel
- `errors.AsyncRecover` is `errors.Async` that also turns a panic of the work into an error with the Tag `errors.TagPanic`. It changes a crash into an error: use it only where the spec says that a panic there must not end Tube. Nothing does today
- When several goroutines can fail and each of their errors matters, collect what they return and combine it with `errors.Join`; the caller then reads them with `errors.All(err)`, because `errors.FromError` does not look inside a joined error. Nothing in Tube joins errors today: the pump ends with the first failure (SPEC §9)
- A goroutine whose errors never leave it needs nothing

**Inspecting errors**
- `appErr, ok := errors.FromError(err)`, then use `appErr.Tag`, `appErr.Metadata`, `appErr.Message`
- Use `errors.Is` / `errors.As` / `errors.Unwrap` for the underlying cause stored in `OriginalErr`
- `errors.All(err)` returns every `*errors.Error` inside a joined or wrapped error, the outermost first

**Testing errors**
- Every new failure case gets its own unique Tag and a test that asserts the route, not just that an error occurred:
  ```go
  appErr, ok := errors.FromError(err)
  if !ok {
      t.Fatalf("expected *errors.Error, got %T", err)
  }
  if !appErr.HasRoute("Store.Add->Check.ProfileParseFailed") {
      t.Errorf("unexpected failure path: %s", appErr.Route())
  }
  ```
- A route lists the call chain from outermost to innermost (`Type.Method` or `Func`, joined by `->`) and ends with the Tag. `HasRoute` matches by substring. It has no frame of the Go runtime (`goexit`, `gopanic`, ...)
- An error that crosses goroutines gets a test of its whole route, from the function that handed the work over down to the Tag (`"Session.Use->Session.Use.func1->controller.use->...->Sandbox.configure.SandboxConfigureFailed"`): the test makes the error where the work runs, in a goroutine of its own, and reads it where it arrives. An error that is only logged there is read back from the log
- Log errors with `slog`, passing the error as an attribute (`l.Error("failed", "err", err)`): `*errors.Error` is a `slog.LogValuer`, so the log gets the Tag, Route, Metadata and stack frames, and the logged object can be replayed in a test via `errors.ErrorJson` and `errors.FromJson`. Do not call `ToJson` or `json.Marshal` on an error yourself

## Security
Tube exists so that an application's traffic goes through the VPN and nowhere else, and it keeps profiles that hold private keys. These rules come before convenience:
- **No leak.** The application's namespace has the loopback and the tunnel, and nothing else: no other interface, no route but into the tunnel, and no way to the machine's own resolver. Never add a path that lets the application reach the network outside the tunnel, not even behind a setting
- **Closed when the VPN is down.** Before the VPN is connected, after it has ended, after the user disconnected, and while another profile is being put in its place, the application has no network at all. Never fall back to the machine's network, and never start the application outside the namespace when something fails: report the error instead
- **The names too.** The application looks names up at the DNS servers of the VPN (or the ones the user set for the profile), through the tunnel. The machine's `resolv.conf` and the socket of its resolver are not visible in the namespace
- **No root.** Never `sudo`, never a setuid helper, never a capability on the binary, and no change to the machine outside the private namespace: no TUN device, address, route, firewall rule or DNS setting of the machine. The application runs as the user who started Tube, with that user's rights
- **macOS is the one exception to "No root"** (the user, 2026-11-29, chose the admin helper): the helper of SPEC §19, which the user installs with `sudo tube --install-helper`, runs as root, and the launchers are setgid copies that it owns. Tube itself never runs `sudo` and never asks for the Mac's password. The helper does only what SPEC §19.5 lists, runs only the four programs of SPEC §4.2 rule 5, writes its rules of pf from checked values only, and serves a slot only to its user. On macOS "no network" means the slot's rules of pf that drop the group's TCP and UDP: every change to them gets a test of the refusal, run as root (`scripts/mac-root.sh`), and the application is never started before the probe of SPEC §19.8 was seen
- **Root on the Mac, for the agent**: a command that needs root (the tests of `scripts/mac-root.sh`, an experiment that a step of M8 names) is run in the Terminal panel, where the user types the password; the agent never types or stores it, runs nothing else as root, and stops to ask when a step needs root for something it does not name
- A change to the namespace, to the routes, to the DNS or to what happens when the VPN ends gets a test of the refusal (the traffic that must not pass does not pass), not only of the success
- The profiles, and every file that holds a key or a password, are written with mode 0600 in folders of mode 0700, atomically. Tests assert the modes
- A key, a password or a token is never logged, never put in an error and never drawn; a password field shows a `*` for each character, never the characters (the user, 2026-11-25: "the password show ******** and not empty"). The text of the clipboard, which the menu of a field reads, may be one of them: it is never drawn or logged either. What a drag of the mouse copies is only what the screen draws there, so a password is copied as its stars; the copied text is never logged
- Everything that comes from a profile or from the VPN server (names, remotes, pushed options, messages of the server) is hostile text: bounded in size, and passed through `sanitize.Display` before it is stored in a name, logged or drawn, so no control character or escape sequence reaches the terminal or a log. What the application prints is hostile text too: the TUI draws only the plain lines that `termlog` made of it
- A profile is only parsed, by `ovpn`: Tube never runs a command that a profile names (`up`, `down`, `script-security`, ...) and never reads a file that a profile names outside the folder it was imported from
- `InsecureSkipVerify` and the like appear only in `_test.go` files
- What gtube installs for the desktop (SPEC §21.4) holds no secret and no profile: a launcher only runs `gtube <application>`. Every value that goes into such a file is escaped by the one function for that format (POSIX single quotes for the launcher, the Desktop Entry Specification's rules for a desktop entry and its `Exec`, XML for the icon), each tested with spaces, quotes, `$`, backticks, new lines, `%` and names that are not ASCII; a value that cannot be written safely is an error, never dropped or trimmed. What is read from a desktop entry or an icon of the machine is hostile text: bounded, sanitized before it is drawn or logged, and an SVG keeps no script, no event attribute and no reference that leaves the file
- gtube never writes over a file it did not make and removes only what it made (the header and the record of SPEC §21.4), and writes nowhere but Tube's folders and the user's own folders of the desktop: never `/usr`, `/etc`, a system menu, `update-desktop-database` or `sudo`

## Git and GitHub
- Never commit or push directly to `main`; work on a branch named `feat/...` or `fix/...`
- **Exception:** if `docs/IMPLEMENTATION.md` exists, follow its Rules section for the steps it lists. Each step is done on its own branch, one at a time. A finished step (all Definition-of-done checks passing, its entry added to `docs/IMPLEMENTED.md` on that branch) is fast-forward merged into the local `main`, without a PR, and tagged `step-<id>` locally. **GitHub gets milestones, not steps:** `main` and the tags are pushed once, when the last step of a milestone (a `## M<n>` section of `docs/IMPLEMENTATION.md`) is merged. Never commit work for a step directly on `main`. Everything not covered by that file (other changes, fixes outside the listed steps) still follows the rule above
- **A finished milestone is merged, tagged and published without asking** (the user, 2026-11-25, asked whether to keep Cave's rule: "Keep it, as in cave"): when the last step of a milestone is on the local `main`, tag that commit with the milestone's version and push `main` and the tags to GitHub, then go on with the next milestone. Do not ask for confirmation or for the version number
- **The version of a milestone** is `v0.<n+1>.0` for milestone `M<n>` (M0 is `v0.1.0`, M1 is `v0.2.0`, ...), tagged with `git tag -a v0.<n+1>.0 -m "M<n>: <title>"`. A publish of `main` between two milestones (a fix outside the steps that the user asked to publish) takes the next patch number of the last version (`v0.2.1` after `v0.2.0`). `v1.0.0` and anything else outside this scheme is the user's decision: ask
- The last step of milestone `M<n>` sets `devVersion` of `internal/app/version.go` to `0.<n+2>.0-dev`, the version the next milestone develops, in its own commit
- Commit messages: imperative mood, e.g. "Add the profile store"
- PRs: short description, link the issue (`Closes #123`), keep them small
- No `.github/` directory and no GitHub Actions workflows: never add them. The Definition-of-done checks are run locally

## Working through the steps
- **Never stop until every step in `docs/IMPLEMENTATION.md` is implemented** (through the last one in the file; as the plan grows, the last step moves). A finished step is never the end of a turn: the turn's last action is a tool call that works on the next step, not a summary. Do not write "starting the next step now" and then end the turn; start it. Report a finished step (and a published milestone) in one or two lines in the middle of the work, and keep working
- **One agent only**: the session works on the steps itself, one at a time; it does not hand work to subagents
- Don't stop to ask for confirmation, and don't end a turn with a question such as "Should I start the next step?", until every step in `docs/IMPLEMENTATION.md` is finished (through the last one). After a step is merged (or a milestone published), report it briefly and start the next step in the same turn
- The only reasons to stop are the ones `docs/IMPLEMENTATION.md` names: an ambiguous step, a wrong spec, a missing tool, a new dependency, `sudo` (on the Mac: waiting while the user types the password for a command the step names is not a stop), a check that keeps failing, a push of a milestone that keeps failing (the push itself needs no question), and a step that says **ask the user**. Then stop, ask, and continue with the same step after the answer
- **Manual checks** don't stop the work (what only a real VPN provider or a real desktop application shows, such as `tube firefox`): add them to `docs/MANUAL-CHECKS.md` (create it if needed) with the step id and the exact command for the user, write "pending, see docs/MANUAL-CHECKS.md" in the step's `IMPLEMENTED.md` entry, and go on. When the user answers, record the answer in that entry and remove the item from the list (delete the file when it is empty)
- A request such as "publish to main" that is already satisfied gets a one-line answer, then work continues with the next step

## Don't
- Don't edit generated files (`*_gen.go`); regenerate them with `go generate ./...`
- Don't commit secrets, `.env` files, real `.ovpn` profiles or keys of real deployments. Keys and profiles in `testdata` are generated for the tests, say so in a `README` next to them, and are used nowhere else
- Don't let a Bubble Tea or Lip Gloss type appear in `internal/core` or `internal/app`
- Don't leave processes running: every Tube instance, `openvpn` server, tmux server or application started for a test, a proof or a check is stopped when it is no longer needed (run it under `timeout -k`, in its own process group), and `pgrep -a` shows nothing left before a task is reported done
- Don't touch the network configuration of the machine: no TUN device, address, route, firewall rule or `tc` rule outside a private namespace, and never `sudo`. On the Mac the root tests make utun devices and rules of pf, only through the test helper of SPEC §19.13, and remove them; nothing else of the machine's network is changed, and the real helper is installed only by the user
- Don't connect to a VPN server on the internet from a test, a proof or a check: they talk to servers they start themselves on the loopback of a private namespace, or, on the Mac, in the Linux VM of SPEC §19.13
- Don't start the user's applications from a test, a proof or a check (no `firefox`, no desktop application: the user works on this desktop and sees every stray window). They run small commands of their own choosing (`ping`, a program the test builds)
- Never look for, list, open or read files outside this project folder (no home-directory keys, profiles, configs, logs or other projects). If something outside it is needed, ask the user to provide it. Exceptions: dependency source in the Go module cache (including gopenvpn-conn's), and temporary folders your own tests and scripts create
- Never let a test, proof or check use the user's real Tube profiles, configuration or state: Go tests isolate the folders (`storagetest.Isolate`), and scripts run the program through `scripts/isolated.sh`, `scripts/tui-proof.sh` or `scripts/gui-proof.sh`
- Never let a test, proof or check write into the user's real menu, bin folder or icons (`~/.local/share/applications`, `~/.local/bin`, `~/.local/share/icons`), or read the machine's own applications and icons: tests use fixtures in `testdata/` and folders under `t.TempDir()`. Never run a launcher that was installed into the real home
- Never let a test, proof or check read the machine's Flatpak applications, or start one: the tests of Flatpak build and install an application of their own into an installation of their own (`internal/core/flatpak/flatpaktest`), with no session bus or one that the test starts
- Never open a window on the user's desktop from a test, a proof or a check: gtube runs there only inside a headless compositor (`scripts/headless.sh`, `scripts/gui-proof.sh`), with a session bus of its own. Widget tests need no display at all
- Don't let a Glutter type appear in `internal/core`, `internal/app` or `internal/desk`
- Never let a test, proof or check listen on anything but `127.0.0.1` or `::1` (or an address inside a private namespace), or on a fixed port: ask for port 0 and read the port back

## Memory (OOM)
A run that uses too much memory is killed by the OS (exit 137) and takes the session with it. Be careful:
- Run the race tests with `GOMEMLIMIT=3GiB go test -race -p 2 ./...`. At most two heavy test or build commands run at the same time on this machine, counting those of every agent; the tests against the real server go alone. `scripts/heavy.sh -- <command>` enforces it: it waits for one of two machine-wide slots, and `scripts/heavy.sh --alone -- <command>` takes both. Run every full test run (`./...`) and `golangci-lint run` through it
- Never run Go fuzzing (`-fuzz`) without `-parallel=1`, a short `-fuzztime` (30s at most) and a memory limit (`GOMEMLIMIT=2GiB`, `ulimit -v`); each fuzz worker grows its own memory. Prefer the seed corpus and seeded random tests
- Run the tests of one package (`go test ./internal/core/profiles`) while working; run `./...` only for the final checks
- Tests, proofs and scripts that start `openvpn`, Tube, tmux or an application run under `timeout -k`, and a test that builds big inputs (large profiles, floods of packets) keeps them bounded
- If a command is killed (137), find out why before running it again: it may be a real memory bug (unbounded growth) that needs a fix and a regression test

## Testing notes
- The core and `internal/app` are tested with plain Go tests; no UI needed. What can be tested without a namespace is: the profile store against folders under `t.TempDir()`, the pump of packets against an in-memory tunnel
- Tests of the namespace (the TUN device, its addresses and routes, the DNS files, the application that runs inside) make their own private user and network namespace, with no root, and skip, saying why, on a machine that does not allow it. They run small commands of their own, never the user's applications
- Tests that need the real OpenVPN server carry the `tube_server` build tag and run under `scripts/vpn-ns.sh`: they make the certificates and keys in Go, start `openvpn` on the loopback of the private namespace, and skip when `openvpn` is missing. They never connect to a server on the internet. "The application's traffic goes through the VPN" counts as implemented when such a test shows it, and "nothing leaks" when a test shows the refusal
- TUI tests drive the Bubble Tea model directly (`Update` with key, mouse and window-size messages, then compare `View`) with a fake clock, a fixed color profile and the fake application of `apptest`; golden files are text, without the colors. The add page of the tests lists folders held in memory, never the machine's, and their clipboard is a function of the test, for reading and for copying, never the machine's. No terminal needed
- Proofs of the TUI run it isolated in a private tmux server (`scripts/tui-proof.sh`), never with the user's profiles
- Every error Tag has a route test
- A headless compositor has no input device, so nothing in it can be clicked with `swaymsg`: a test or a proof that clicks in the real gtube uses the virtual pointer of `internal/gui/guitest/wlpointer` (`scripts/gui-proof.sh --click` does). Every widget test gets its fake desktop from `guitest.New`, so that nothing of gtube ever asks the session bus of the machine
- The windows of gtube are tested with `gluttertest` (`PumpWidget`, `Pump`, `Tap`, `EnterText`, finders) over the fake application of `apptest` and the fake of `internal/desk`, with the test's clock and `Tester.FakeDesktop()` for the file chooser, the tray and the notifications; no display needed. A page gets a golden image (`Tester.MatchesGolden`), which is looked at when it changes
- A change to how a Flatpak application runs (its `resolv.conf`, its arguments, how it ends) gets a test that runs the real `flatpak` with the application of `flatpaktest` inside the namespace, in the three ways Flatpak gives an application its `resolv.conf` (SPEC §16.2); they skip when `flatpak` is not installed
- Desktop entries, applications and icons are tested on fixtures in `testdata/`; what a launcher writes is compared with golden text
