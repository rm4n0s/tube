# Tube: Specification

Tube runs one application through a VPN, and only that application. This file is the source of truth for what Tube does. `docs/IMPLEMENTATION.md` breaks it into steps.

## 1. Purpose

- `tube firefox` or `tube ping -c 3 example.com` opens a terminal UI (TUI) with the user's **profiles** (OpenVPN client profiles, `.ovpn`). The user adds, looks at, changes and deletes profiles there, and selects one. Tube connects to it and starts the application.
- **The TUI stays open while the application runs.** It shows the state of the VPN and how much traffic passes (the Status tab) and what the application prints (the Output tab), and it lets the user give the application another profile or take the network away from it (the Network tab).
- **All the network of the application goes through the VPN**: TCP, UDP, ICMP and the looking up of names. Nothing else on the machine changes: other programs keep using the machine's network. (On macOS: TCP and UDP, and the names as §19.9 says; §19.12.)
- **Nothing leaks.** The application has no way to the network but the tunnel. Before the VPN is connected and after it has ended, the application has no network at all.
- On Linux Tube needs no root, no `sudo`, no system service and no installed `openvpn`. On macOS it needs a helper that runs as root, which the user installs once with `sudo tube --install-helper` (D33, §19); it needs no installed `openvpn` there either.
- When the application has ended, Tube disconnects and exits with the application's exit status (D31). Quitting earlier stops the application.
- `tube --profile <name> <application>` does the same without a TUI: the application gets the terminal, for scripts and for programs that need the whole terminal.

## 2. Decisions

| # | Decision | Source |
|---|---|---|
| D1 | The development process, the error handling and the way the TUI is built and tested are those of Cave's `CLAUDE.md` | the user, 2026-11-25 |
| D2 | A CLI tool for Linux: `tube <application> [arguments]` shows a TUI to add, read, change and delete `.ovpn` profiles and to select one, and all the network of the application goes through that VPN | the user, 2026-11-25 |
| D3 | The OpenVPN client is `github.com/rm4n0s/gopenvpn-conn` (packages `openvpn` and `ovpn`) | the user, 2026-11-25 |
| D4 | The program is called `tube`, as the repository | the user, 2026-11-25 |
| D5 | GPL-2.0-only, as gopenvpn-conn | the user, 2026-11-25 |
| D6 | A finished milestone is merged, tagged and pushed without asking, as in Cave | the user, 2026-11-25 |
| D7 | The application runs in a private user, network and mount namespace whose only interface besides the loopback is a TUN device. Tube, outside, moves IP packets between that device and the `*openvpn.Conn` | follows D2 ("all the network", so a proxy is not enough: `ping` is ICMP) and "no root". Shown to work on the development machine, 2026-11-25 |
| D8 | `vpnnet` (the userspace network of gopenvpn-conn) is not used | with D7 the kernel of the namespace is the TCP/IP stack; it also keeps gVisor (Apache-2.0) out of a GPL-2.0-only program |
| D9 | Go, cgo-free. The TUI is built on Bubble Tea v2 and Lip Gloss v2 (`charm.land/...`), and on nothing else of Charm (no `bubbles`): Tube's own list, text field and question are in `internal/tui` | follows D1 (Cave's D4) |
| D10 | The namespace always has a default route into the tunnel, for every address family the VPN gave an address for, whatever routes the server pushed | D2: all the network of the application; the namespace has nothing else to route to |
| D11 | A profile is stored as a copy: the profile file and the files it names, in Tube's configuration folder | a profile must keep working when the downloaded file is moved or deleted |
| D12 | The user name can be remembered. The password was asked for each time and never written to a file, as the safe default, until the user asked for it to be remembered: see D27 | the safe default; changed by D27 |
| D13 | `--profile <name>` runs the application with a profile without showing the TUI | scripts, programs that need the whole terminal (D19) and the tests against the real server need a way without a terminal UI |
| D14 | When the VPN connection ends by itself while the application runs, Tube connects again by itself; the application has no network in between. After the user disconnected (D17), Tube does not | a browser session outlives a short loss of the link; D2's "nothing else" still holds |
| D15 | Tube sets `MOZ_NO_REMOTE=1` for the application. It is kept, but it is not what keeps Firefox in the VPN any more: see D28 | without it `tube firefox`, with a Firefox already open, handed the page to the open one, which is outside the VPN (§8.7); Firefox 160 hands it over all the same |
| D16 | After a profile is selected, the TUI starts the application and stays open, with two tabs: one that shows the connection and its traffic (Status), one that shows the output of the application (Output) | the user, 2026-11-25 ("it will have two tabs in the TUI, one that show bandwidth etc and the other the output of the application") |
| D17 | A third tab (Network) lets the user select and use another profile, or disconnect the network altogether, while the application is running | the user, 2026-11-25 |
| D18 | In the TUI the application runs on a pseudo-terminal that Tube reads, with `TERM=dumb`. The Output tab shows what it prints as plain lines, and the keys typed on that tab go to the application | follows D16: the user's terminal belongs to the TUI, and a program whose output is a pipe holds its lines back; with the keys, Ctrl-C still stops `ping` |
| D19 | With `--profile` there is no TUI and the application gets the user's own terminal | D13; a full-screen program (`vim`, `htop`, `ssh`) needs a real terminal, which the Output tab is not |
| D20 | A switch to another profile connects the new one first and only then replaces the one in use; when the new one fails, nothing changes | the application keeps its network while the user waits; the gap is the moment of the replacement only |
| D21 | The TUI is colorful: its own colors for the name of the program, the selected row, the tabs, the states of the VPN, the columns, the keys and the buttons, for a dark and for a light terminal | the user, 2026-11-25 ("I expect to be more colorful") |
| D22 | The TUI is used with the mouse too: a click selects or presses, a double click opens, runs or uses, the wheel scrolls | the user, 2026-11-25 ("be able to use mouse") |
| D23 | The add page shows the folders and the `.ovpn` files of a folder as a list that is walked through with the mouse or the keys, and the file is chosen there | the user, 2026-11-25 ("when adding ovpn path, I want to show a file browser that I can surf with my mouse") |
| D24 | The list of folders of the add page starts in the home folder, and the folder of the last add is remembered, also between two runs: the next add starts there | the user, 2026-11-25 ("the file browser will start from the home and the latest used folder path will be remembered for the next add") |
| D25 | A click of the right button in a field opens a menu with `Paste` when the clipboard has text. Tube reads the clipboard with the desktop's own program (`wl-paste`, `xclip`, `xsel`), and asks the terminal when there is none | the user, 2026-11-25 ("the username and password will have right click menu with paste button if clipboard has string"); how the clipboard is read follows from what terminals allow: most do not answer a program that asks for it |
| D26 | The password field draws a `*` for each character, never the characters. This replaces "drawn as nothing" of the first plan | the user, 2026-11-25 ("the password show ******** and not empty") |
| D27 | The password of a profile can be remembered: in a file that only the user can read, in the profile's folder (§6.6). The login page has a mark for it, on by default, and a profile whose password is remembered connects without the login page | the user, 2026-11-25 ("make it remember password"); where it is kept: the user, 2026-11-25, asked ("A file by the profile") |
| D28 | `tube firefox` (and `thunderbird`) always runs on a profile of its own, which Tube keeps between runs, unless the arguments choose a profile: it is then a process of its own, inside the VPN, whether or not the user's Firefox is open | the user, 2026-11-25 ("if the user has already open firefox, then the new firefox windows uses the default network of the user, not the VPN"; asked: "Tube's own profile") |
| D29 | The DNS servers of a profile can be given when it is added: the add page has a field for them (§13.3). They can be changed afterwards on the profile's page, as before (§13.4) | the user, 2026-11-25 ("make it possible when adding/editing openvpn profile to also add the DNS") |
| D30 | `--profile` also takes the path of an `.ovpn` file, written with or without `.ovpn`: the file is added when it is not a profile yet, and the application runs on the user's terminal, without the TUI (§11.1). What the run is missing (the user name, the password, the DNS servers) is asked on the terminal, one after the other, and then whether to save it; `--username`, `--password`, `--dns` and `--save` give the same without a question (§11.2) | the user, 2026-11-25 ("put a flag that will not open a TUI, but add the filename of the ovpn (with or without .ovpn) and start the application and show its output directly ... If username/password and dns missing, then ask them one by one and then ask to save them. And also if the user know that any of these missing, then use a common partner to add them without being interactive, like using a flag"). Chosen while it was built, and told to the user: it is `--profile` and no new option; the names of the options; when the DNS servers are asked for (§11.2); "yes" as the answer of an empty line to the save |
| D31 | When the application has ended, Tube ends too: the TUI closes by itself, without a key, and Tube exits with the application's status (§13.11). This replaces "stays open until the user quits" of D16 for the time after the application | the user, 2026-11-25 ("when firefox or other application is closed, then close the tube too"). Chosen while it was built, and told to the user: after the TUI closed, the last 20 lines of the application's output and one line of Tube about its end are written on the terminal, so that what a short command printed is not lost with the screen |
| D32 | Text of the TUI can be copied: the left button, held and moved, selects the text of the screen as a terminal does, and letting it go copies that text to the clipboard (§13.14). Tube gives it to the desktop's own program (`wl-copy`, `xclip`, `xsel`), and asks the terminal when there is none, as it reads the clipboard for D25 | the user, 2026-11-25 ("I want to be able to copy text from tube's TUI"). Chosen while it was built, and told to the user: that it is a drag of the mouse and that it copies when the button is let go, with no key and no menu |
| D33 | Tube also runs on macOS. There an ordinary user cannot make a utun device and the system has no namespaces, so a helper that runs as root (a LaunchDaemon) makes the device and the firewall rules of each run. The user installs it once with `sudo tube --install-helper` and removes it with `sudo tube --uninstall-helper` (§19.3). This replaces "for Linux" of D2 and "no root" of §1 for macOS only; on Linux nothing changes | the user, 2026-11-29 ("can you make tube work on mac ?"; of the options given, "Admin helper (A)"; then asked whether one application alone goes through the VPN that way, and was told yes, for TCP and UDP, with the limits of §19.12) |
| D34 | On macOS the application of a run is told apart by a group: it runs with a group of its own (a slot, §19.4), and pf sends the TCP and UDP of that group into the run's utun device (`route-to`), which Tube's pump reads and feeds as on Linux | follows D33. Shown on the development Mac (macOS 27.2) on 2026-11-29: only the TCP and UDP of processes of the group reached the device, the replies that came back through the device reached them, their children kept the group, and other processes were not touched (§19.6) |
| D35 | On macOS the application is started by a setgid launcher, a copy of `tube` that the helper owns, and never by the helper: it is a process of the user, started by Tube, in the user's login session | a process started by a root daemon of launchd is outside the user's session (no window server, no keychain); chosen in the design |
| D36 | Tube never runs `sudo` and never asks for the password of the Mac: only the user runs `sudo tube --install-helper`. They are options, not a command `tube helper`, which would be an application called `helper` | CLAUDE.md "No root"; chosen in the design |
| D37 | On macOS the packets that pf sends into the device still carry the machine's address as their source; Tube's side of the device puts the tunnel's address in its place, and back (§19.7). pf does no address translation | the replies to the machine's address, written into the device, were seen to reach the program on 2026-11-29; pf's translation on the interface of a `route-to` is not shown; chosen in the design |
| D38 | On macOS every start of the application is checked from inside: the launcher, already in the run's group, sends one packet that Tube must see in the device before the application is started (§19.8). While it runs, the helper checks the rules every second, and when they are gone (pf turned off, the rules removed), it kills the application's processes (§19.10) | on macOS the rules are what keeps the application in the VPN, and something else on the machine can change them; follows §14 ("never outside the VPN"); chosen in the design |
| D39 | The names on macOS: Tube's own Firefox and Thunderbird (D28) look names up through a SOCKS proxy of the run, at the VPN's DNS servers; every application gets `ALL_PROXY` for that proxy; the names of a program that uses the system's resolver anyway are looked up by macOS at the machine's DNS servers, and Tube says so when it starts | the user, 2026-11-29, accepted it as proposed ("Accept both"), after being told the other ways (§19.14, Q1). Why: macOS looks names up in `mDNSResponder`, a daemon outside the group, which pf cannot tell apart (§19.9) |
| D40 | ICMP on macOS: Tube refuses to start `ping`, `ping6`, `traceroute`, `traceroute6` and `mtr` there, and says why; the ICMP of another program goes out on the machine's network | the user, 2026-11-29, accepted it as proposed ("Accept both"; §19.14, Q2). Why: pf matches a group only for TCP and UDP (§19.6) |
| D41 | On macOS a program of the run's group reaches on loopback only tube-socks, and nothing outside the group reaches tube-socks: pf's rules on `lo0` name the port of tube-socks and match only packets on their way out (§19.6). A server that the application starts on `127.0.0.1` is not reachable, not even by the application (on Linux it is, §8.6) | shown in step 8.1 on 2026-11-29 (`docs/implemented-proof-images/8.1-mac.txt`): on `lo0` a tag of pf does not stay on a packet from its way out to its way in, and `keep state` on `lo0` broke the group's connections to its own servers, so the rules of the design could not keep the group's loopback to itself; the group's outbound rules alone did what this row says |

## 3. Platform and requirements

- **Linux**, x86-64 and arm64 (D2), and **macOS**, arm64 and x86-64 (D33): what is different there, and what it needs (the helper, pf), is in §19. It was designed on macOS 27.2; older versions are not tested. Nothing is written for another system.
- The rest of this section is about Linux.
- A kernel that lets an ordinary user make user namespaces (`user.max_user_namespaces` above 0; on Debian `kernel.unprivileged_userns_clone=1`; on Ubuntu 24.04 and later `kernel.apparmor_restrict_unprivileged_userns=0` or an AppArmor profile for Tube), and `/dev/net/tun` that the user may open (mode 0666, the default of the distributions).
- Tube checks both when it starts (§8.8) and says what is missing; it never asks for root.
- A terminal for the TUI. `--profile` needs none.
- Go 1.27.3 or later (gopenvpn-conn's `go.mod`). No cgo anywhere.

## 4. Architecture

Three processes while an application runs (on Linux; macOS has others, §19.2):

```
the machine's network                      private namespace (user, network, mount)
┌──────────────────────────────┐           ┌─────────────────────────────────────────┐
│ tube                         │  socket   │ the keeper (tube again; root of the     │
│  TUI, profiles               │◄─────────►│  namespace only): makes the TUN device, │
│  *openvpn.Conn ── UDP/TCP ──►│ VPN       │  sets addresses, routes and DNS files,  │
│        ▲                     │ server    │  starts the application, waits for it   │
│        │ pump (IP packets)   │           │        │                                │
│        ▼                     │           │        ▼                                │
│  the TUN's file descriptor ◄─┼───────────┼─ tube0 ◄── the application (the user's  │
│                              │           │            own uid, no rights over the  │
└──────────────────────────────┘           │            namespace's network)         │
                                           └─────────────────────────────────────────┘
```

### 4.1 Packages

```
cmd/tube ──► internal/tui ──► internal/app ──► internal/core/...
        └────────────────────────┘
```

| Package | What it is |
|---|---|
| `cmd/tube` | `main`: the keeper's entry (§8.1), the flags (§11), then the TUI or `--profile` |
| `internal/app` | The application behind the TUI: owns the store, gives snapshots and commands (§12), connects, runs the session, and keeps the application's output. Also `version.go` and the sentences that errors are shown with |
| `internal/app/apptest` | Test support for the TUI: a fake application with fixed content (for golden files) |
| `internal/core/storage` | The folders, atomic writes and file modes (§5). `storage/storagetest` isolates tests |
| `internal/core/clock` | `Clock` (now, timers) and a fake for tests |
| `internal/core/sanitize` | `Display`: makes hostile text safe to store, log and draw (§6.5) |
| `internal/core/logging` | `slog` to a size-limited file (§15) |
| `internal/core/profiles` | The store of profiles: adding (copying), validating, listing, changing, deleting (§6) |
| `internal/core/vpn` | Connecting a stored profile with gopenvpn-conn; the `Tunnel` and `Network` types that the rest of the core uses (§7). The only package of the core that imports gopenvpn-conn, besides `profiles` (which imports `ovpn` to validate) |
| `internal/core/vpn/vpntest` | A fake tunnel in memory; with the `tube_server` tag, a real `openvpn` server on the loopback (§16.3) |
| `internal/core/netlink` | The few rtnetlink requests Tube needs: link up, MTU, addresses, routes (§8.3). Linux only |
| `internal/core/sandbox` | Where the application runs, with the same API on both systems. Linux: the namespace, the keeper and Tube's side of it, the TUN device, the DNS files, the application (§8). macOS: Tube's side of the helper, the launcher, the utun device and its address rewriting, the probe, the application (§19) |
| `internal/core/helper` | macOS only: the helper that runs as root: installing and removing it, its socket, the slots, the utun devices, the rules of pf, the watchdog (§19.3 to §19.10). Only `cmd/tube` imports it |
| `internal/core/helperwire` | The messages between Tube, the launcher and the helper, and the text of the rules of pf made from them (§19.5, §19.6). Plain Go, no OS tag, so it is tested on any system |
| `internal/core/socks` | The SOCKS5 proxy of a run on macOS, and its resolver, which asks the VPN's DNS servers (§19.9). Plain Go, no OS tag |
| `internal/core/pump` | Moves IP packets between the TUN device and the tunnel (§9) |
| `internal/core/session` | One run: a namespace, the application, and the tunnel and pump it has at the moment, with reconnecting, switching and disconnecting (§10) |
| `internal/core/pty` | A pseudo-terminal: the application's terminal when the TUI shows its output (§8.5) |
| `internal/core/termlog` | Turns what a program writes to a terminal into plain lines that are safe to draw (§13.9) |
| `internal/core/nstest`, `packettest`, `dnstest`, `profiles/profilestest`, `sandbox/sandboxtest` | Test support: a function run inside a namespace, IP and DNS packets built by hand, test profiles and keys, a peer that plays the VPN on the device |
| `internal/archtest` | Tests of the rules of §4.2, and the error-tag tool (`cmd/errortags`) |

### 4.2 Rules that `internal/archtest` checks

1. `internal/core/...` and `internal/app` import no UI library (`charm.land/...`, `github.com/charmbracelet/...`) and not `internal/tui`; `internal/core` does not import `internal/app`.
2. `internal/tui` imports `internal/app` and, of the core, only `clock` and `sanitize`. Nothing imports `internal/tui` but `cmd/tube`, and nothing imports a UI library but `internal/tui` and `cmd/tube`.
3. Only `internal/core/vpn` (with the packages below it) and `internal/core/profiles` import `github.com/rm4n0s/gopenvpn-conn/...`, in test files too; nothing imports its `vpnnet`.
4. Nothing imports the standard library `errors`, and no file but a test calls `fmt.Errorf` (CLAUDE.md "Error handling").
5. Nothing imports `os/exec` but `internal/core/sandbox` (which starts the keeper and the application), `internal/tui` (the editor, §13.5, and the programs of the clipboard: the one that prints it, §13.13, and the one that takes it, §13.14), test files, and the packages that only tests use (a folder whose name ends with `test`: `vpntest`, `nstest`, ...), and `internal/core/helper`, which runs only `/sbin/pfctl`, `/sbin/ifconfig`, `/usr/bin/dscl` and `/bin/launchctl`, by those paths, with an environment of its own (§19.3); `internal/archtest` checks that each `exec.Command` there names one of them as a string literal. The proof of step 8.1 (`internal/core/helper/proof`, built only with the tag `tube_mac_proof` and run once by the user with `sudo`) is the one exception: it starts the programs it tests. Tube never runs `ip`, `unshare`, `openvpn`, `sudo` or a shell.
12. Only `cmd/tube` imports `internal/core/helper`, and every file of it builds only for macOS (`_darwin.go` or `//go:build darwin`). Nothing else checks for, or needs, uid 0.
6. Every Go file starts with the line `// SPDX-License-Identifier: GPL-2.0-only`.
7. Every error Tag (the first argument of `errors.New`, `errors.NewErr`, `errors.NewErrf`: a string literal or a Tag constant) is created at one place and is asserted by a test, by its route (`HasRoute("...Tag")`) or by its Tag. `scripts/error-tags.sh --untested` lists the ones that are not; `docs/ERROR-TAGS-UNTESTED.md` is the only list of exceptions, each with its reason.
8. No file has `import "C"`.
9. `go.mod` requires directly only the modules that CLAUDE.md allows.
10. No Go file has a control or format character but the new line and the tab, or invalid UTF-8: such a character is written as an escape, so that the code a reviewer sees is the code the compiler gets.
11. `InsecureSkipVerify` appears only in test files.

## 5. Files and folders

| Folder | Where | What is in it |
|---|---|---|
| Configuration | `$TUBE_CONFIG_DIR`, else `$XDG_CONFIG_HOME/tube`, else `~/.config/tube` | `profiles/<id>/meta.json`, `profiles/<id>/files/...`, `profiles/<id>/password` (§6.6) |
| State | `$TUBE_STATE_DIR`, else `$XDG_STATE_HOME/tube`, else `~/.local/state/tube` | `tube.log`, `tube.log.1`, `state.json`, `firefox-profile/`, `thunderbird-profile/` (§8.7) |
| Temporary | a new folder under `$XDG_RUNTIME_DIR`, else under `os.TempDir()`, one per run, removed at the end | what the namespace needs (§8.4) |
| The helper (macOS) | root's folders, made by `--install-helper` and removed by `--uninstall-helper` (§19.3) | the helper's copy of `tube` and the launchers, its LaunchDaemon file, its socket, its settings and its log |

- Every folder Tube makes has mode 0700 and every file mode 0600, whatever the umask. A folder that exists with wider rights is narrowed when Tube first writes into it.
- A file is written atomically: to a temporary file in the same folder, `fsync`, rename.
- `state.json` is what Tube remembers between two runs, and nothing that it needs: `{"version": 1, "add_folder": "/home/ada/Downloads"}`, the folder of the profile file that was added last (D24). It is written after an add; a failure to write it is logged and the add stands. When Tube starts, a file that is missing, larger than 64 KiB, not JSON, of a version that Tube does not know, or whose folder is not a clean absolute path of at most 4096 bytes that is safe to draw (§6.5), remembers nothing, and Tube starts all the same.
- There is no lock: several Tubes may run at once, each with its own VPN connection and namespace. The store reads the folder each time it lists; when two Tubes change the same profile, the last write wins.
- A relative path in a `TUBE_` variable is an error (`StorageDirNotAbsolute`); an XDG variable that is empty or relative is ignored, as the XDG specification says.

## 6. Profiles

### 6.1 What a stored profile is

A folder `profiles/<id>/`, where `<id>` is 16 hexadecimal characters from `crypto/rand`:

- `files/<name>.ovpn`: the profile as it was added (or as it was last edited), and next to it, at the same relative paths, the files that it names (`ca`, `cert`, `key`, `tls-auth`, `tls-crypt`, `tls-crypt-v2`, `auth-user-pass`, ...).
- `meta.json`:

```json
{"version": 1, "name": "work", "file": "work.ovpn", "created": "2026-11-25T10:00:00Z",
 "last_used": "2026-11-25T11:30:00Z", "username": "", "dns": ["10.0.0.53"]}
```

`name` is what the user sees. It is 1 to 64 characters after `sanitize.Display` and trimming, and no two profiles have names that are equal when compared without case. `username` is the remembered user name (D12); `dns` are the DNS servers that the user set for the profile (§8.4), IP addresses. A `meta.json` with a `version` that Tube does not know, or one that cannot be read, makes its profile appear in the list as broken, with the reason; it can only be deleted.

### 6.2 Adding

The user gives the path of a `.ovpn` file, a name (the default is the file's name without `.ovpn`) and, when wanted, the DNS servers of the profile (§6.3, D29). The DNS servers are checked before anything else: a mistake in them adds nothing. `--profile` with a file adds it the same way, under the file's name and without DNS servers (§11.1).

1. The profile is parsed with `ovpn.ParseFS` over the folder of the file, opened as an `os.Root`, so a name that leaves the folder, also through a symbolic link, is refused. The file system that Tube passes records the names that the parser opens: those are the files of the profile.
2. Limits: the profile is at most 1 MiB (the parser's limit), each named file at most 1 MiB, and there are at most 16 of them (`ProfileFileTooLarge`, `ProfileTooManyFiles`).
3. The profile and the recorded files are copied to a new `profiles/<id>/files/`, and `meta.json` is written last: a folder with no `meta.json` is a failed add, and is removed the next time the store lists.
4. The copy is parsed again from the store. Only then is the profile added.

An error of the parser is shown with the option, the line and the reason that it carries (§12.3). A profile whose only problem is an option that runs a script (`up`, `down`, `up-restart`, `down-pre`, `route-up`, `route-pre-down`, `ipchange`, `tls-verify`) is offered again: "This profile runs scripts (up, down). Tube never runs them, and sets the DNS of the application itself. Add it without them?" On yes, the stored copy has each of those lines turned into a comment (`# tube: disabled: <the line>`); the line number comes from the metadata of the parser's error, one line for each try, at most 16 tries. The original file is never changed.

### 6.3 Changing

- **Rename**, **user name**, **DNS servers**: change `meta.json`. The DNS servers are IP addresses separated by spaces or commas, at most 4; empty means "the ones the VPN pushes".
- **Edit the text**: the profile file is copied to the temporary folder and opened in the user's editor (§13.5). When the editor ends and the text changed, it is parsed the way an add is, with the stored files next to it; when it is valid it replaces the stored profile file, and when it is not, the error is shown and the stored profile stays as it was.
- **Delete**: after a question, the folder of the profile is removed.

### 6.4 What the list shows

For each profile: the name, the first remote (`host:port` and `udp` or `tcp`) and how many more there are, whether it asks for a password (`NeedsCredentials`), and when it was last used. The profiles are sorted by name, without case. The list of options that the library ignores (`Profile.Ignored`) is shown on the profile's page.

### 6.5 Hostile text

A profile, and everything a VPN server sends, is hostile text. `sanitize.Display(s, max)` replaces every unsafe character with U+FFFD (control characters, so also the escape character and the new line; Unicode format characters such as the bidirectional controls; the line and paragraph separators; invalid UTF-8) and cuts to `max` characters, the last being `…` when it cut. Everything from a profile or a server passes through it before it is stored in `meta.json`, logged or drawn. A secret is never drawn, also not sanitized: the TUI shows of a profile only what §6.4 lists.

### 6.6 The remembered password

The user name of a profile is remembered in `meta.json` (`username`). The password can be remembered too (D27): it is the content of the file `profiles/<id>/password`, next to `meta.json`, written atomically with mode 0600 like every file of Tube; at most 4096 bytes. It is not among the files of the profile (`files/`), and it is removed with the profile. Nothing but the bytes of the password is in it, and they are in no other file, no log, no error, and no snapshot: a profile only says that it has one.

- A connect that was given credentials keeps, when it worked, what the caller says: the user name; the password (and the user name with it, without which it is of no use); or it forgets a password that was remembered, when the user was asked and did not want it kept. A connect that failed keeps nothing.
- A connect that is given no credentials, for a profile that asks for them and has a remembered password, uses the remembered user name and password. A remembered password that the server refuses is a refused login like another; it stays until the user gives another one or forgets it.
- A run with `--profile` keeps the user name and the password only when the user said so: with `--save`, or with a yes to the question that follows what was asked on the terminal (§11.2). Without that it changes nothing: it remembers nothing and forgets nothing.
- The profile's page forgets the password (§13.4).

This is as private as the private key of the profile, which is in a file of the same mode beside it: who can read the user's files can read both. `docs/SECURITY.md` says so.

## 7. The VPN connection

`vpn.Dial(ctx, store folder of the profile, credentials)` parses the stored profile (as §6.2 step 1), sets `Config.Credentials` when the profile needs them, and calls `Profile.Dial`. It returns a `vpn.Tunnel`:

```go
type Tunnel interface {
    Read(packet []byte) (int, error)   // one IP packet from the VPN
    Write(packet []byte) (int, error)  // one IP packet to the VPN
    SetReadDeadline(t time.Time) error // interrupts a Read, so that the pump can be stopped
    Network() Network                  // what the server pushed, checked
    Close() error
}

type Network struct {
    Addrs         []netip.Prefix // the tunnel's addresses: at most one IPv4 and one IPv6
    DNSServers    []netip.Addr   // pushed by the server
    SearchDomains []string       // pushed by the server, only valid host names
    MTU           int            // 576 to 65535
}
```

- `Network` is made from `ConnectionState` and checked: no address is an error (`VPNNoAddress`); an MTU outside the range is an error (`VPNBadMTU`); a search domain that is not a host name (letters, digits, hyphens and dots, at most 253 bytes) is dropped, because it would be written into a file of the namespace.
- A profile that needs credentials and has none given: `VPNCredentialsNeeded`. The caller asks the user (§13.6, §11).
- The errors of gopenvpn-conn are returned untouched; §12.3 says how they are shown.
- Tube never falls back: when `Dial` fails, the application is not started.

## 8. The namespace

This section is Linux. On macOS §19 takes its place; what it says of the application (§8.5 to §8.7) holds there too, but for what §19.8 changes.

### 8.1 Starting the keeper

Tube starts itself again (`/proc/self/exe`, with `tube-keeper` as `argv[0]`; `main` looks at `argv[0]` first) with `CLONE_NEWUSER | CLONE_NEWNET | CLONE_NEWNS`, the user's uid and gid mapped to 0, `setgroups` denied, and one end of a `socketpair(AF_UNIX, SOCK_SEQPACKET)` as file descriptor 3. The keeper inherits the terminal, the environment and the working folder.

The keeper and Tube talk over the socket, one JSON message in each packet:

| From | Message | Meaning |
|---|---|---|
| keeper | `ready` + the TUN's file descriptor (`SCM_RIGHTS`) | the namespace exists; here is the device |
| Tube | `configure` (a `Network`, the DNS servers to use) | set, or set again after a reconnect, the addresses, routes and DNS files |
| keeper | `configured`, or `failed` (tag, message, metadata) | |
| Tube | `run` (the user's uid and gid, the delay before SIGKILL, whether the application gets a terminal of its own) | start the application, which the keeper was started with (its path and arguments are the keeper's own arguments) |
| keeper | `started` (pid), or `failed` | |
| Tube | `signal` (number) | send this signal to the application |
| keeper | `exited` (exit status, or signal) | the application ended; the keeper exits |

When the socket closes (Tube died), the keeper sends SIGTERM to the application, SIGKILL five seconds later, and exits. Tube's side of every step has a deadline of 10 seconds (`SandboxKeeperSilent`).

### 8.2 The TUN device

The keeper opens `/dev/net/tun` (`IFF_TUN | IFF_NO_PI`, named `tube0`), sends the file descriptor to Tube and closes its own. Tube holds the only reference: when Tube ends, however it ends, the device is gone, and the namespace has the loopback and nothing else.

### 8.3 Addresses and routes

On `configure` the keeper, through rtnetlink (`internal/core/netlink`, never the `ip` command):

1. brings the loopback up (the application has its own `127.0.0.1` and `::1`);
2. sets the MTU of `tube0`, removes the addresses it has, adds the ones of the `Network`, and brings it up;
3. adds a default route into `tube0` for IPv4 when there is an IPv4 address, and for IPv6 when there is an IPv6 address (D10). With no IPv6 address, IPv6 is switched off on `tube0` (`net.ipv6.conf.tube0.disable_ipv6=1`), so that the kernel sends nothing of its own into the tunnel;
4. writes `0 0` to `net.ipv4.ping_group_range` of the namespace, so that `ping` works without a capability.

### 8.4 The names (DNS)

The DNS servers of a run are the ones the user set for the profile (§6.3), else the ones the server pushed; `--dns` gives the ones of one run in place of the profile's (§11.2). Inside the mount namespace, after making every mount private:

1. The folders through which the C library reaches a resolver of the machine are covered with an empty `tmpfs`, when they exist: `/run/systemd/resolve`, `/run/nscd`, `/var/run/nscd`, `/run/avahi-daemon`. With the usual `nsswitch.conf`, `resolve` and `mdns` then are unavailable and the lookup goes on to `dns`.
2. `/etc/resolv.conf`, wherever its symbolic link leads, has this content inside the namespace: a `nameserver` line for each DNS server (at most 3, the C library's limit), a `search` line when there are search domains, and `options edns0`. When the file's place is in a covered folder it is written there; else a file of the temporary folder is bind-mounted over it.
3. With no DNS server at all the file has no `nameserver` line and a comment that says so; Tube warns before it starts the application ("the VPN gave no DNS server: names will not be found; set DNS servers for the profile"). The C library then asks `127.0.0.1`, where nothing listens.

`/etc/hosts` stays the machine's. What is outside these paths is in §17.

### 8.5 The application

On `run` the keeper starts the application in a nested user namespace (`CLONE_NEWUSER`) in which the user's own uid and gid are mapped back: the application sees itself as the user, owns its files as always, and has no capability over the network namespace, so it cannot change the addresses, the routes or the device. It gets the keeper's working folder and environment, with `TUBE=1`, `TUBE_PROFILE=<name>` and `MOZ_NO_REMOTE=1` added (D15). Its arguments are the user's, but for Firefox and Thunderbird, which get a profile of their own (§8.7).

Its terminal depends on how Tube was started:

- **With `--profile`** (D19) the application gets Tube's own terminal and stays in Tube's process group, so the keys of the terminal (Ctrl-C, Ctrl-\, Ctrl-Z) reach it as they would without Tube.
- **In the TUI** (D18) the application is the leader of a new session whose terminal is a pseudo-terminal: Tube holds the other side, reads what the application prints (§13.9), and writes what the user types on the Output tab. `TERM` is `dumb` for the application, so that programs print plain lines. The size of the pseudo-terminal is the size of the Output tab.

The application is found in `PATH` by Tube before anything else is done: a name that is not found ends Tube with status 127 before the TUI opens.

### 8.6 What the application shares with the machine

Everything but the network: the files, the home folder, the environment, the display (X11 and Wayland sockets are files), the sound, the D-Bus buses. It does not see the machine's network interfaces, its loopback (a service on the machine's `127.0.0.1` cannot be reached) or its abstract Unix sockets.

### 8.7 Programs that hand their work over

A program that, instead of working itself, asks a process that already runs to do it, is not in the VPN: that process is outside the namespace. A second `firefox` asks the first one to open a window; a terminal emulator asks its server.

**Firefox and Thunderbird** (D28). Started on a profile that is already open, Firefox hands the start over to the Firefox that runs, over the session's D-Bus, which the application shares with the machine (§8.6). `MOZ_NO_REMOTE=1` and `--no-remote` do not stop that any more (seen with Firefox 160: the second start ends at once with status 0, with either of them), so the window opens in the user's Firefox, outside the VPN. Started on another profile, it finds no Firefox to hand over to and runs by itself. So when the application's file is called `firefox` or `thunderbird`, or begins with one of these names and a `-` (`firefox-esr`), and its arguments choose no profile (`-P`, `--profile`, `--ProfileManager`, with one `-` or two, in any case), Tube starts it as `<application> --no-remote --profile <state folder>/<firefox or thunderbird>-profile <the user's arguments>`. The folder is made with mode 0700 and kept between runs: it is Tube's own Firefox, with its own history, logins and settings, and without the ones of the user's Firefox. One of Tube's lines says so when the application starts. When the folder cannot be made, the application is not started (§14: never outside the VPN). `MOZ_NO_REMOTE=1` is still set.

- A profile that the user's arguments choose is the user's business: `tube firefox -P work` runs on that profile, and when a Firefox is already open on it, the window opens there, outside the VPN.
- Two Tubes cannot both run Firefox on Tube's profile at once: the second start is handed to the first, which is in the VPN of the first Tube.
- Tube cannot know this for every program. `docs/GUIDE.md` says it for the user.

### 8.8 The check at the start

Before the TUI opens (and before `--profile` connects), Tube starts a keeper that only makes the namespace and the device, and ends. When that fails, Tube ends with an error that says what the machine does not allow and which setting changes it (`SandboxUserNamespaceDenied`, `SandboxTunUnavailable`; §3). It takes a few milliseconds.

## 9. The pump

Two goroutines: one reads IP packets from the TUN's file descriptor and writes each to the tunnel; the other reads from the tunnel and writes to the device. The buffers are as large as the MTU.

- A packet that the device refuses (`EINVAL`, `EIO`) or that the tunnel refuses for its size is dropped and counted; it does not end the pump.
- The pump does not change a packet. The tunnel (gopenvpn-conn v1.0.2 and newer) clamps the MSS of the TCP SYNs that pass through it, as OpenVPN's `mssfix` does, so that no segment of a connection needs an IP fragment in the tunnel.
- When the tunnel's `Read` or `Write` fails, the pump ends with that error (`io.EOF` when the server left).
- The counters (packets and bytes each way, and the dropped packets) can be read while it runs. `Stop` ends both goroutines and returns them; it closes neither the device, which lives across reconnects and switches, nor the tunnel.

## 10. The session

One run of an application: `session.Start` takes a connected tunnel, starts the keeper, configures the namespace, starts the pump and the application. The namespace and the application live as long as the session; the tunnel and its pump can be replaced while it lives.

- **Reconnecting (D14).** When the pump ends because the tunnel failed, the application keeps running with no network. Tube says so (a line, below) and dials the profile again, with the credentials of this run (kept in memory only), after 1, 2, 4, 8, 15 and then every 30 seconds. On success it sends `configure` with the new `Network`, starts a new pump and says so. When the server refuses the credentials, Tube stops trying and says so. A reconnect never opens another way to the network.
- **Disconnecting and switching (D17, D20).** `Disconnect` stops the pump and closes the tunnel, and Tube does not connect again by itself: the application keeps running with no network. `Use` gives the session another tunnel (of the same profile or of another one): the pump stops, the old tunnel is closed, the namespace is configured for the new one, and a new pump starts. When the namespace cannot be configured for the new tunnel, that tunnel is closed and the session stays disconnected. The profile that is dialed again after a loss is the one in use.
- **Status.** The session tells, at any moment: its state (connected, connecting again, disconnected, login refused), since when, the profile in use, the tunnel's addresses, the DNS servers in the namespace's `resolv.conf`, the packets and bytes that passed each way since the session started (over all its tunnels) and the packets that were dropped, and whether the application runs or with which status it ended. It calls back when its state changes.
- **End.** When the application has ended, the session stops the pump, closes the tunnel (the library tells the server), waits for the keeper and removes the temporary folder. The exit status is the application's, or 128 plus the number of the signal that ended it. Processes that the application left in the background keep running without a network.
- **Signals.** With `--profile`, while the application runs, Tube and the keeper catch SIGINT and SIGQUIT and do nothing with them (the terminal sends them to the application too). In the TUI the terminal sends none: the keys go through the pseudo-terminal (§8.5). In both ways, on SIGTERM or SIGHUP Tube passes the signal to the application, and SIGKILL five seconds later. A signal is caught, never ignored: an ignored signal would stay ignored in the application.
- **Tube's own failures** end it with status 125, after an error message on standard error; an application that cannot be executed is 126, one that is not found 127, a mistake in the arguments 2.
- **Lines of Tube** while the application runs (connected, the VPN ended, connected again, disconnected, now using another profile, the warning of §8.4) start with `tube: `. With `--profile` they go to standard error, and `--quiet` leaves them out. In the TUI they are the events of the Status tab (§13.8), and nothing is written to the terminal.

## 11. The command line

```
tube [options] [--] <application> [arguments...]    run the application through a VPN
tube [options]                                      only keep the profiles (the TUI)

  -p, --profile <name|file>  use this profile and do not show the TUI: the name of a profile,
                             or an .ovpn file (".ovpn" may be left out), which is added when
                             it is not a profile yet. What is missing is asked on the terminal
      --username <name>      with --profile: the user name of the VPN
      --password <password>  with --profile: the password of the VPN. The other users of this
                             machine can see it in the list of processes: --auth-file is safer
      --auth-file <path>     with --profile: a file with the user name on the first line and
                             the password on the second
      --dns <addresses>      with --profile: the DNS servers of the application, in place of
                             the profile's ("9.9.9.9,1.1.1.1"; "" is the ones of the VPN)
      --save                 with --profile: keep the user name, the password and the DNS
                             servers of this run with the profile, without asking
  -q, --quiet                with --profile: write no lines of Tube's own while the
                             application runs
      --install-helper       macOS, run with sudo: install the helper (§19.3)
      --uninstall-helper     macOS, run with sudo: remove the helper
      --helper-status        macOS: whether the helper is installed, its version, the runs it has
      --version              print the version
  -h, --help                 print this help
```

- The options end at the first argument that is not one; everything after it is the application and its arguments, untouched.
- **Without `--profile`**, Tube opens the TUI, which needs a terminal on standard input and output; without one Tube ends with an error that names `--profile`. The user selects a profile; the application starts on a pseudo-terminal and the TUI stays open (§13.8) until the user quits. Tube then exits with the application's status. When the user quits before a profile was selected, the status is 130 (0 when there was no application).
- **With `--profile`** there is no TUI: Tube finds the profile (§11.1), settles what the run uses (§11.2), connects, the application gets Tube's terminal (D19), and Tube exits with its status when it ends.
- Mistakes in the arguments (status 2): `--profile` with no application; `--auth-file`, `--username`, `--password`, `--dns` or `--save` without `--profile`; `--auth-file` together with `--username` or `--password`. Such an error names the option and never has its value, which may be a password.
- `tube --version` prints `tube <version>`. The version is `devVersion` of `internal/app/version.go`, or the one that the release build sets.

### 11.1 The profile of `--profile`

The value is the name of a profile or the path of a profile file (D30). Tube tries, in this order, and takes the first that is there:

1. The stored profile with exactly that name, else the only one that has it when compared without case. More than one of those, or one that cannot be used (§6.4), is an error, and nothing further is tried.
2. When the value ends in `.ovpn` and has no `/`: the same for the value without `.ovpn` (`--profile work.ovpn` is the profile "work").
3. The file at that path, then the file at that path with `.ovpn` added, when the value does not end in it. `~/` is the home folder, and a path that is not absolute is seen from the working folder. Only a regular file counts. Its name without `.ovpn` is the name of its profile: when a stored profile has that name (as in 1), that one is used, so the same command adds the file the first time and uses the profile every time after; else the file is added under that name (§6.2), and one of Tube's lines says so (`tube: added the profile "lab"`; not with `--quiet`).
4. Else it is the error "There is no profile called "...", and no .ovpn file at that path.", which shows the value up to 512 characters.

A file that runs scripts (§6.2) is added without them when the user answers the question of §6.2 with yes on the terminal (`[y/N]`: an empty line is no). Without a terminal it is not added, and Tube says where to add it.

### 11.2 What a run with `--profile` uses

**The user name and the password**, for a profile that asks for them, are the first of these that are there:

1. the ones of the file of `--auth-file`, which must be readable by the user only;
2. the ones of `--username` and `--password`. With only one of the two, the other is the remembered user name, or is asked for;
3. the remembered ones, when the password is remembered (§6.6) and no other user name than the remembered one was given;
4. what the user answers on the terminal: `User name: ` (not when one is remembered or given), then `Password: `, without echo.

When something has to be asked and there is no terminal (`/dev/tty` cannot be opened), it is an error that names `--auth-file`, `--username` and `--password`. A profile that asks for no password ignores these options.

**The DNS servers** of the application are the ones of `--dns` (IP addresses separated by commas or spaces, at most 4, as in §6.3); an empty `--dns ""` is the ones that the VPN pushes, also for a profile that has DNS servers of its own. Without `--dns` they are the profile's, else the ones of the VPN. A mistake in `--dns` ends Tube before anything is added, asked or connected. Tube asks for them on the terminal, `DNS servers (empty: the ones of the VPN): `, when there is no `--dns`, the profile has none of its own, and either the profile was added by this run or the user name or the password is asked for anyway: so a profile is asked about once, and a run that needs no answer asks none. An answer that is not valid is explained and asked for again. Without a terminal the question is left out, and the DNS servers are the ones of the VPN.

**Saving.** After a question, and when there is something to save, Tube asks `Save the user name, the password and the DNS servers with the profile? [Y/n] ` (the question names what there is: the login, the DNS servers, or both); an empty line is yes. `--save` is that yes without the question, also for a run that asks nothing. What is saved is what this run uses and was given: the user name and the password from whichever of 1, 2 and 4 they came (§6.6: when the server accepted them), and the DNS servers of `--dns` or of the answer (at once; an empty `--dns ""` with `--save` takes the profile's own away). Without a save the profile stays as it is, and the DNS servers of `--dns` or of the answer are the ones of this run only. A run that asked nothing and has no `--save` saves nothing.

The questions are written to the terminal and read from it, not standard input and output, which belong to the application. A password is never echoed, and the value of `--password` is in no error and no log; it is in the list of processes of the machine while Tube runs (§14, §17).

## 12. The application layer (`internal/app`)

`app.App` is what the TUI and `cmd/tube` use. It imports no UI library.

### 12.1 Snapshot

`App.Snapshot()` returns a value that the TUI draws from and never changes: the application to run (its name and arguments, or none), and the profiles of §6.4 (id, name, remotes, needs a password, whether the password is remembered (never the password), remembered user name, DNS servers, last used, the ignored options, the names of the files, or the reason it is broken), and the folder of the last add (§5, D24), or none.

### 12.2 Commands and changes

The commands block and take a context; the TUI calls each inside a command of its own (a `tea.Cmd`), so its screen never waits. They are: add a profile (path, name, DNS servers, without scripts or not), rename, set the user name, set the DNS servers, begin and end an edit of a profile's text (the App gives the path of a copy for the editor, then reads it back), delete, forget the remembered password, and connect (profile, credentials or none, and what to remember of them: §6.6). Cancelling the context of a connect cancels it. For `cmd/tube` there are two more: find the profile that `--profile` names, or add it from the file that it names (§11.1), and set the DNS servers of this run in place of the profile's (§11.2).

`App.Subscribe` registers a function that is called after every change: of the profiles, of the session's state, of the application's output. The calls are joined so that a program that prints fast causes at most about twenty a second.

### 12.3 How an error is shown

`app.Explain(err)` gives the sentence for the user: for the Tags that Tube knows (its own, and those of gopenvpn-conn for a wrong password, a server that does not answer, a certificate that is not accepted, an option that is not supported, a file that is missing) a sentence in plain words, with the option and the line when the error has them; for any other error its message. The Tag is shown after it, in parentheses. The whole error (route, metadata, stack) goes to the log. No sentence has a secret in it.

### 12.4 Running

- `App.Run(ctx)` is the way of `--profile`: it runs the application on Tube's terminal through the connected VPN and returns its exit status when it has ended.
- `App.Start(ctx)` is the way of the TUI: it starts the application on a pseudo-terminal and returns. From then on the App gives: the **run state** (what the session's status has, with the rates of the last second and Tube's last 100 lines as events), the **output** (the last 5000 lines that the application printed, as plain text that is safe to draw), `Input` (bytes for the application's terminal), `ResizeOutput`, `Disconnect`, `Switch` (connect another profile, and when it is connected, give it to the session in place of the one in use: D20), and `Stop` (SIGTERM, SIGKILL five seconds later). `App.Finish` stops the application when it still runs, waits for it, cleans up and returns its exit status; `cmd/tube` calls it after the TUI has ended.

## 13. The TUI

Bubble Tea, on the alternate screen, with the mouse (§13.12). One model; pages are values of it. A terminal smaller than 40 columns by 10 rows shows only "The terminal is too small".

### 13.1 Frame and colors

The first line: `Tube` and what will happen ("select a profile to run firefox", or "profiles"). The last line: the keys of the page. Above it, one line for a message (green) or an error (red), which the next key or click clears.

The TUI has its own colors (D21), made with Lip Gloss: the name `Tube` and the selected row on violet; the application and the keys in cyan; a server, an address and what was sent in blue; what is well in green (connected, in use, what was received, an `.ovpn` file); what needs attention in yellow (connecting, a password, a question); an error and "no network" in red; what matters less in gray. There is one set of colors for a dark terminal and one for a light one: Tube asks the terminal for its background color when it starts, and takes a dark one when the terminal does not answer. The colors are given as 24 bits, and Bubble Tea brings them down to what the terminal has.

**Color is only an addition.** What is selected also has `>` in front and is bold; the current tab is in brackets; a button is in brackets; an error starts with `Error:`; the profile in use has `*`. With `NO_COLOR`, or on a terminal without colors, what is selected is drawn reversed.

### 13.2 Profiles (the first page)

A list: name, server, `password` when the profile asks for one, last used. With no profile: "No profiles yet. Press a to add an .ovpn file."

| Key | What it does |
|---|---|
| `↑` `↓` `k` `j`, `Home` `End`, `PgUp` `PgDn` | move |
| `Enter` | with an application: connect and run it (§13.6). Without one: open the profile's page |
| `a` | add a profile (§13.3) |
| `e` | open the profile's page (§13.4) |
| `d` | delete, after a question |
| `?` | the help page |
| `q`, `Ctrl-C` | quit (status 0 without an application; 130 with one, as nothing ran) |
| a click on a row | select it; a double click is `Enter` |
| the wheel | scroll the list |

The profile that was used last is selected when the page opens.

### 13.3 Add

From the top: **the list of a folder** (D23), the field **File** (the path of the `.ovpn` file; `~` is the home folder), the field **Name**, the field **DNS** (the DNS servers of the profile, as in §6.3; D29), the error of the last add, and the buttons `[ Add ]`, `[ Cancel ]` and the mark `[ ] all files`. The question of §6.2 about scripts appears here. `Esc` goes back.

**The list of a folder.** A box with the path of the folder on its upper edge, and in it: `../` (the folder above; not in `/`), then the folders, then the files, each sorted by name without case. Only the files whose name ends in `.ovpn` (any case) are listed, and no name that begins with a dot; with `all files` on, every name is. A link to a folder is a folder. A name that is not safe to draw (§6.5) is never listed. The list opens on the folder of the last add, which `state.json` keeps between two runs (§5), and on the home folder when there was none yet, or when that folder cannot be read any more (D24); without a home folder, on the working folder of Tube. At most 10,000 names of a folder are read and 2,000 are listed; the lower edge then says so, and it says which rows are shown when not all fit. A folder that cannot be read says so; an empty one too. A terminal that is too short for a list of two rows shows the page without the list (and without `all files`).

| In the list | What it does |
|---|---|
| `↑` `↓`, `PgUp` `PgDn`, `Home` `End`, the wheel | move |
| `Enter`, a double click | on a folder: open it. On a file: write it in the File field and go to the Name field |
| `→` | open the folder |
| `Backspace`, `←` | the folder above, with the folder that was shown selected |
| a click on a row | select it; a file is also written in the File field |
| a click on a folder of the path on the upper edge | open that folder |
| `Tab` | go to the File field (`Shift-Tab`: to `all files`) |
| text | goes to the File field, which gets the focus; `/` and `~` start a new path there |

**The fields.** The list follows the File field: it shows the folder of the path that is typed or pasted there, with the first name selected that begins like the last part of the path; and a folder that is opened in the list is written in the field. `Tab` in the File field completes the name of a file or folder as far as the names of its folder allow. `↑` and `↓` go from one part of the page to the next (list, File, Name, DNS, `all files`), `Tab` too outside the File field, and `Shift-Tab` back. A click in a field gives it the focus and puts the cursor there. The Name field shows, dim, the name that the profile gets when none is typed, and the DNS field "empty: from the VPN". DNS servers that are not valid are an error of the add, and nothing is added; they are kept for the question about scripts. `Space` on `all files`, or a click, changes the mark. `Enter` in a field or on `all files`, or a click on `[ Add ]`, adds; a click on `[ Cancel ]` is `Esc`. An error stays on the page, under the fields, until the next key or click. While an add runs, the page takes no key and no click.

### 13.4 The profile's page

Shows: name, every remote, whether it asks for a password, the remembered user name, whether the password is remembered ("remembered" or "asked each time", for a profile that asks for one), the DNS servers ("from the VPN" when none is set), the files, the options that are ignored. Keys: `r` rename, `u` user name, `n` DNS servers (each opens one text field on the page; `Enter` saves, `Esc` cancels; a click in the field puts the cursor there), `p` forget the remembered password, after a question (the key is there only when one is remembered), `t` edit the text, `d` delete, `Enter` connect and run (with an application), `Esc` back.

### 13.5 The editor

`t` runs the user's editor on a copy of the profile (§6.3): `$VISUAL`, else `$EDITOR`, else the first of `nano`, `vi` that is in `PATH`; the value is split at spaces into a program and its arguments, and is never given to a shell. Bubble Tea gives the terminal to the editor and takes it back. With no editor found, a message says to set `EDITOR`.

### 13.6 Login and connecting

- A profile that asks for a password, and whose password is not remembered, opens the login page first: user name (filled with the remembered one), password (drawn as a `*` for each character, never the characters: D26), and the two marks "remember the user name" and "remember the password" (both on by default: D27). `Enter` connects, `Esc` goes back. With the mark of the password on, the password is remembered when the connect worked (and the user name with it); with it off, a password that was remembered is forgotten then (§6.6). On a terminal that is too short for the page, the empty lines are left out, and then its first line: the fields, the marks and the buttons fit in five lines.
- A profile whose password is remembered connects without the login page (D27). When the server refuses the remembered password, the login page opens, with the error, for another one. With the mouse: a click on a field gives it the focus and puts the cursor there (in the password too: its stars are as many as its characters), a click of the right button in a field opens its menu (§13.13), a click on a mark changes it, and the buttons `[ Connect ]` (`[ Use ]` when the page was opened from the Network tab) and `[ Cancel ]` are `Enter` and `Esc`.
- The connecting page shows the profile's name and the seconds that have passed. `Esc`, or a click on `[ Cancel ]`, cancels the connecting and goes back.
- When it fails: the error (§12.3) on the profiles page; a wrong password goes back to the login page with the user name kept.
- When it succeeds: the time of use is saved, the application starts, and the run screen opens (§13.8).

### 13.7 Help

`?` shows the keys of every page and tab, what the mouse does, and three lines about what Tube does and §8.7. Any key or click closes it. (On the Output tab `?` goes to the application, as every key does there.)

### 13.8 The run screen and the Status tab

While the application runs, the TUI shows the run screen; when the application has ended, the TUI closes (§13.11, D31):

- The first line: the application, the profile in use, the state (`connected` and for how long, `connecting again…`, `disconnected`, `login refused`), and the rates down and up. The last frame, after the application ended, says that it ended, and its status. When the line does not fit, the name of the profile is cut first (to 8 cells at least), then the rates are left out, then the time of the state: a long name, such as the name of a provider's file, does not hide the rates.
- The second line: the tabs, `Status`, `Output`, `Network`; the current one is in brackets. `Tab` goes to the next tab and `Shift-Tab` to the one before, on every tab; a click on a tab shows it.
- The **Status** tab (the first one shown): the application and whether it runs; the profile and the state; the tunnel's addresses, the DNS servers in use and the MTU; for each direction the bytes and packets since the start and the rate of the last second; the dropped packets; and the events, which are Tube's lines (§10) with their time, the newest last.
- Sizes are written with decimal units (`1.5 MB`, `80.0 kB/s`), times as `hh:mm:ss`.

### 13.9 The Output tab

- It shows the last lines that the application printed, cut to the width. It follows the end; `PgUp` and `PgDn` scroll, the wheel scrolls three lines, `Home` goes to the oldest line that is kept (5000 are), `End` follows again (scrolling down to the end does too).
- What the application writes is made into plain lines first (`internal/core/termlog`): a new line ends a line; a carriage return alone starts the line again (a progress bar is one line); a backspace takes a character away; a tab becomes spaces; escape sequences (colors, cursor moves, titles) and every other control or format character are dropped; a line is at most 1000 characters. Nothing that the application prints can move the TUI's cursor or change its colors.
- **Every other key typed on this tab goes to the application**, as bytes written to its terminal: text as it is, Enter as a carriage return, Backspace, Ctrl-C, Ctrl-D, Ctrl-U, Escape; pasted text too. So Ctrl-C on this tab stops `ping`, and a program that asks a question can be answered. The mouse never goes to the application: a click on the output does nothing. The terminal is a dumb one (D18): a program that wants the whole screen is run with `--profile`.
- After the application ended, the keys go nowhere.

### 13.10 The Network tab

- The list of the profiles, with the one in use marked, and above it one line that says what the application has now: the profile it uses, or that it has no network and why (connecting again, disconnected, login refused).
- `Enter` on a profile, or a double click on it, switches to it (D20): a profile that asks for a password that is not remembered opens the login page first (and one whose remembered password is refused, after the refusal); while the new profile connects, the one in use stays in use, and `Esc` cancels. When it is connected, it replaces the one in use. When it fails, the error is shown and nothing changes. When the application has no network, `Enter` on a profile (also the one last used) connects it.
- `x` disconnects, after a question: the application keeps running without network, and Tube does not connect again until a profile is chosen.
- Adding, changing and deleting profiles is not done here: it is done before a profile is selected (§13.2 to §13.5).

### 13.11 Quitting

- While the application runs, `q` or `Ctrl-C` on the Status or the Network tab asks: "<application> is still running. Stop it and quit?" On yes, Tube stops the application (§12.4) and quits when it has ended; a second `Ctrl-C` quits at once.
- **When the application has ended, the TUI closes by itself** (D31), on whatever tab or page it is, also while a question is open, and whether the application ended by itself, was closed by the user (the window of Firefox), or was stopped with `q`. No key is needed. Tube then does what §10 says of the end (the tunnel is closed, the namespace is gone).
- After the TUI closed because the application ended without being stopped from the TUI, Tube writes on the terminal what the screen showed and no longer does: the last 20 lines of the application's output (the plain lines of §13.9), on standard output, and then one line of its own on standard error, `tube: <application> ended (status <n>)`. After a quit with `q` nothing is written.
- Tube exits with the application's exit status.

### 13.12 The mouse

The TUI asks the terminal for the clicks and the wheel of the mouse (D22). Everything can still be done with the keys alone.

- **A click of the left button** does what is under it: a row of a list is selected; a tab is shown; a button (`[ Add ]`, `[y] Delete`, ...) is pressed; a field gets the focus and its cursor; a mark (`[x]`) changes; and **a key on the last line is pressed**, by a click on the key or on the word next to it, so every key that the page names can be clicked. The other buttons of the mouse do nothing.
- **A double click** (two clicks within half a second, on the same line and at most two cells apart) on a row is `Enter` on that row: run or open a profile, use it on the Network tab, open a folder or choose a file on the add page. One click never connects, runs or adds anything: a click that only gives the terminal's window the focus must not start an application.
- **The wheel** scrolls the list of the page (the profiles, the folder, the Network tab) three rows, the selection staying inside what is shown, and the Output tab three lines.
- While a question is open, only its two answers and the keys of the last line can be clicked, and the wheel does nothing.
- What is clicked is always what is drawn: the page draws lines that know their parts that can be clicked, and a click is looked up in the same lines.
- **The left button, held and moved,** selects text, and letting it go copies it (§13.14). The press itself still does what a click does.
- While the TUI has the mouse, the terminal does not select text with it. Terminals select text while `Shift` is held; the help page says so.
- **A click of the right button** in a text field opens the menu of the field (§13.13). Anywhere else it does nothing.

### 13.13 The menu of a field

A click of the right button in a text field (the user name and the password of the login page, the File, the Name and the DNS of the add page, the field that is open on a profile's page) gives the field the focus and reads the clipboard (D25). When the clipboard has text, a menu with the one entry `Paste` opens under the click (above it when there is no room under). A click on `Paste`, or `Enter`, pastes the text into the field at its cursor, as a paste of the terminal does: made safe for one line, as far as the field's limit allows. `Esc`, a click beside the menu, or another click of the right button closes it; another key closes it and is then the key that it is. While the menu is open nothing else of the page can be clicked, and the wheel does nothing. A clipboard without text opens no menu: the message line says "The clipboard has no text."

How the clipboard is read:

1. With a display (`WAYLAND_DISPLAY`, or `DISPLAY`), by the first of these programs that is in `PATH`, run without a shell and with these arguments: `wl-paste --no-newline --type text` (Wayland), `xclip -selection clipboard -out`, `xsel --clipboard --output` (X11). It may run for 2 seconds, and at most 64 KiB of what it prints are read; a program that fails printed nothing.
2. Else Tube asks the terminal (OSC 52). Many terminals do not answer, or ask the user first. When no answer came after 2 seconds, the message line says "The clipboard cannot be read here. Paste with your terminal (often ctrl+shift+v)."

The clipboard is read only for a click of the right button in a field, never at another time. Its text is never drawn, not even in the menu (it may be a password), never logged, and forgotten when the menu closes. A paste of the terminal itself (bracketed paste) works as before, in every field.

### 13.14 Selecting and copying

Text of the screen is copied with the mouse (D32), on every page and tab:

- The left button is pressed on a cell, moved while it is held, and let go. From the first move to another cell, the text between the cell of the press and the cell under the mouse is **selected**, in the order of reading and whichever of the two comes first: of the first line from its cell to the right edge, the lines between whole, and the last line up to its cell. A character that is two cells wide is selected whole. The selection is drawn reversed while the button is held. A cell outside the screen counts as the nearest one of the screen.
- When the button is let go, the selected text is **copied to the clipboard** and is selected no more. The text is what the screen draws in those cells, as plain text: each line without the spaces at its end, a new line between two lines, and no empty lines at the end. A selection of empty cells copies nothing. The message line says `Copied <n> characters.`
- A press without a move, or a move back to the cell of the press, is a click and copies nothing. A key, the wheel, a click of the right button and a change of the terminal's size end a selection without copying.
- The press that begins a selection does what a click there does (§13.12): a row is selected, a field gets its cursor. An open menu of a field closes when a selection begins.
- Only what is on the screen can be selected: for more lines of the Output tab than fit, scroll and copy again. The lines that frame a box are text of the screen like any other.

How the text gets to the clipboard, the other way of §13.13:

1. With a display (`WAYLAND_DISPLAY`, or `DISPLAY`), by the first of these programs that is in `PATH`, run without a shell, with the text on its standard input: `wl-copy --type text/plain` (Wayland), `xclip -selection clipboard -in`, `xsel --clipboard --input` (X11). It may run for 2 seconds. When it fails, the message line says so, as an error, and names `Shift`. Such a program leaves a process behind that holds the text until something else is copied: a clipboard of a desktop is kept by the program that copied. That process is the desktop's way, it is not stopped when Tube ends, and it holds nothing but the copied text.
2. Else Tube asks the terminal (OSC 52). A terminal does not say whether it did, so the message line says `Copied <n> characters, if your terminal allows it; else hold shift and select with the terminal.`

What is copied is only what is drawn, so no secret can be copied: a password is drawn as stars (D26) and is copied as stars. The copied text is never logged. At most 256 KiB are copied; a screen has far less.

## 14. Security

What Tube promises, and where it is kept:

| Promise | How | Tested by |
|---|---|---|
| The application's packets leave only through the tunnel | a network namespace with the loopback and `tube0` only (§8.1 to §8.3) | a test lists the interfaces and routes inside, and one sees every packet of the application on the TUN |
| No network without the VPN | the device exists only while Tube holds it; the pump is the only thing that moves packets; no fallback (§7, §8.2, §10) | tests that a connection inside fails before the pump runs, after the tunnel ended, and after Tube was killed |
| The names go to the VPN's DNS | §8.4 | a test resolves a name inside and sees the query on the TUN, to the configured server; with no server, the lookup fails |
| The application cannot change the namespace's network | it runs in a nested user namespace with no capability over it (§8.5) | a test tries (`RTM_NEWROUTE`) from inside and is refused |
| No root | Linux: nothing needs it; archtest rule 5 keeps `sudo` and helpers out. macOS: only the helper is root, the user installs it, and it does only what §19.5 lists (§19.12) | |
| The same on macOS | §19.12 says, for each promise of this table, how macOS keeps it and where it is weaker | §19.13 |
| Keys and passwords stay private | modes 0700 and 0600 (§5); the password in memory, and in a file of mode 0600 only when the user has it remembered (§6.6); never in a log, an error, a snapshot or on the screen, and so never in what is copied from the screen (§13.14). The value of `--password` is the exception that the user chooses: the list of processes shows it (§17) | tests of the modes; tests that a known secret appears in no log line and no error |
| Firefox runs inside the VPN also when the user's Firefox is open | a profile of its own (§8.7) | a test of the arguments that a program called `firefox` gets through the real path; that Firefox then is a process of its own was seen by hand (Firefox 160) |
| Hostile text cannot reach the terminal | `sanitize.Display` (§6.5); search domains checked (§7) | tests with escape sequences in names, remotes and pushed options |
| A profile runs nothing | only `ovpn` parses it; script options are refused or disabled (§6.2) | a test adds a profile with `up` and sees that nothing ran |
| The application's output cannot reach the user's terminal as it is | it is read from a pseudo-terminal and made into plain lines (§13.9) | a test writes random bytes and escape sequences and finds no control character in the lines |
| A switch or a disconnect opens no other way | they replace or remove the tunnel behind the same device; the namespace does not change (§10) | tests that a connection inside fails after a disconnect, and during a switch that fails |

Not promised: hiding from the VPN provider; protection against an application that talks to a process outside the namespace (§8.7, §17); anything about the traffic of the rest of the machine.

## 15. Logging

`slog`, JSON lines, to `tube.log` in the state folder (mode 0600). When the file passes 1 MiB it becomes `tube.log.1` (replacing the old one). The log has the start and the end of each run, the profile's id and name, the remote that answered, the addresses and DNS servers of the tunnel, the counters of the pump, and every error with its Tag and route. The route of an error that was made in a goroutine of Tube's goes on from the function that handed that work over, as if it had done the work itself, so the log says who asked for what failed: a failure of the device in the pump (§9) from the start of the pump, the end of the keeper's socket and the loss of the keeper (§8.1) from the start of the namespace and of the session, a try to connect again from the session's controller, a switch (§10) from the caller of `Use`, and a command of the TUI (§12.2) from the `Update` that made it (`errors.Async` of `github.com/rm4n0s/errors`; CLAUDE.md "Error handling"). The error of the tunnel that ends the pump is the library's and keeps the route that it came with. It never has a key, a password, a token, or a line of a profile. Nothing is logged to the terminal.

## 16. Testing

### 16.1 Isolation

No test, proof or check uses the user's profiles, state or applications. Go tests call `storagetest.Isolate(t)`, which sets `TUBE_CONFIG_DIR`, `TUBE_STATE_DIR`, `HOME` and the XDG variables to folders under `t.TempDir()`. Scripts run the program through `scripts/isolated.sh`. No test connects to a server on the internet, and none starts `firefox` or another application of the user.

### 16.2 Tests of the namespace

They run in the ordinary `go test`, as the user, and skip (saying why) when the machine does not allow user namespaces or the TUN device. The test is Tube's side: it starts the keeper from the test binary, holds the TUN's file descriptor, and plays the VPN itself: it reads the packets that a command inside sends (`ping`, a small program that the test builds) and answers them (an ICMP echo reply, a DNS answer). This shows §8 and the refusals of §14 without a VPN server.

### 16.3 Tests against the real OpenVPN server

Build tag `tube_server`, run under `scripts/vpn-ns.sh` (a private user and network namespace in which the test is root and has a loopback of its own). `vpntest` makes a CA, a server certificate and a client certificate in Go, writes a server configuration and a client profile, and starts `openvpn` as a server on `127.0.0.1` of that namespace, in its own process group, stopped by `t.Cleanup`. The tests skip when `openvpn` is not installed. They show the whole path: `tube --profile test ping -c 2 <the server's tunnel address>` ends with status 0; a name is resolved by a DNS server that the test runs on the server's tunnel address; when the server is stopped the application has no network, and when it is started again, it has (D14).

### 16.4 Tests of the TUI

They drive the model directly: `Update` with key, mouse and window-size messages, then `View`, compared with golden text files, with a fake clock, a fixed color profile and the fake application of `apptest`. The golden files hold the text without its colors. The add page of these tests lists folders that are held in memory, not the folders of the machine, and their clipboard is a function of the test, for reading and for copying, never the one of the machine (the proofs get no display of the machine, and a `wl-paste` and a `wl-copy` of their own); the tests of the real list read folders under `t.TempDir()`. No terminal is needed.

### 16.5 Proofs

A step that says so makes a proof with `scripts/tui-proof.sh`: the real program, isolated, in a private tmux server, gets keys and clicks of the mouse and the screen is saved as text in `docs/implemented-proof-images/`. A proof is looked at, not compared.

### 16.6 Tests on macOS

§19.13.

## 17. Known limits

- A program that hands its work to a process outside the namespace is not in the VPN (§8.7). The same holds for a program that asks a daemon of the machine over D-Bus or a Unix socket to do network work for it (a download service, a resolver asked over D-Bus by a program that does not use the C library's lookup).
- Services on the machine's own `127.0.0.1` cannot be reached from the application (a local proxy, a local web server).
- Programs that need to gain rights (`sudo`, a setuid program) do not gain them inside the namespace.
- IPv6 works only when the VPN gives an IPv6 address; else the application has IPv4 only.
- What gopenvpn-conn does not support is not supported: compression, proxies, static keys, encrypted private keys, challenge/response logins (its README lists them). The parser's error names the option.
- In the TUI the application's terminal is a dumb one that shows plain lines: a program that draws the whole screen (`vim`, `htop`, `less`) or needs every key (`ssh` to a shell with completion) is run with `--profile`, which gives it the real terminal. With `--profile` there are no tabs, and the profile cannot be switched while the application runs.
- A password that is given with `--password` is an argument of Tube: while Tube runs, the other users of the machine can read it in the list of processes (`ps`), and the shell may keep it in its history. `--auth-file`, the question on the terminal and the remembered password have neither problem.
- While the TUI is open, the mouse belongs to it: a drag selects and copies what is on the screen (§13.14), and the terminal's own selection works only while `Shift` is held (§13.12). More lines than the screen shows are copied one screen at a time.
- Flatpak and Snap applications are not tested.
- On macOS the limits of §19.12 come on top of these.

## 18. Milestones

| Milestone | Version | What works at its end |
|---|---|---|
| M0 Foundations | v0.1.0 | The module, the checks, the architecture tests, storage, clock, sanitize, logging |
| M1 Profiles and the VPN | v0.2.0 | The store of profiles; connecting a stored profile to a real OpenVPN server in a test |
| M2 The namespace | v0.3.0 | The keeper, the TUN device, addresses, routes, DNS, the application, the pump, the session; the refusals of §14 are tested |
| M3 The command line | v0.4.0 | `tube --profile <name> <application>` works end to end against a real server |
| M4 A session that changes | v0.5.0 | Reconnecting (D14); disconnecting and switching (D17); the session's status; the log of a terminal |
| M5 The TUI: the profiles | v0.6.0 | `tube <application>`: the pages of §13.1 to §13.7; selecting a profile connects and runs the application |
| M6 The TUI: the running application | v0.7.0 | The run screen: the Status, Output and Network tabs (D16, D17, D18) |
| M7 Release | v0.8.0 | `README.md`, `docs/GUIDE.md`, `docs/SECURITY.md`, the release build, the manual checks listed for the user |
| M8 macOS | v0.9.0 | §19: the helper, the launcher, the rules of pf, the utun device, the names; `tube firefox` on a Mac with the helper installed; the documents and the release build for macOS |

## 19. macOS

This section is how Tube works on macOS (D33 to D41). What it does not change is as the rest of this file says: the profiles, the VPN connection, the pump, the session, the command line, the TUI. The two questions it had for the user are answered (§19.14).

### 19.1 What is different, and why

- An ordinary user cannot make a utun device on macOS (`connect` of the utun control socket fails with "operation not permitted"; seen on 2026-11-29), and macOS has no namespaces. So the network of one application cannot be made private by the user alone: a program that runs as root, the **helper**, makes the device and tells the firewall (pf) which packets go into it (D33).
- The application is not alone in a network of its own, as on Linux. It runs among the other programs of the machine, and pf picks its packets out by a group that only the application of a run has (D34). Everything of the application that pf cannot pick out by that group is a limit (§19.12).

### 19.2 The processes

```
                      the user's session                                   root
┌──────────────────────────────────────────────────────────┐   ┌──────────────────────────────┐
│ tube                                                     │   │ the helper (LaunchDaemon)    │
│  TUI, profiles                                           │   │  slots, utun devices,        │
│  *openvpn.Conn ── UDP/TCP ──► VPN server                 │◄─►│  the rules of pf, watchdog   │
│        ▲                                                 │   └──────────────┬───────────────┘
│        │ pump (IP packets)                               │                  │ makes, keeps a
│        ▼                                                 │                  ▼ descriptor
│  the utun's descriptor (from the helper) ◄───────────────┼────────────── utunN
│                                                          │                  ▲ pf: route-to
│ the application (group _tubeN) ── TCP, UDP ──────────────┼──────────────────┘
│ tube-socks (group _tubeN): SOCKS5 and names (§19.9) ─────┼──────────────────┘
└──────────────────────────────────────────────────────────┘
```

- **Tube**: as on Linux, but instead of a keeper it talks to the helper, and it starts the application itself, through the launcher (§19.8). It holds the device's descriptor and runs the pump.
- **The helper**: `tube` again, the copy that `--install-helper` made, started by launchd as root, with `tube-helper` as `argv[0]`. It serves every Tube of every user of the machine, one run in one slot (§19.4).
- **The application** and **tube-socks**: processes of the user whose group is the slot's group. tube-socks is `tube` again with `tube-socks` as `argv[0]` (§19.9, D39).

### 19.3 The helper: installing and removing

`sudo tube --install-helper` (D36). Tube refuses it without root (`HelperInstallNeedsRoot`, with the command to type) and on another system. It says what it does, line by line, and does, in this order:

1. Checks that `/etc/pf.conf` has `anchor "com.apple/*"` (the only place where the default `pf.conf` lets other rules in). Without it, it refuses and says why (`HelperPfConfNoAnchor`); Tube never changes `/etc/pf.conf`.
2. Copies the running binary to `/Library/PrivilegedHelperTools/io.github.rm4n0s.tube/tube` (owner root, group wheel, mode 0755, the folder 0755). The helper runs this copy: a later change of the user's own `tube` does not change what runs as root.
3. Makes 8 groups, `_tube1` to `_tube8` (`/usr/bin/dscl`), with the lowest group ids from 470 up that no group of the machine has, and makes for each a launcher: `launch-<n>` in the same folder, a copy of the binary (an APFS clone) with owner root, group `_tube<n>` and mode 2555 (setgid; no one may write it).
4. Writes `/Library/Application Support/io.github.rm4n0s.tube/helper.json` (root, 0644): the version, the socket, the log, the start of the anchors' names (`com.apple/tube.`), and for each slot its number, its group, the group's id and the launcher's path. The helper reads only this file, and refuses one that is not whole and checked (absolute paths, an anchor under `com.apple/` with no space, quote or `*`, 1 to 8 slots numbered from 1, each with its own group id): `HelperConfigInvalid` (step 8.4).
5. Writes `/Library/LaunchDaemons/io.github.rm4n0s.tube.helper.plist` (root, 0644: the copy as `Program`, and `tube-helper --config <helper.json>` as `ProgramArguments`, `RunAtLoad`, `KeepAlive`) and starts it (`/bin/launchctl bootstrap system <plist>`).
6. Waits up to 10 seconds for the helper's socket and says `hello` (§19.5). It then says that the helper is installed, and its version.

Installing again replaces everything: it is how the helper gets the version of a new Tube (§19.11). It is refused while a run is active (`HelperBusy`), naming the runs.

`sudo tube --uninstall-helper` stops the helper (`launchctl bootout`), which first ends every run as §19.10 says, removes the rules of pf it made and gives back its token of pf, and then removes the files, the folders and the groups of steps 2 to 5. `tube --helper-status` (no root) says whether the helper answers, its version, and how many slots are in use, by which users (the `status` message of §19.5). When the helper does not answer it says how to install it, and ends with 125. Each of the three options goes alone, with no other option and no application (`TubeHelperOptionAlone`); on Linux they are refused (`TubeHelperNotHere`) (step 8.4).

**What the helper is.** The same binary, started as `tube-helper`. It runs only these programs, by their paths, with an empty environment but `PATH=/usr/bin:/bin:/usr/sbin:/sbin`, never a shell (§4.2 rule 5): `/sbin/pfctl` (rules, the token, the status), `/sbin/ifconfig` (the device's addresses and MTU), `/usr/bin/dscl` (the groups, when installing and removing), `/bin/launchctl` (when installing and removing). Its log is `/Library/Logs/io.github.rm4n0s.tube/helper.log` (root, 0644, also after a rotation: `logging.OpenWithMode`), as §15 says of Tube's, with no secret: the helper is told none.

### 19.4 Slots: the group of a run

A run takes one of the 8 slots, and has its group (`_tube<n>`), its launcher (`launch-<n>`) and its device. The helper gives a free slot to a Tube that opens a run, and it belongs to the user that Tube runs as (the uid of the socket's peer, `LOCAL_PEERCRED`).

- A process gets the slot's group only through its launcher: the setgid bit makes the group of the launcher its effective group, and the launcher makes it the real and the saved one too (`setregid`), so that the application has the slot's group as its only group but for the user's supplementary groups. pf looks at the effective group.
- The launcher works only for the slot's user and only once per start: it shows the helper a token that Tube gave it (§19.8). Another user, or the same user without Tube, cannot get a process into a slot.
- A slot is free again only when no process of the machine has its group any more (the helper looks every second, by `kern.proc.all`). So a process that the application left behind keeps its group, and the rules of the slot, until it ends.
- More than 8 runs at once on the machine: `HelperNoFreeSlot`.

### 19.5 The helper's protocol

The socket is `/var/run/io.github.rm4n0s.tube.sock` (`SOCK_STREAM`, mode 0666: every user may talk to the helper; what they may do is checked). Each message is a 4-byte length (at most 64 KiB) and JSON, as in §8.1; a descriptor goes with its message (`SCM_RIGHTS`). A message must arrive within 10 seconds of the one before it until the connection has opened a slot; after that the connection is the run's, and is read without a deadline until it closes. Every answer has a deadline of 10 seconds to be written. At most 32 connections at once (step 8.4).

| From | Message | Meaning |
|---|---|---|
| Tube | `hello` (Tube's version) | the helper answers `welcome` (its version), or `failed` `HelperOtherVersion` when the versions are not the same |
| Tube | `open` | take a free slot: the helper makes the device, keeps a descriptor of it, and answers `opened` (slot, group id, the launcher's path, the device's name, a token of 32 random bytes) with another descriptor of the device |
| Tube | `configure` (a `Network`, and the port of tube-socks once it listens) | the device gets the tunnel's addresses and MTU (§19.7), and the slot's rules become those of a connected run (§19.6), with the lines of tube-socks when the port is given; `configured` or `failed`. Tube sends it again once tube-socks listens (§19.8), and after a reconnect or a switch |
| launcher | `admit` (slot, token) | `admitted` when the peer is the slot's user, its effective group is the slot's, and the token is the slot's and was not used yet (a new start needs a new token: `token` from Tube gives one); else `failed` `HelperAdmitRefused` |
| Tube | `token` | a new token for the next start in this slot (tube-socks and the application each need one). Each token lets one launcher in once; a slot keeps at most 8 tokens that were not used, and a newer one pushes out the oldest (step 8.4) |
| anyone | `status` | the helper answers `status` (its version, and for each slot in use its number, its user and whether its run is over while processes of its group are left); it is what `tube --helper-status` and the install's check for runs use (step 8.4) |
| helper | `broken` (reason) | the rules stopped working and the application was killed (§19.10) |
| Tube | `close` | the run is over; the connection closing means the same. It gets no answer: the helper closes the connection |

A message carries at most one descriptor; the reader has room in its control buffer for every descriptor that one send may carry (254 on macOS, 253 on Linux), because macOS puts all of them into the reader but tells only of those that fit, and the others would stay open unseen. Every descriptor beyond the first is closed, and so is each one of a message that is refused (step 8.3).

The helper checks what it is given: a `Network` as §7 does (at most one IPv4 and one IPv6 address, none of them unspecified, loopback, multicast or link-local, and an MTU of 576 to 65535); a port of 1 to 65535; a slot and a token of the right size. The rules of pf are written from these checked values only, never from text of the client.

### 19.6 The rules of pf

The helper takes a token of pf (`pfctl -E`) while any slot is in use, and gives it back (`pfctl -X <token>`) when none is: pf may have been on or off before, and stays as it was for everything else. Each slot has an anchor of its own, `com.apple/tube.<n>`, and loads it whole each time (`pfctl -a com.apple/tube.<n> -f -`, the rules on its standard input), so that a change is at once. With `G` the slot's group id and `utunK` its device:

A slot that is open and not configured yet, or whose run is over (its processes may still live):

```
block drop out quick proto { tcp udp } from any to any group G
```

A configured run (the address `A` is the tunnel's IPv4 address, §19.7; `P` the port of tube-socks on `127.0.0.1`, §19.9):

```
pass out quick on utunK all
block drop out quick on lo0 proto { tcp udp } from any to 127.0.0.1 port P group != G
pass out quick on lo0 proto { tcp udp } from any to 127.0.0.1 port P group G no state
pass out quick on lo0 proto { tcp udp } from 127.0.0.1 port P to any group G no state
block drop out quick on lo0 proto { tcp udp } from any to any group G
pass out quick on ! utunK route-to (utunK A) inet proto { tcp udp } from any to any group G keep state
block drop out quick proto { tcp udp } from any to any group G
```

Until tube-socks listens (the first `configure`, §19.8), the second, third and fourth lines are left out: the group then has no loopback at all. With an IPv6 address `B` from the VPN, a line as the sixth with `inet6` and `(utunK B)` comes after it; without one, the last line drops the group's IPv6 (D10's "every address family the VPN gave").

- The sixth line is what was shown on 2026-11-29 (§2, D34) and again in step 8.1, with `A A` as the device's addresses: only the group's TCP and UDP went into the device, and with `keep state` the replies that came back through it reached the program.
- The loopback lines (D41): the group reaches tube-socks and nothing else on `lo0` (not a service of the machine on `127.0.0.1`, as on Linux, §8.6, and not a server of its own, which on Linux it can), and a program outside the group does not reach tube-socks (the second line) nor any other server of the group (the fifth line drops that server's answer). Every line matches a packet on its way out, where `group` is the sending socket's group, which the experiment showed. Step 8.1 showed these lines doing exactly that, and also why the first design did not: a tag of pf does not stay on a packet of `lo0` from its way out to its way in, and with `keep state` on `lo0` the group did not even reach its own servers (`docs/implemented-proof-images/8.1-mac.txt`, section 4). `group` on a packet's way *in* names the receiving socket's group (shown there too), which cannot tell who sent it.
- The rules are written back by `pfctl -a ... -s rules` with a rule for each protocol (`proto tcp`, `proto udp`), `group = G`, and lines about ALTQ before them; the watchdog of §19.10 compares with that form.
- The `inet6` line is **not shown yet**: the development Mac had no IPv6 route in step 8.1.
- pf matches a group only for TCP and UDP: its ICMP is not picked out (D40, Q2).
- A packet of the group to the VPN's own network goes into the device too: the device's address has no route but to itself (§19.7).

### 19.7 The device and the address of the packets

- The helper makes the device (`socket(PF_SYSTEM, SOCK_DGRAM, SYSPROTO_CONTROL)`, `CTLIOCGINFO` of `com.apple.net.utun_control`, `connect` with the unit that the kernel picks; the name by `getsockopt` `UTUN_OPT_IFNAME`). It gives it the tunnel's addresses with itself as the other end (`ifconfig utunK inet A A`, and `inet6 B/128` when there is one), so that the kernel adds no route through the device to anything but those addresses, and the tunnel's MTU. A `configure` after a reconnect or a switch replaces them.
- Each packet on the device begins with 4 bytes, the address family in network order (2 for IPv4, 30 for IPv6). Tube's side (`sandbox`'s device for macOS) takes them away on reading and puts them in front on writing: the pump gets and gives plain IP packets, as from Linux's TUN device, and does not change.
- **The source address** (D37). A packet that pf sends into the device keeps the source address that the machine chose, the address of its own interface (`192.168.0.114` in the experiment). Tube's side of the device puts the tunnel's address in its place before the pump gets the packet, and corrects the checksums (IP, TCP, UDP; RFC 1624, without summing the whole packet again). It keeps, for each flow (protocol, local port, remote address and port), the address that it replaced, and writes it back into the destination of the packets that come from the tunnel, and into the packet inside an ICMP error, so that the application's TCP learns the path's MTU. A packet from the tunnel of no known flow is dropped and counted. A flow is forgotten when TCP closed it, or after the times of pf's states (as `pfctl -s timeouts` shows them). The times are pf's defaults: a TCP flow that saw only its SYN 120 s, an established one 24 h, after the first FIN 900 s, after both 45 s, after a reset 90 s; a UDP flow 60 s; each counted from the flow's last packet. At most 65536 flows are kept, and a new one beyond that is dropped and counted. A fragment that is not the first has no ports: it belongs to the flow of its remote address that saw a packet last (its first fragment, in practice). A new address of the tunnel (a `configure` after a reconnect or a switch) forgets the flows of its family (step 8.3).
- The device's side also drops what is neither TCP nor UDP nor an ICMP error for a known flow, and counts it, in both ways.
- The helper keeps its own descriptor of the device, so that the device lives until the helper has made the slot's rules those of a run that is over (§19.10): a packet that pf sends into a device that nobody reads is dropped, and never goes out another way.

### 19.8 Starting the application: the launcher and the probe

Tube starts the application, with the terminal and the pseudo-terminal of §8.5, as `launch-<n>`, the slot's launcher, with the application's path and arguments as its arguments, and file descriptor 3 a pipe from Tube.

1. The launcher is `tube` with the slot's group as its effective group. `main` looks at that before anything else, before `argv[0]`: a `tube` whose effective group is not its real group is a launcher and does nothing else. The launcher reads no environment variable and no file.
2. It reads the token and a 16-byte nonce from descriptor 3 (49 bytes: the slot's number in one byte, the 32 bytes of the token, the nonce), connects to the helper and is `admitted`, or ends with status 125.
3. It makes the slot's group its real and saved group (`setregid`), sends one UDP packet with the nonce to `192.0.2.1` port 9 (TEST-NET-1), and waits on descriptor 3.
4. Tube's side of the device sees that packet (and drops it): pf sent it into the device, from a process of the slot's group, with the tunnel's address after the rewriting of §19.7. Tube writes "go" (the byte `g`) on descriptor 3, the launcher closes it and `exec`s the application in its own place: the process that Tube started is the application.
5. When the packet does not come within 3 seconds, Tube kills the launcher and ends with `MacProbeNotSeen`: the rules of pf are not working (another program's `pf.conf` without the anchor, pf refusing them), and the application is never started outside the VPN (D38). The same when the helper's watchdog (§19.10) finds the slot's rules gone before the probe came: it kills the launcher and sends `broken`, and Tube ends with `MacProbeNotSeen` with the helper's reason (step 8.5).

tube-socks (§19.9) is started the same way, before the application, with `tube` (the user's own binary, `os.Executable`) as the program. It listens on `127.0.0.1` on a port that the system chooses and tells Tube the port over its socket pair; Tube sends `configure` again with the port (§19.5), and only then tells tube-socks to take connections and starts the application. Before that the group has no loopback (§19.6), so no connection to tube-socks can be made from anywhere in between.

The application gets what §8.5 says: the working folder, the environment with `TUBE=1`, `TUBE_PROFILE` and `MOZ_NO_REMOTE=1` (and `ALL_PROXY`, §19.9), and for Firefox and Thunderbird the profile of §8.7. As there, it is found in `PATH` first; on macOS a name that is not found there is looked for as `/Applications/<Name>.app/Contents/MacOS/<name>` and then in `~/Applications`, `<Name>` being the name with its first letter in upper case (`firefox` is `/Applications/Firefox.app/Contents/MacOS/firefox`). An application started that way is a process of its own, as from Linux's terminal: it does not go through `open` or LaunchServices, which would start it outside the group.

The clipboard of §13.13 and §13.14 is read with `/usr/bin/pbpaste` and written with `/usr/bin/pbcopy` on macOS, with no display to look for.

### 19.9 The names (DNS)

The user accepted this as proposed (D39, §19.14).

On macOS a program that looks a name up the usual way (`getaddrinfo`) asks `mDNSResponder`, a daemon of the machine that is not in the group, and it asks the machine's DNS servers outside the VPN. pf cannot tell those queries from the machine's own. So the names go to the VPN only for programs that ask a proxy for them:

- **tube-socks**, a process of the run's group (§19.8), is a SOCKS5 proxy (`CONNECT` only, no authentication; with a name or an address) on `127.0.0.1`, on a port that the system chose. The loopback rules of §19.6 let only the group reach it. It looks names up itself, with UDP and then TCP to port 53 of the run's DNS servers (the ones §8.4 says), which go through the tunnel because tube-socks is in the group; `/etc/hosts` first, then the search domains for a name without a dot; AAAA only when the tunnel has an IPv6 address. It refuses a connection to the loopback, to an unspecified and to a multicast address (reply 2). Its connections are in the group too: they go through the tunnel.
- **How it starts** (step 8.6): `tube` itself, started by the slot's launcher (§19.8) with the slot's first token and `tube-socks` as its argv[0], before the application. Its end of a socket pair is its descriptor 4; over it, one JSON object per line, it says `{"type":"port","port":P}` (or `failed`, with a text) once it listens, and Tube sends `configure` again with the port (`socks_port`, which the rules of §19.6 take), then `{"type":"network","dns":[...],"search":[...],"ipv6":...}` and `{"type":"accept"}`; only then does it take connections. Tube asks the helper for a new token (`token`) for the application's launcher: a token lets one launcher in, once. Tube sends `network` again after each `Configure` (a reconnect, a switch). When Tube closes its end, tube-socks ends; Tube kills it after the kill delay if it did not.
- **Firefox and Thunderbird**, on Tube's own profile (§8.7, D28), get a `user.js` in that profile, written before each start (mode 0600, through a temporary file): `network.proxy.type` 1, `network.proxy.socks` `127.0.0.1`, `network.proxy.socks_port` the port, `network.proxy.socks_version` 5, `network.proxy.socks5_remote_dns` on (`network.proxy.socks_remote_dns` is the SOCKS4 one in Firefox now; both are on), `network.proxy.no_proxies_on` empty, `network.proxy.failover_direct` off, `network.dns.disablePrefetch` on, `network.trr.mode` 5 (off), `network.http.http3.enable` off and `media.peerconnection.ice.proxy_only_if_behind_proxy` on. Firefox then looks up no name itself.
- **Every application** gets `ALL_PROXY=socks5h://127.0.0.1:<port>` (and `all_proxy`, both in place of the user's): `curl` and other programs that read it use the proxy, and the names with it.
- A program that ignores the proxy still has all its TCP and UDP in the tunnel, but its names are looked up by macOS outside the VPN. Tube says so when it starts the application: `tube: on macOS the names of programs that do not use the proxy are looked up outside the VPN (§19.9)`, but not for Firefox and Thunderbird on Tube's profile.

### 19.10 When something breaks

- **Tube ends, or is killed.** The helper sees the connection close. It makes the slot's rules those of a run that is over (§19.6): the group has no network from then on. It then closes its descriptor of the device, sends SIGTERM to every process of the group, SIGKILL five seconds later (as the keeper does, §8.1), and frees the slot when none is left.
- **The helper ends, or is killed.** launchd starts it again. It loads the rules of a run that is over into the anchor of every slot (the rules of pf outlive the helper), stops the processes of every slot's group as above, and takes a new token of pf (a token of the old helper may stay; pf then stays on, which drops nothing). Tube sees its connection close: the application is being stopped, and Tube ends with `MacHelperLost` (status 125) and says why.
- **The rules stop working** while an application runs (D38). Every second the helper looks at whether pf is on (`pfctl -s info`) and whether the slot's anchor has its rules (`pfctl -a com.apple/tube.<n> -s rules`: as many lines as were loaded, a line with `{ tcp udp }` counting as the two that pf writes back, and the last one the drop of the group's UDP; step 8.4). When not, it kills every process of the group at once (SIGKILL), loads the rules again, and sends `broken` to Tube, which ends with `MacRulesGone` (status 125) and says what happened. Between the change and the kill, at most a second, the application may reach the machine's network (§19.12).
- **The VPN connection ends, is switched or disconnected** (D14, D17, D20): as on Linux. The pump stops, the device stays, its packets are dropped; the rules stay. A `configure` gives the new tunnel's addresses.
- **The machine sleeps, or changes its network** (Wi-Fi to Ethernet): the rules name no interface but the device and `lo0`, so they still hold; new flows get the new source address, and §19.7 rewrites it the same.

### 19.11 The check at the start

Before the TUI opens (and before `--profile` connects) Tube connects to the helper and says `hello` (`sandbox.Check`, with Tube's version). When there is no helper: `MacHelperNotInstalled`, "Tube needs its helper on macOS. Install it once with: sudo tube --install-helper". When its version is another (the helper's `failed` with `HelperOtherVersion`): `MacHelperOtherVersion`, "The helper is version X; this Tube is Y. Install it again with: sudo tube --install-helper". No free slot (as many slots in use, by `status`, as the helper has, `helperwire.Slots`): `MacNoFreeSlot`. These end Tube with status 125, before anything is asked or connected. A slot taken by another run between the check and the start makes `open` fail with the helper's `HelperNoFreeSlot`, and Tube ends with `MacOpenFailed`, which says it (step 8.5).

The Tags of Tube's side on macOS begin with `Mac` (step 8.5): the helper's own Tags (`HelperOtherVersion`, `HelperNoFreeSlot`, ...) are those that it sends in `failed`, and the two that Tube tells apart are constants of `helperwire`, which both sides import.

### 19.12 The promises on macOS, and the limits

| Promise of §14 | On macOS | Tested by |
|---|---|---|
| The packets leave only through the tunnel | the TCP and UDP of the run's group go into the device (§19.6), with the tunnel's address (§19.7); the group's last rule drops everything else of TCP and UDP | the root tests of §19.13 see every packet of a program of the group in the device and none of a program outside |
| No network without the VPN | a slot's rules before `configure` and after the run drop the group's TCP and UDP; between a loss and a reconnect the device's packets are dropped (§19.10) | root tests before the pump runs, after the tunnel ended, and after Tube was killed |
| The names go to the VPN's DNS | for programs that use the proxy (§19.9, D39) | a test resolves a name through tube-socks and sees the query in the device |
| The application cannot change its network | it is a process of the user: the device and the rules are root's. All its group ids are the slot's, so it cannot take another group as its effective group | a root test: a program of the group tries `setegid` to the user's own group and is refused |
| Every start is in the VPN | the probe (§19.8) | a root test with the slot's rules removed: the application is not started |
| No root but the helper | Tube never runs `sudo`; the helper does only what §19.5 lists, only for the slot's user | tests of `admit` with another uid, another group, an old token |

Limits, in addition to §17:

- **Programs that hand their network work to a process that launchd starts** are outside the VPN: such a process is not a child of the application and does not have its group. That is Safari and the other programs built on Apple's WebKit (its network process is an XPC service), Mail, `open`, background downloads (`nsurlsessiond`), and every XPC service. Firefox, Thunderbird, Chrome and its kin, and programs of the command line start their helpers as their own children: those are inside.
- **The loopback** (D41): a program of the group reaches on `127.0.0.1` only tube-socks, and not a server that the application itself started there (on Linux it can, §8.6). An application that talks to its own processes over TCP on `127.0.0.1` does not work in Tube on macOS; Firefox, Thunderbird and Chrome talk to their children by other means.
- **ICMP** of the application is not in the VPN (D40): pf cannot pick it out by the group, so Tube refuses `ping`, `ping6`, `traceroute`, `traceroute6` and `mtr` there.
- **The names** of a program that does not use the proxy are looked up outside the VPN (D39).
- **A second, at most**, between an administrator turning pf off (or removing the rules) and the application being killed, in which it may reach the machine's network (§19.10). pf is not turned off by anything but an administrator.
- **A program that puts its own rules into pf** before Tube's (an anchor whose name sorts before `tube.`, with a `quick` rule that passes everything) takes the group out of the VPN; the probe sees it at every start, but not while the application runs.
- **The application reaches the VPN only while the machine has a route** for it: the machine chooses where a packet goes before pf sends it into the device. With no IPv6 route of the machine there is no IPv6 through the VPN either.
- At most **8 runs at once** on the machine; the helper must be **installed again after each new version** of Tube.
- The release's files are not signed by Apple: macOS marks a downloaded archive, and the user takes the mark away (`xattr -d com.apple.quarantine tube`) or builds with `go install`. `docs/GUIDE.md` says how.

### 19.13 Testing on macOS

- **Without root**, in the ordinary `go test` on any system: the text of the rules of pf (`helperwire`, golden files), the protocol between Tube, the launcher and the helper over socket pairs with a fake of what the helper does to the machine, the device's side (the 4 bytes, the rewriting of addresses and checksums, ICMP errors, flows) over a socket pair, `socks` against a DNS server and a TCP server of the test on `127.0.0.1`, the `user.js` of Firefox, and finding an application in `/Applications` (in a folder of the test).
- **With root**, tag `tube_mac_root`: `scripts/mac-root.sh` builds the test binaries as the user and runs them with `sudo`, in the Terminal panel, where the user types the password; an agent never types it (CLAUDE.md). The tests install a helper of their own (label `io.github.rm4n0s.tube.test`, groups `_tubetest1` and `_tubetest2`, anchors `com.apple/tubetest.<n>`, its own socket `/var/run/io.github.rm4n0s.tube.test.sock`, which the tag gives `helperwire.Socket` in the test binaries, launchers included) and remove all of it at the end, also when they fail. They play the VPN on the device, as §16.2 does on Linux, with a tunnel in memory and the test binary as the application, and show the rows of §19.12 (`cmd/tube` from step 8.5: UDP and TCP answered through the tunnel with the tunnel's address on every packet; nothing before `configure`; nothing after the tunnel ended; Tube killed; the anchor flushed while the application runs, and before it starts).
- **Against a real OpenVPN server**, tag `tube_mac_vm` (with `tube_mac_root`): the server runs in a Linux virtual machine on the Mac (UTM, on the Mac's private network `192.168.64.0/24`), never on the internet, and the tests run `tube --profile` against it. `scripts/mac-vm-server.sh start`, run as the user, makes the certificates as `vpntest` does (`TestMacVMPrepare`), and starts `openvpn`, a DNS server on the server's tunnel address and an HTTP server that answers with the address it sees, on free ports of the VM that it opens in the VM's firewall for the run only; `stop` removes all of it. `scripts/mac-root.sh --vm <folder>` runs `TestMacVMAsRoot` with the root tests: with the test helper installed, it runs a `tube` built with the tag `tube_mac_root` as the user, with the test binary as the application, which must be seen with the tunnel's address at the server's tunnel address, at the VM's own address and by a name through tube-socks, while the test outside the group is seen with the Mac's. The process that connects needs macOS's Local Network permission, which is the user's to give.
- What only a real desktop shows (Firefox on a "what is my address" page, a video, sleep and wake) goes into `docs/MANUAL-CHECKS.md`.

### 19.14 The questions that were put to the user

Both answered on 2026-11-29: "Accept both".

- **Q1, the names.** Accepted (D39): the proxy for Tube's Firefox and Thunderbird, `ALL_PROXY` for the others, and a line that says the names of the rest go outside the VPN. Not proposed: (b) taking the system's resolver away from the application (`sandbox-exec`, which Apple marks as old, and which Firefox's own sandbox does not run under), so that a program that does not use the proxy finds no names at all; (c) giving the whole machine Tube's DNS servers while a run lasts, which breaks D2 ("nothing else changes").
- **Q2, ICMP.** Accepted (D40): Tube refuses to start `ping`, `ping6`, `traceroute`, `traceroute6` and `mtr` on macOS, with `MacNoICMP`, which says why; the ICMP of other programs goes outside the VPN (it is rare in programs that are not those). Not proposed: dropping all ICMP echo of the whole machine while a run lasts.
