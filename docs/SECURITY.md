# Tube: security

Tube exists so that one application's traffic goes through a VPN and nowhere else. Tube also
keeps profiles that hold private keys. This file says what Tube promises, how it keeps each
promise, what it does not promise, and how to report a problem.

## What Tube promises

**The application's packets leave only through the VPN.** The application runs in a private
network namespace. That namespace has two interfaces: its own loopback, and the device `tube0`,
whose packets Tube moves to and from the VPN connection. It has no other interface and no route
but into the tunnel. A test lists the interfaces and routes inside, and another sees every packet
of the application on `tube0`.

**No network without the VPN.** The device `tube0` exists only while Tube holds it. Tube's pump
is the only thing that moves its packets. When the VPN fails, Tube never falls back to the
machine's network, and never starts the application outside the namespace. Before the VPN is
connected, after it ended, after you disconnected, and while another profile replaces it, the
application has no network at all. Tests show that a connection from inside fails before the
pump runs, after the tunnel ended, after a disconnect, during a switch that fails, and after Tube
was killed.

**The names go to the VPN's DNS.** Inside the namespace, `/etc/resolv.conf` names the DNS servers
of the VPN (or the ones that you set for the profile). The folders through which the C library
reaches the machine's own resolver (`systemd-resolved`, `nscd`, `avahi`) are covered with empty
ones. A test resolves a name inside and sees the query on `tube0`, to the configured server. With
no DNS server, the lookup fails.

**The application cannot change the network of its namespace.** It runs as you, in a nested user
namespace, with no capability over the namespace's network. It cannot add a route, an address or
a device. A test tries from inside, and is refused.

**No root.** Tube never uses `sudo`, a setuid helper or a capability on its binary. It changes
nothing of the machine: no device, address, route, firewall rule or DNS setting outside its
private namespace.

**Keys and passwords stay private.** Profiles and every file that holds a key are written with
mode 0600, in folders of mode 0700. A password is never written to a log, an error, or the
screen (the login page draws stars). It is kept in memory, and, **when you let Tube remember it,
in a file of mode 0600 in the profile's folder, not encrypted**: it is as private as the
profile's private key beside it, and who can read your files can read both. Turn "remember the
password" off on the login page, or forget it on the profile's page, to have none on disk. Tests check the modes, and check that a known secret
appears in no log line and no error.

**One way of giving a password is not private: `--password`.** An option is part of Tube's
command line, and while Tube runs, the other users of the machine can read it in the list of
processes (`ps`); a shell may also keep it in its history. Tube itself puts it in no log and no
error. On a machine that others use, give the password in a file of mode 0600 (`--auth-file`),
or let Tube ask on the terminal and save it: neither is on a command line.

**Hostile text cannot reach your terminal.** Everything that comes from a profile or a VPN server
(names, servers, pushed options, messages) is made safe before it is stored, logged or drawn:
control characters and escape sequences are replaced. What the application prints is read from a
pseudo-terminal and turned into plain lines. Tests put escape sequences into names, servers,
pushed options and the application's output, and find no control character on the screen.

**A profile runs nothing.** A profile is only parsed. Tube never runs a program that a profile
names (`up`, `down`, `script-security`, ...), and never reads a file that a profile names outside
the folder that it was added from. A test adds a profile with `up` and sees that nothing ran.

**A switch or a disconnect opens no other way.** A switch and a disconnect replace or remove the
VPN connection behind the same device; the namespace does not change.

The promises above are those of Linux. On macOS Tube keeps them as the next section says, and
some are weaker.

## On macOS

macOS has no namespaces, and an ordinary user cannot make a network device there. So on macOS
Tube has a **helper** that runs as root, which an administrator installs once with
`sudo tube --install-helper` (`docs/GUIDE.md`, "On macOS"). The application runs among the other
programs of the machine, with a group of its own (`_tube1` to `_tube8`, one for each run), and
the firewall of macOS (pf) picks its packets out by that group.

| Promise | How macOS keeps it | Tested by |
|---|---|---|
| The packets leave only through the VPN | the rules of the run's slot send every TCP and UDP packet of its group into the run's utun device, which Tube feeds from the VPN, with the tunnel's address as the source; the last rule drops every other TCP and UDP packet of the group | root tests (`scripts/mac-root.sh`) see every packet of a program of the group in the device and none of a program outside; a test against a real OpenVPN server sees the application arrive at the server's machine only from the tunnel's address |
| No network without the VPN | before the VPN is connected and after the run, the slot's rules drop all of the group's TCP and UDP; between a loss and a reconnect the device's packets are dropped; when Tube ends or is killed the helper drops the group's network and stops its processes | root tests before the pump runs, after the tunnel ended, and after Tube was killed |
| The names go to the VPN's DNS | for programs that use Tube's proxy, tube-socks, which looks names up at the VPN's DNS through the tunnel: Firefox and Thunderbird on Tube's profile, and the programs that read `ALL_PROXY` | a root test resolves a name through tube-socks and sees the query in the device; the test against the real server reaches a name that only the VPN's DNS server knows |
| The application cannot change its network | it is a process of yours: the device and the rules are root's. All its group ids are the slot's, so it cannot take another group | a root test: a program of the group tries another group and is refused |
| Every start is in the VPN | before it starts the application, Tube sends a probe from the group and starts it only when the probe arrived in the device | root tests with the slot's rules removed, before and during a run: the application is not started, or is killed |
| No root but the helper | Tube never runs `sudo` and never asks for the password. The helper runs only `pfctl`, `ifconfig`, `dscl` and `launchctl`, by their paths, never a shell; it writes its rules from checked values only, and serves a slot only to the user who opened it | tests of the helper's messages with another user, another group and an old token |

Where macOS is weaker:

- **Programs that leave their network work to a process that macOS starts** are outside the VPN:
  Safari and the other programs built on Apple's WebKit, Mail, `open`, background downloads, and
  every XPC service. Such a process is not a child of the application and does not have its
  group.
- **ICMP** of the application is not in the VPN, because pf cannot pick it out by the group.
  Tube refuses to start `ping`, `ping6`, `traceroute`, `traceroute6` and `mtr` there.
- **The names** of a program that does not use the proxy are looked up by macOS outside the VPN.
  Tube says so when it starts such a program.
- **127.0.0.1**: the application reaches only tube-socks there.
- **Up to a second**, between an administrator turning pf off (or removing the rules) and the
  helper killing the application, in which the application may reach the machine's network.
- **A program that puts its own rules into pf** ahead of Tube's can take the application out of
  the VPN while it runs; the probe sees it at the next start.
- **The helper runs as root.** A fault in it is a fault of root. It is the same `tube` binary,
  copied when it was installed, and does only what is listed above.
- **The release's macOS files are not signed by Apple.** Take the quarantine mark away only from
  an archive whose checksum matches the release's `SHA256SUMS`, or build Tube yourself.

## gtube

gtube runs the application through the same code as `tube`: the same profiles, the same
connection, the same namespace. Every promise above holds for it; only the user interface is
another, and a test runs `gtube ping` against a real OpenVPN server, in a window, to show it.
What gtube adds are the entries that it puts in the menu of the desktop, and what it reads from
the desktop to make them.

**An entry holds no secret, and runs only gtube.** What gtube installs for an application is a
shell script of four lines (`exec '<gtube>' -- '<application>' "$@"`), a desktop entry whose
`Exec` is that script, an icon, and a record of them. None of them names a profile or holds a
key or a password: the VPN is selected in gtube's window each time the entry is started. Every
word of the script is in POSIX single quotes, and every value of the desktop entry is escaped by
the rules of the Desktop Entry Specification; a value that cannot be written safely is an error,
never dropped or cut. Tests write names and arguments with spaces, quotes, `$`, backticks, `%`,
new lines and letters that are not ASCII into every place they can be, run the script with the
real `/bin/sh`, and see the words arrive as they were.

**gtube writes over nothing that it did not make.** Each file that gtube installs begins with a
line that names its launcher. Before an install writes anything it looks at every file that it
would write: one that is missing is written, one that has that line is gtube's and is written
over, and anything else stops the install, which names the file and writes nothing. A remove
deletes only files that still have the line, whatever the record says: a record is a file that
anyone could have changed, so a record that names your own file, a folder or the file of another
launcher deletes nothing. Tests show each of these. gtube writes only into Tube's folders and
into your own folders of the desktop (`~/.local/bin`, `~/.local/share/applications`,
`~/.local/share/icons`), never under `/usr` or `/etc`, and it runs neither `sudo` nor
`update-desktop-database`.

**The files of the desktop are hostile text.** The desktop entries and the icons of the machine
are written by whoever packaged an application. gtube reads at most 1 MiB of a desktop entry,
5,000 entries and 20,000 programs; every name that it shows or logs passed the same function as
the text of a profile, so no escape sequence of an entry reaches the window or the log. It never
runs what an entry names: it only reads the files, and an application runs when you start its
entry, inside the namespace. Tests put escape sequences and characters that change the direction
of text into names, and find none in what is shown and installed.

**An icon keeps no script.** The icon of an entry is the application's icon, written again as
SVG text with Tube's logo over it. Of an SVG icon only what draws is kept: no `<script>`, no
`<foreignObject>`, no animation, no `on…` attribute, and no reference that leaves the file (a
`data:` image and a `#` reference stay); a `<style>` is dropped unless it is the color-scheme
form of KDE's icons; an icon with an internal DTD, larger than 4 MiB or nested deeper than 128
is not used, and the entry gets a letter instead. What gtube's own window draws passed the same
cleaning. Tests feed icons with scripts, event attributes and outside references, and find none
of them in the icon that is installed or drawn.

What gtube does not promise, besides what Tube does not:

- **The application's own entry stays in the menu**, beside `Firefox (Tube)`. Starting that one
  runs the application outside the VPN, as before.
- **The panel does not tell the two apart.** The window of the application is the application's
  own, with or without Tube, and the desktop shows it under the application's own icon: the
  entry with Tube's logo claims no window. That an application runs through Tube is shown by
  Tube's window and by its icon in the tray, not by the icon of the application's window.
- **An entry runs the gtube that made it.** When gtube is moved or removed, its entries stop
  working until they are updated (`made by another gtube` in the window) or removed.
- **An entry of a Flatpak application** runs `gtube flatpak run <options> <application>`, with
  the words of the application's own entry, each quoted. An entry whose `flatpak run` gtube
  cannot read, and every Snap application, gets no entry.

## What Tube does not promise

- **Hiding from the VPN provider.** The provider sees the application's traffic, as with any VPN.
- **Programs that hand their work to a process outside the namespace.** A second `firefox`, a
  terminal emulator's client, or a program that asks a daemon of the machine (over D-Bus or a
  Unix socket) to do network work for it: that work is done outside the VPN. `docs/GUIDE.md`
  ("Firefox and other programs that are already open") says what Tube does for Firefox: it runs
  on a Firefox profile of Tube's own, so that it is never handed to a Firefox that is open. A
  Firefox profile that you name yourself (`tube firefox -P work`) is not protected that way.
- **The rest of the machine.** Every other program keeps using the machine's own network.
- **Services on the machine's own `127.0.0.1`.** The application cannot reach them, and nothing
  of them is protected or exposed by Tube.
- **Gaining rights inside.** `sudo` and setuid programs do not gain rights inside the namespace.
- **IPv6 without an IPv6 address from the VPN.** The application then has IPv4 only; IPv6 has no
  route, and does not leak.
- **What gopenvpn-conn does not support:** compression, proxies, static keys, encrypted private
  keys, challenge/response logins.
- **Flatpak applications** beyond what the tests show. A Flatpak application runs inside the
  namespace, with the VPN's network and Tube's `resolv.conf` (the tests run a Flatpak application
  of their own and check both, with Flatpak 1.18). Not promised: what the application asks a
  portal of the desktop to do (a link opened in the browser) is done outside the VPN; a Flatpak
  application that is already open outside Tube may take over a second start, except Firefox and
  Thunderbird, which get a profile of Tube's own; and a script that runs `flatpak`, before
  Flatpak was used once since the login, gives its application the machine's `resolv.conf`
  (its lookups still go nowhere but into the tunnel). To cover Flatpak's copy of the machine's
  `resolv.conf`, Tube makes one empty folder outside its own, `$XDG_RUNTIME_DIR/.flatpak-helper/monitor`,
  when it runs `flatpak` and the folder is not there yet.
- **Snap applications** do not run through Tube.

## Reporting a problem

Open an issue on GitHub: https://github.com/rm4n0s/tube/issues. Say what you ran, what you
expected, and what happened; the Tag of the error and the lines of `tube.log` around it help
(see `docs/GUIDE.md`, "The log"). The log has no keys or passwords, but it has the names and the
servers of your profiles: remove what you do not want to show.

For a problem that should not be public before it is fixed (a leak of traffic or of a secret),
write first to the repository's owner, at the address on their GitHub profile
(https://github.com/rm4n0s), and open the issue after the fix.
