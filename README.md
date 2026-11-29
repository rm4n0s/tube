# Tube

<p align="center">
  <img src="docs/logo.svg" width="160" alt="The logo of Tube: a cat blows paper bullets through a tube">
</p>

Tube runs one application through a VPN, and only that application. Every other program on the
machine keeps using the machine's own network. It runs on Linux and on macOS.

```
tube firefox
tube --profile work curl https://example.com
```

`tube firefox` opens a terminal UI, in color, that you use with the keys or with the mouse. It
has your OpenVPN profiles (`.ovpn` files): you add them (from a list of your folders), look at,
change and delete them there, and select one. Tube connects to it and starts Firefox so that all
of Firefox's network goes through that VPN: TCP, UDP, ICMP and the looking up of names. The
terminal UI stays open while Firefox runs, and closes by itself when you close Firefox. It has
three tabs:

- **Status**: the connection and its traffic.
- **Output**: what the application prints.
- **Network**: switch to another profile, or take the network away.

Before the VPN is connected, and after it has ended, the application has no network at all.
(On macOS ICMP and the names that a program looks up without the proxy are not in the VPN:
"Limits" below.)

`tube --profile work curl https://example.com` does the same without the terminal UI. It is for
scripts and for programs that need the whole terminal. `--profile` also takes an `.ovpn` file,
which is added the first time: `tube --profile ~/Downloads/work.ovpn curl https://example.com`.
What that run is missing (the user name, the password, DNS servers) is asked on the terminal,
and saved when you say so; `--username`, `--password`, `--auth-file`, `--dns` and `--save` give
it without a question (`docs/GUIDE.md`).

```
 Tube   ping through test   connected 00:00:00   ↓ 0 B/s  ↑ 0 B/s
[Status]  Output  Network
────────────────────────────────────────────────────────────────────────────────────────────────────
Application   ping, running
VPN           test, connected for 00:00:00
Address       10.8.0.2/24
DNS servers   -
MTU           1500

↓ Received    168 B    2 packets   0 B/s
↑ Sent        168 B    2 packets   0 B/s
  Dropped     0 packets
```

(The first lines of `docs/implemented-proof-images/ui-status.txt`, made with `scripts/tui-proof.sh`
against a test server.)

## gtube: Tube with windows

`gtube` is a second program in this repository, for Linux: Tube with windows in place of the
terminal UI. It puts applications in the menu of your desktop, each with Tube's logo on its
icon; such an entry starts the application through a VPN that you select in a window first.
While the application runs the window shows the connection, the traffic and the output, as the
terminal UI does, and it goes to the tray when you close it.

```
gtube                put applications in the menu, and keep the profiles
gtube firefox        select a VPN in a window, and run Firefox through it
```

<p align="center">
  <img src="docs/gtube-menu.png" width="700" alt="gtube alone: the applications of the desktop on the left; on the right the selected one, its icon with Tube's logo on it, and the button Install">
</p>

`gtube` alone lists the applications of the desktop. Select one and press `Install`: the menu
gets `Firefox (Tube)`. That entry runs `gtube firefox`, which opens your profiles (in the
picture, for `ping`):

<p align="center">
  <img src="docs/gtube-profiles.png" width="700" alt="gtube with an application: the profiles, one selected, and the button Connect and run">
</p>

Select a profile; gtube connects it and starts the application, with all of its network in that
VPN and nothing else of the machine. gtube uses the profiles of `tube`, and keeps the same
promises (`docs/SECURITY.md`). `docs/GUIDE.md` ("gtube: Tube with windows") says more.

(Both pictures are made by `scripts/gui-proof.sh`: the real gtube, away from the files of the
machine, in a compositor without a screen.)

## How it works

On Linux, Tube needs no root, no `sudo`, no system service and no installed `openvpn`. The
application runs in a private user, network and mount namespace. Its only way out is a TUN
device, and Tube feeds that device from the VPN connection. Nothing of the machine's network
configuration changes.

On macOS an ordinary user can make neither a network device nor a namespace, so Tube has a
helper that runs as root, which you install once with `sudo tube --install-helper`. For each run
the helper makes a utun device and puts rules into the firewall (pf) that send every TCP and UDP
packet of the application, and only of it, into that device: the application runs with a group
of its own, `_tube1` to `_tube8`, and the rules pick its packets out by that group. Tube itself
still never runs `sudo`, and needs no installed `openvpn`. `docs/GUIDE.md` ("On macOS") says what
the helper does and how to remove it.

## What it needs

On Linux:

- Linux, on x86-64 or arm64.
- A kernel that lets an ordinary user make user namespaces. Three settings decide it:
  - `user.max_user_namespaces` must be above 0.
  - On Debian, `kernel.unprivileged_userns_clone` must be `1`.
  - On Ubuntu 24.04 and later, `kernel.apparmor_restrict_unprivileged_userns` must be `0`, or
    an AppArmor profile must allow Tube.
- `/dev/net/tun` that you may open (mode 0666, the default of the distributions).
- A terminal, for the terminal UI. `--profile` needs none.

Tube checks this when it starts, and says what is missing. `docs/GUIDE.md` ("What Tube needs")
shows how to look at these settings.

`gtube` needs the same, and a desktop in place of the terminal: Wayland or X11. Its tray icon
needs a desktop that shows such icons (KDE Plasma, XFCE, Cinnamon; GNOME with the AppIndicator
extension); without one the window is minimized instead of hidden. The file chooser and the
notifications are the desktop's own.

On macOS:

- macOS on Apple silicon or Intel.
- Its helper, installed once by an administrator: `sudo tube --install-helper`, again after each
  new version of Tube. `tube --helper-status` says whether it runs.
- `/etc/pf.conf` with its default line `anchor "com.apple/*"`, which every macOS has unless it
  was changed.
- A terminal, for the terminal UI. `--profile` needs none.

## Building and installing

With Go 1.27.3 or later:

```
go install github.com/rm4n0s/tube/cmd/tube@latest
```

or, in a clone of this repository:

```
go build -o tube ./cmd/tube
```

gtube, on Linux, is built the same way:

```
go install github.com/rm4n0s/tube/cmd/gtube@latest
```

[Soft](https://github.com/rm4n0s/soft) installs both, with their entries in the menu of the
desktop (`soft.toml`):

```
soft install github.com/rm4n0s/tube
```

Tube and gtube have no cgo: `CGO_ENABLED=0` builds them too. `scripts/build-release.sh` builds the
archives of a release for linux/amd64, linux/arm64, darwin/arm64 and darwin/amd64; the Linux
archives have `gtube` beside `tube`. The macOS files are not
signed by Apple: macOS marks a downloaded archive, and `docs/GUIDE.md` ("On macOS") says how to
take the mark away, or to build Tube yourself with `go install`.

## Limits

- A program that hands its work to a process outside the namespace is not in the VPN. For
  Firefox and Thunderbird would do so when one is already open; for them Tube uses a profile of
  its own, so `tube firefox` is in the VPN also then. `docs/GUIDE.md` says more.
- Services on the machine's own `127.0.0.1` cannot be reached from the application.
- Programs that need to gain rights (`sudo`, a setuid program) do not gain them inside.
- IPv6 works only when the VPN gives an IPv6 address.
- What gopenvpn-conn does not support is not supported: compression, proxies, static keys,
  encrypted private keys, and challenge/response logins.
- In the terminal UI the application's terminal shows plain lines. A full-screen program
  (`vim`, `htop`, `ssh`) is run with `--profile`.
- Flatpak applications run through Tube (`tube flatpak run org.mozilla.firefox`, and gtube makes
  menu entries for them), with the limits that `docs/GUIDE.md` ("Flatpak applications") names.
  Snap applications do not, and gtube makes no menu entry for them.
- gtube is for Linux only.
- On macOS:
  - programs that leave their network to a process that macOS starts (Safari and other WebKit
    programs, Mail, `open`) are not in the VPN;
  - ICMP is not, so Tube refuses `ping`, `traceroute` and `mtr` there;
  - the names of a program that does not use Tube's proxy are looked up outside the VPN (Firefox,
    Thunderbird, `curl` and the programs that read `ALL_PROXY` use it);
  - the application cannot reach its own servers on `127.0.0.1`;
  - at most 8 runs at once.

  `docs/GUIDE.md` ("On macOS") and `docs/SECURITY.md` say more.

## Documents

- `docs/GUIDE.md`: how to use Tube, and what its errors mean.
- `docs/SECURITY.md`: what Tube promises, what it does not, and how to report a problem.
- `docs/SPEC.md`: the specification.
- `docs/IMPLEMENTATION.md` and `docs/IMPLEMENTED.md`: the plan, and the log of what was done.
- `docs/MANUAL-CHECKS.md`: the checks that need a real VPN provider or a real desktop.

## License

GPL-2.0-only. See `LICENSE`. `NOTICE` has the one exception to it (the Apache-2 linking exception of
OpenVPN, which gtube needs for a library that draws its windows), and names what Tube is built
from.

Tube connects to OpenVPN servers with [gopenvpn-conn](https://github.com/rm4n0s/gopenvpn-conn).
It is not OpenVPN's own program and is not affiliated with OpenVPN Inc; OpenVPN is a trademark
of OpenVPN Inc.
