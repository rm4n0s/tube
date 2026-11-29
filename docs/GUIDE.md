# Tube: the guide

Tube runs one application through a VPN, and only that application. This guide is for the people
who use it. `README.md` says what Tube is, and how to build and install it.

## What Tube needs

This section is about Linux. On macOS Tube needs its helper instead: see "On macOS".

Tube makes a private user, network and mount namespace for the application. It does that as an
ordinary user, so the kernel must allow it. Three settings decide it:

| Setting | Needed value | Where it exists |
|---|---|---|
| `user.max_user_namespaces` | above 0 | every kernel |
| `kernel.unprivileged_userns_clone` | `1` | Debian and its derivatives |
| `kernel.apparmor_restrict_unprivileged_userns` | `0`, or an AppArmor profile that allows Tube | Ubuntu 24.04 and later |

To see them:

```
sysctl user.max_user_namespaces
sysctl kernel.unprivileged_userns_clone
sysctl kernel.apparmor_restrict_unprivileged_userns
```

A setting that your kernel does not have makes `sysctl` say "cannot stat"; that setting then
does not matter. Changing a setting needs root (`sudo sysctl -w ...`). Tube itself never asks
for root, and never changes these settings.

Tube also needs `/dev/net/tun` that you may open. On the usual distributions it has mode 0666.

Tube checks both when it starts, before it shows anything. When the kernel refuses, Tube ends
with status 125 and says:

```
tube: This machine does not let an ordinary user make a user namespace, which Tube needs. See docs/GUIDE.md ("What Tube needs"). (SandboxUserNamespaceDenied)
```

## Adding a profile

Start Tube, with or without an application:

```
tube firefox
tube
```

The first page is the list of your profiles. Press `a` to add one (or click on `a add` on the
last line: see "The mouse").

The add page shows **a folder**: `../` (the folder above), its folders, and its `.ovpn` files.
The first time it is your home folder; afterwards it is the folder of the profile that you added
last, also after you started Tube again. Walk to the file:

- With the mouse: a double click opens a folder; a click on a folder of the path on the upper
  edge of the box goes back to it; the wheel scrolls. A click on the `.ovpn` file writes it in
  the **File** field. Then click on `[ Add ]`.
- With the keys: `↑` and `↓` move, `enter` opens a folder, `backspace` goes to the folder above.
  `enter` on the `.ovpn` file writes it in the File field and goes to the **Name** field; `enter`
  there adds the profile.

You can also type or paste the path: text that you type goes to the File field (`~` is your home
folder, and `tab` completes the name of a file or a folder there), and the list follows what you
type. In the Name field, type a name if you want another one than the file's name, which the
field shows. In the **DNS** field you can give the profile DNS servers of its own, up to 4 IP
addresses separated by spaces or commas (see "DNS servers of a profile"); leave it empty to use
the ones that the VPN sends, as most profiles do. `↑`, `↓` and `tab` go from one part of the
page to the next.

There is a way without the terminal UI too: `tube --profile ~/Downloads/work.ovpn firefox` adds
the file and runs the application at once (see "Using Tube in scripts, and for programs that
need the whole terminal").

The list shows only folders and files whose name ends in `.ovpn`, and no hidden ones. To see
every file (a profile that is called `client.conf`, a hidden folder), turn on `[ ] all files`
with a click, or with `space` when it has the focus.

Tube keeps a copy of the profile. It copies the `.ovpn` file and the files that it names, so the
profile keeps working when you move or delete the file that you added it from. The files that a
profile names (`ca`, `cert`, `key`, `tls-auth`, `tls-crypt`, ...) must be next to it, or below
its folder. A profile can also hold them inside itself (`<ca>...</ca>`).

Some profiles **run scripts**: they have options such as `up` or `down`. These name a program
that the official client runs when it connects, usually to change the DNS of the machine. Tube
never runs a program that a profile names, and it sets the DNS of the application itself. When
a profile runs scripts, Tube asks:

```
This profile runs scripts (up, down). Tube never runs them, and sets the DNS of the application itself. Add it without them?
```

Answer `y` to add it with those lines turned into comments (`# tube: disabled: ...`). The file
that you added it from is not changed.

The keys of the list:

| Key | What it does |
|---|---|
| `↑` `↓` `k` `j`, `home` `end`, `pgup` `pgdn` | move |
| `enter` | with an application: connect and run it. Without one: open the profile's page |
| `a` | add a profile |
| `e` | open the profile's page |
| `d` | delete the profile, after a question |
| `?` | the keys of every page |
| `q`, `ctrl+c` | quit |
| a click, a double click | select the profile; a double click is `enter` |

The profile's page (`e`) shows everything about the profile: its servers, whether it asks for a
password, the remembered user name, the DNS servers, the files, and the options that Tube
ignores. Its keys:

| Key | What it does |
|---|---|
| `r` | rename |
| `u` | the user name to remember |
| `p` | forget the remembered password (only when one is remembered) |
| `n` | the DNS servers (see "DNS servers of a profile") |
| `t` | edit the text of the profile in your editor (`$VISUAL`, else `$EDITOR`, else `nano` or `vi`) |
| `d` | delete |
| `enter` | with an application: connect and run it |
| `esc` | back to the list |

After `t`, Tube checks the text that you saved the way it checks a new profile. When the text is
not valid, the profile stays as it was, and the message says why.

## The mouse

Everything in Tube can be done with the keys, and with the mouse:

- A **click** selects a row of a list, shows a tab, presses a button such as `[ Add ]` or
  `[y] Delete`, puts the cursor in a field, and changes a mark such as `[x] remember the user
  name`. A click on a key of the last line (`a add`, `? keys`, `esc back`) presses that key.
- A **double click** on a row is `enter` on it: it runs (or opens) a profile, uses a profile on
  the Network tab, and opens a folder on the add page. One click never connects or runs
  anything.
- The **wheel** scrolls a list, and the Output tab.
- A click of the **right button** in a text field opens a menu with `Paste`, when the clipboard
  has text (see "A password").

**To copy text**, drag over it: press the left button where the text begins, move to where it
ends, and let go. The text is shown reversed while you hold the button, and is in the clipboard
when you let go; the message line says `Copied 21 characters.` You can copy anything that Tube
shows, over one line or several: an address on the Status tab, lines of the Output tab, an
error. A password is copied as the stars that you see, never as the password. For more lines of
the output than the screen shows, scroll and copy again.

Tube gives the text to `wl-copy` (the package `wl-clipboard`) on Wayland, or to `xclip` or `xsel`
on X11; without one of them it asks your terminal, and not every terminal copies when asked. You
can always hold `shift` while you drag: your terminal then selects by itself, as it does in other
full-screen programs, and you copy with its own key (often `ctrl+shift+c`).

Tube has colors for a dark and for a light terminal, and asks your terminal which one it is. It
follows `NO_COLOR`: without colors, the selected row is drawn reversed.

## Running an application

```
tube firefox
```

Select a profile and press `enter`. A profile that asks for a password shows the login page
first (see "A password"). Tube connects, starts the application, and shows the run screen.

The first line says what runs, through which profile, the state of the VPN, and the traffic of
the last second, down (`↓`) and up (`↑`). The second line has the tabs. `tab` goes to the next
tab and `shift+tab` to the one before; a click on a tab shows it.

- **Status**: the application and whether it runs; the VPN and its state; the address, the DNS
  servers and the MTU of the tunnel; the bytes and packets each way, and the rates; the dropped
  packets; and Tube's events, such as "connected again", with their time.
- **Output**: what the application prints, as plain lines. It follows the end; `pgup`, `pgdn`
  and the wheel scroll, `home` goes to the oldest line that is kept, and `end` follows again. **Every other key
  goes to the application**, as if you typed it on its terminal: text, `enter`, `backspace`,
  `ctrl+c`, `ctrl+d`, `ctrl+u`, `esc`, and pasted text. So `ctrl+c` on this tab stops `ping`,
  and you can answer a program that asks a question.
- **Network**: your profiles, with `*` and `in use` on the one that the application uses, and a
  line that says what the application has now. Press `enter` on another profile, or double-click
  it, to **switch** to it. Tube connects the new profile first; the application keeps the old one until the new one is
  connected. When the new one fails, nothing changes. `esc` cancels a switch that is still
  connecting. Press `x` to **disconnect**: the application keeps running, without network, until
  you choose a profile with `enter`.

To **quit**, press `q` (or `ctrl+c`) on the Status or the Network tab. While the application runs,
Tube asks:

```
firefox is still running. Stop it and quit?
```

On `y`, Tube sends the application SIGTERM, and SIGKILL five seconds later when it still runs,
and quits when it has ended. A second `ctrl+c` quits at once.

**When the application ends, Tube ends too.** Close the window of Firefox, or let `ping -c 3`
finish, and the terminal UI closes by itself; you do not have to press a key. Your terminal then
shows the last 20 lines that the application printed, and how it ended:

```
3 packets transmitted, 3 received, 0% packet loss, time 2003ms
rtt min/avg/max/mdev = 11.9/12.4/12.9/0.4 ms
tube: ping ended (status 0)
```

Tube exits with the application's exit status.

## Firefox and other programs that are already open

Some programs do not do the work themselves when one of them already runs. They ask the one
that runs to do it. A second `firefox` asks the first one to open a window. A terminal emulator
asks its server. The process that does the work is outside Tube's namespace, so **its traffic is
not in the VPN**.

**For Firefox (and Thunderbird), Tube takes care of it.** `tube firefox` always starts a Firefox
of its own, on a Firefox profile that Tube keeps for it, so it is a separate process inside the
VPN, also while your normal Firefox is open. Tube says so in a line of the Status tab:

```
firefox runs on a profile of its own, which Tube keeps: it is apart from a firefox that is already open
```

What this means for you:

- Tube's Firefox has its own history, logins, bookmarks and settings. The ones of your normal
  Firefox are not in it, and what you do in it stays apart from your normal Firefox. It is kept
  between runs, in Tube's state folder (`firefox-profile`, see "Where Tube keeps its files").
- Your normal Firefox, open beside it, keeps using the machine's own network.
- To use a Firefox profile of your choice, name it: `tube firefox -P work`. Tube then adds
  nothing. But when a Firefox is already open **on that same profile**, Firefox opens the window
  there, outside the VPN, and Tube cannot stop it: close that Firefox first.

Tube cannot know this for every other program. When you are not sure, quit the program
everywhere before you start it with Tube.

## Flatpak applications

A Flatpak application runs through Tube as it runs without it, with `flatpak run`:

```
tube flatpak run org.mozilla.firefox
gtube flatpak run org.gnome.Calculator
```

`flatpak list --app` shows the IDs of the applications that you have. In gtube's window the
Flatpak applications of the menu are in the list as the others are, with `Flatpak: <ID>` under
their name ("Putting an application in the menu").

Flatpak puts the application in a sandbox of its own, and Tube's namespace is around that
sandbox: the application has the VPN and no other network, and it asks the VPN's DNS servers
for names. Tube does three things for it:

- It gives the sandbox Tube's `resolv.conf`. Flatpak would give it a copy of the machine's own,
  which a service of your session keeps in `$XDG_RUNTIME_DIR/.flatpak-helper`. Inside the
  namespace Tube covers that folder. When the folder is not there yet (you did not use Flatpak
  since you logged in), Tube makes it, empty, as Flatpak itself would a moment later.
- It adds `--die-with-parent` to `flatpak run`, so that the application ends when Tube stops it.
- Firefox and Thunderbird of Flatpak (`org.mozilla.firefox`, `org.mozilla.Thunderbird`) get a
  profile of Tube's own, as the ones of the machine do ("Firefox and other programs that are
  already open"), in `flatpak-firefox-profile` and `flatpak-thunderbird-profile` of Tube's state
  folder. Tube lets the sandbox see that folder (`--filesystem`). Name a profile yourself
  (`tube flatpak run org.mozilla.firefox -P work`) and Tube adds none.

What to know:

- **Another Flatpak application that is already open** may take over the second start, as any
  program may: the window then is the first one's, outside the VPN. Quit the application
  everywhere before you start it with Tube.
- **What the application asks the desktop to do** is done outside the VPN: a link that it opens
  "in the browser" opens in your normal browser.
- **A script that runs `flatpak`** is not `flatpak` to Tube. Its application gets Tube's
  `resolv.conf` only when you used Flatpak once since you logged in; before that it finds no
  names. Run `flatpak run` itself through Tube.
- **A newer Flatpak** may have options of `flatpak run` that Tube does not know. The application
  still runs in the VPN; Firefox and Thunderbird get no profile of their own then, and gtube
  makes no menu entry for such an entry.
- **Snap applications** do not run through Tube: Snap needs rights that nothing gains inside
  the namespace.

## DNS servers of a profile

The application looks names up at the DNS servers of the VPN, through the tunnel. The machine's
own resolver is not visible to it. Some VPN servers send no DNS server. Tube then warns:

```
the VPN gave no DNS server: names will not be found; set DNS servers for the profile
```

Give the profile DNS servers of its own: up to 4 IP addresses, separated by spaces or commas
(for example `10.0.0.53, 1.1.1.1`). These are then used in place of the VPN's, and they are
reached through the tunnel like everything else. An empty field means "the ones that the VPN
sends". There are three places for it:

- the **DNS** field of the add page, when you add the profile;
- the profile's page afterwards: press `n`;
- `--dns` on the command line, with `--profile`: for that run only, or with `--save` for the
  profile (see "Using Tube in scripts, and for programs that need the whole terminal").

## A password

A profile that asks for a user name and a password opens the login page before it connects. The
user name is filled in when it was remembered, and "remember the user name" is on by default
(`space` turns it). The password is drawn as stars, one `*` for each character, never as the
characters.

**The password is remembered too**, when "remember the password" is on (it is, by default) and
the login worked. The next time, Tube connects that profile at once, without the login page,
also with `tube --profile <name>`. Tube keeps the password in a file that only you can read
(mode 600), in the folder of the profile, the way it keeps the profile's private key: it is not
encrypted, and who can read your files can read it. To have Tube ask each time, turn the mark
off before you connect. To forget a remembered password, open the profile's page (`e`) and
press `p`: its line says `Password  remembered`, or `asked each time`. When the server refuses a
remembered password (you changed it at your provider), the login page opens again for the new
one.

You do not have to type them. Copy the user name (or the password) where your provider shows
it, **click the right button of the mouse in the field**, and click `Paste` in the menu that
opens (or press `enter`). Do the same for the other field. The menu opens only when the
clipboard has text, and it never shows that text. Tube reads the clipboard with `wl-paste` (the
package `wl-clipboard`) on Wayland, or with `xclip` or `xsel` on X11; without one of them it
asks your terminal, and many terminals do not answer: the message line then says so, and you
paste with your terminal's own key (often `ctrl+shift+v`), which always works. Every other text
field has the same menu.

A provider's page often shows the two as `Username: ...` and `Password: ...`. Give only what is
after the label: with the label, the server refuses the login. The same holds for the file of
`--auth-file`: the user name alone on the first line, the password alone on the second.

With `--profile`, Tube asks on the terminal: the user name when none is remembered, then the
password, without echo, and then whether to save them (see the next section). For scripts, give
a file with the user name on the first line and the password on the second:

```
tube --profile work --auth-file ~/.config/work-vpn.auth curl https://example.com
```

The file must be readable by you only (`chmod 600`); Tube refuses it otherwise. `--username`
and `--password` give them as options; read what the next section says about `--password`
first.

## Using Tube in scripts, and for programs that need the whole terminal

`--profile <name>` (`-p`) connects that profile and runs the application without the terminal
UI. The application gets your terminal, so full-screen programs work:

```
tube -p work ssh host
tube -p work htop
```

The name is the profile's exact name, or the only one that has it when the case is ignored.
While the application runs, Tube writes its own lines on standard error, each starting with
`tube: `. `--quiet` (`-q`) leaves them out.

**A profile file in place of a name.** `--profile` also takes the path of an `.ovpn` file, and
you may leave the `.ovpn` out:

```
tube -p ~/Downloads/work.ovpn curl https://example.com
tube -p ~/Downloads/work curl https://example.com
```

The first time, Tube adds the file as the profile `work` (it says `tube: added the profile
"work"`) and runs the application. Every time after, the same command uses that profile; so
does `tube -p work ...`, from any folder. Tube looks for a profile with that name first, and
for a file only when there is none. A file that runs scripts is added without them after you
answered `y` on the terminal.

**What is missing is asked for.** When the profile needs a user name and a password and has
none remembered, and when a profile that was just added has no DNS servers, Tube asks on the
terminal, one question after the other, and then whether to keep the answers:

```
$ tube -p ~/Downloads/work.ovpn curl https://example.com
tube: added the profile "work"
User name: ada
Password:
DNS servers (empty: the ones of the VPN): 10.0.0.53
Save the user name, the password and the DNS servers with the profile? [Y/n]
```

`enter` alone answers the DNS question with "the ones of the VPN", and the last question with
yes. After a yes the next run asks nothing. After a no the profile stays as it was: the answers
were for this run. The DNS servers are asked for only together with another question or for a
profile that was just added, so a profile that needs no answer runs without one.

**Without questions.** Give the same as options, for a script or for one command line:

| Option | What it gives |
|---|---|
| `--username <name>` | the user name |
| `--password <password>` | the password |
| `--auth-file <path>` | both, from a file that only you can read (see "A password") |
| `--dns <addresses>` | the DNS servers of the application for this run, in place of the profile's: `--dns 10.0.0.53,1.1.1.1`. `--dns ""` is the ones that the VPN sends |
| `--save` | keep the user name, the password and the DNS servers of this run with the profile, without the question |

```
tube -p ~/Downloads/work.ovpn --username ada --password 'the password' --dns 10.0.0.53 --save true
tube -p work curl https://example.com
```

The first line adds the profile and saves everything (`true` is a program that does nothing);
the second, and every run after it, needs no option and asks nothing. Without `--save`, options
change nothing of the profile. A user name and a password are saved only when the server
accepted them. Where there is no terminal (a `cron` job, a service), Tube cannot ask: it ends
with an error that names these options when a user name or a password is missing, and it uses
the DNS servers of the VPN without asking.

**`--password` can be seen by others.** An option is part of the command line, and the other
users of your machine can read the command lines of running programs (`ps`); your shell may
also write it to its history. On a machine that you share, use `--auth-file`, or let Tube ask
once and save the answer.

The exit status is the application's. Besides that:

| Status | Meaning |
|---|---|
| 2 | a mistake in the arguments |
| 125 | Tube itself failed; the message says why |
| 126 | the application cannot be executed |
| 127 | the application was not found |
| 130 | the terminal UI was quit before a profile was selected |
| 128 + n | the application was ended by signal n (143 for SIGTERM) |

`tube --version` prints the version, and `tube --help` the options.

## When the VPN drops

When the VPN connection ends by itself, the application keeps running **with no network**. Tube
never lets it use the machine's network in between. Tube connects the same profile again, after
1, 2, 4, 8 and 15 seconds, and then every 30 seconds. Its events (on the Status tab, or on
standard error with `--profile`) say:

```
tube: the VPN connection ended (the server did not answer); the application has no network; connecting again…
tube: connected again
```

When the server refuses the user name or the password on such a try, Tube stops trying:

```
tube: the VPN server refused the user name or the password; the application stays without network
```

Then choose the profile again on the Network tab. After you disconnected with `x`, Tube does not
connect again by itself.

## On macOS

Tube runs on macOS too, on Apple silicon and on Intel. It works as on Linux, with the
differences of this section.

### Installing the helper

An ordinary user cannot make a network device on macOS, and macOS has no namespaces. So Tube has
a **helper**, a copy of `tube` that runs as root, started by macOS (launchd). It makes the
device of each run and the firewall rules (pf) that send the application's packets into it. An
administrator installs it once:

```
sudo tube --install-helper
```

It says what it does, line by line:

1. It checks that `/etc/pf.conf` has the line `anchor "com.apple/*"`, which every macOS has.
   Tube never changes `/etc/pf.conf`; without that line it refuses, and says why.
2. It copies `tube` to `/Library/PrivilegedHelperTools/io.github.rm4n0s.tube/`. The helper runs
   that copy, so a later change of your own `tube` does not change what runs as root.
3. It makes 8 groups, `_tube1` to `_tube8`, and for each a launcher next to the copy (a setgid
   copy of `tube` that only starts an application with that group).
4. It writes its settings to `/Library/Application Support/io.github.rm4n0s.tube/helper.json`
   and `/Library/LaunchDaemons/io.github.rm4n0s.tube.helper.plist`, and starts it.

Its log is `/Library/Logs/io.github.rm4n0s.tube/helper.log`.

**After each new version of Tube, install the helper again** with the same command. A Tube of
another version than its helper does not start, and says:

```
tube: The helper is version 0.9.0; this Tube is 0.10.0. Install it again with: sudo tube --install-helper
```

Without the helper Tube says:

```
tube: Tube needs its helper on macOS. Install it once with: sudo tube --install-helper
```

`tube --helper-status` (no `sudo`) says whether the helper answers, its version, and which runs
use it. Tube itself never runs `sudo` and never asks for your Mac's password.

### What the helper does, and what it does not

For each run the helper takes a free slot (there are 8, so at most 8 applications run through
Tube at once on the machine), makes a utun device, and loads the rules of that slot into pf.
The rules send every TCP and UDP packet of the slot's group into the device, from which Tube
sends it through the VPN, and drop every other TCP and UDP packet of the group. The application
is started with that group, and only it and its children have it. Before the VPN is connected,
while it reconnects and after it ended, the rules drop all of the group's TCP and UDP. Before it
starts the application, Tube checks that the rules work: a probe of the group must arrive in the
device. When it does not, the application is not started:

```
tube: the application was not started: the rules of pf that send it into the VPN are not working (another pf.conf without Tube's anchor?)
```

Every second the helper checks that pf is on and that the slot still has its rules. When someone
turns pf off or removes them, the helper kills the application at once and Tube says:

```
tube: the rules of pf that keep the application in the VPN stopped working, and the helper killed it
```

When Tube ends or is killed, the helper stops the application (SIGTERM, then SIGKILL five
seconds later) and frees the slot. The helper changes nothing else of the machine's network: no
route, no address, no DNS setting.

### Removing the helper

```
sudo tube --uninstall-helper
```

It stops the helper, which first ends every run, removes its rules from pf, and removes the
copy, the launchers, the groups and the files of "Installing the helper".

### Firefox, and the names

On macOS a program looks names up through a service of the system that runs outside the
application's group, so pf cannot send those queries into the VPN. Tube therefore starts a small
proxy, **tube-socks**, inside the run's group: a SOCKS5 proxy on `127.0.0.1` that looks names up
at the DNS servers of the VPN, through the tunnel. Only the application's group can reach it.

- **Firefox and Thunderbird**, on the profile that Tube keeps for them (see "Firefox and other
  programs that are already open"), are set to use it: Tube writes a `user.js` into that profile
  before each start, which turns on the proxy for everything, with the names, and turns off
  Firefox's own DNS over HTTPS and HTTP/3. Their names go to the VPN's DNS.
- **Every application** gets `ALL_PROXY=socks5h://127.0.0.1:<port>`: `curl` and other programs
  that read it use the proxy, and their names go to the VPN's DNS too.
- A program that ignores the proxy still sends all of its TCP and UDP through the VPN, but
  macOS looks its names up outside the VPN. Tube says so when it starts such a program:

```
tube: on macOS the names of programs that do not use the proxy are looked up outside the VPN (§19.9)
```

With `tube firefox -P <profile>` Firefox runs on your profile, and Tube does not change it: set
the proxy there yourself (Settings, Network Settings, "Manual proxy configuration", SOCKS host
`127.0.0.1` and the port of `ALL_PROXY`, SOCKS v5, "Proxy DNS when using SOCKS v5"), or use
Tube's profile.

### The limits on macOS

- **Programs that leave their network to a process that macOS starts are not in the VPN.** Such
  a process is not a child of the application and does not have its group. That is Safari and
  the other programs built on Apple's WebKit, Mail, `open`, background downloads, and every XPC
  service. Firefox, Thunderbird, Chrome and the programs of the command line start their helpers
  themselves: they are inside.
- **ICMP is not in the VPN.** pf cannot pick it out by the group, so Tube does not start
  `ping`, `ping6`, `traceroute`, `traceroute6` or `mtr`:

```
tube: on macOS Tube cannot send the ICMP of ping through the VPN, so it does not start it (ping, ping6, traceroute, traceroute6 and mtr)
```

  Use `curl` or `nc` to see whether a server answers.
- **The names** of a program that does not use the proxy are looked up outside the VPN (above).
- **127.0.0.1**: the application reaches only tube-socks there, not a server that it started
  itself on `127.0.0.1`.
- **A second, at most**, between an administrator turning pf off and the application being
  killed, in which it may reach the machine's network.
- **A program that puts its own rules into pf** ahead of Tube's can take the application out of
  the VPN while it runs; the probe sees it at the next start.
- The application reaches the VPN only while the Mac itself has a network: the Mac chooses where
  a packet goes before pf sends it into the device. Without an IPv6 route of the Mac there is no
  IPv6 through the VPN either.
- At most **8 runs at once**. When all are in use:

```
tube: every slot of Tube's helper is in use: at most 8 applications run through Tube at once
```

- When the helper ends during a run, Tube ends too:

```
tube: Tube's helper ended, and with it the application's run
```

### The quarantine mark

The macOS archives of a release are not signed by Apple. macOS marks what a browser downloads,
and then refuses to start `tube` ("cannot be opened because the developer cannot be verified").
Take the mark away from the unpacked program, before you install the helper:

```
xattr -d com.apple.quarantine tube
```

Or build Tube yourself, which needs no mark: `go install github.com/rm4n0s/tube/cmd/tube@latest`.

## gtube: Tube with windows

`gtube` is a second program of Tube, for Linux: the same VPN, the same profiles and the same
namespace as `tube`, with windows in place of the terminal UI. It does two things.

```
gtube firefox        select a VPN in a window, and run Firefox through it
gtube                put applications in the menu of the desktop, and keep the profiles
```

`gtube firefox` is `tube firefox` with a window: the profiles, `Add`, `Details` and `Delete`,
the login page, and, while Firefox runs, the tabs Status, Output and Network. `gtube` alone opens
the window with the tabs **Apps**, **In the menu** and **Profiles**. Both use the profiles that
`tube` uses. The text of a profile is not edited in gtube: `tube` does that (`t` on a profile's
page).

gtube needs what Tube needs on Linux ("What Tube needs"), and a desktop: Wayland or X11. It has
no `--profile`; a run without a window is `tube --profile`.

### Putting an application in the menu

Run `gtube`. Under **Apps** it lists the applications of the desktop's menu, and after them the
programs of your `PATH`. The search field finds an application by its name, by the name of its
program and by its keywords; `Menu applications` and `Programs` show one of the two kinds, and
`Show hidden applications` adds the entries that the menu itself does not show. `Refresh` looks
again, after you installed something.

Click an application. The right side shows what its entry will be:

- the icon: the application's own, with Tube's logo over its lower right corner. An application
  without an icon that gtube can use gets a letter, and the window says why;
- **Name in the menu**: `Firefox (Tube)`, so that you can tell it from Firefox itself;
- **Launcher name**: `tube-firefox`, the name of the files. Small letters, digits and hyphens;
- **In the application menu** and **In the bin folder (~/.local/bin)**: where it is put. With
  the second one, `tube-firefox` is also a command of your terminal, when `~/.local/bin` is in
  your `PATH`; the window says when it is not.

Press `Install`. A green line says `Installed tube-firefox: look for "Firefox (Tube)" in the
menu.`, and the row of the application says `in the menu`. The desktops notice the new entry and
its icon by themselves (gtube tells them that `~/.local/share/icons/hicolor` changed); some need a
moment.

An application can have several entries: change the launcher name (`tube-firefox-work`) and the
name in the menu, and press `Install` again. With the launcher name of an entry that the
application already has, the buttons are `Update`, `Open` and `Remove`: `Update` writes the entry
again, with another name in the menu or after the application's icon changed; `Open` starts the
application through Tube now, as the entry in the menu does ("Starting it and selecting the
VPN"), and gtube's window stays.

A Flatpak application gets an entry as any other ("Flatpak applications"): the list shows
`Flatpak: <ID>` under its name, and its launcher is called `tube-` and the last part of that ID
(`tube-firefox` for `org.mozilla.firefox`). A file or an address that such an entry is started
with is given to the application as it is, not through Flatpak's portal of documents: the
application opens a file only when Flatpak lets it read the folder. Snap applications get no
entry (they are listed with `not supported`). An
application that asks for a terminal of its own (`htop`, `vim`) can get one, but gtube shows its
output as plain lines: a program that draws the whole screen does not work in it.

### Starting it and selecting the VPN

Start `Firefox (Tube)` from the menu (or press `Open` beside `Update` in gtube's window). A window of Tube opens (`Tube: firefox`) with your
profiles, the one that you used last already selected. A double click on a profile, `Enter`, or
`Connect and run firefox` connects it; a profile that asks for a password shows the login page
first. When the VPN is connected, Firefox starts, with all of its network in that VPN, and the
window shows the run. When the connect fails, the window says why in a red line, and Firefox is
not started.

The first time, there is no profile yet: press `Add`, choose the `.ovpn` file of your provider
with `Browse…`, and press `Add`.

What the menu passes to the application is passed on: a file or an address that you open with
`Firefox (Tube)` is opened by that Firefox.

### The window while it runs, and the tray

The window has the three tabs of the terminal UI: **Status** (the connection, its traffic, and
what happened), **Output** (what the application prints, with a field to type for it) and
**Network** (use another profile, or `Disconnect`, which takes the network away).

**Closing the window does not stop the application.** The window goes to the tray: the icon of
the application's launcher (its icon with Tube's logo on it) is there while the application
runs, or Tube's logo when it has no launcher in the menu; its tooltip says what runs through which VPN and in which
state, and a click on it shows the window again. Its menu has `Show Tube`, `Disconnect` and
`Stop firefox and quit`. On a desktop that shows no tray icons (GNOME without the AppIndicator
extension), the window is minimized instead, and says so the first time.

The window of the application itself is the application's own: the panel of the desktop shows it
under the application's usual icon, the same as when you start it without Tube. The entry with
Tube's logo is what you start it with; while it runs, Tube's window and the icon in the tray are
what say that it is in the VPN. (An entry that an earlier gtube made claimed the application's
windows, so the panel showed Tube's logo for the application without Tube too: press `Update`
on it once.)

While the window is away and the VPN drops, comes back, or refuses the login, a notification of
the desktop says so. Until the VPN is connected again the application has no network.

`Stop` on the window stops the application, after a question, and ends gtube. **When you close
the application, gtube ends by itself.**

### Removing it again

Run `gtube`, and open **In the menu**: it lists every entry that gtube made. Click one and press
`Remove`, then `Remove` in the question. The application itself stays. `application not found`
marks an entry whose application was uninstalled, and `made by another gtube` one that runs a
gtube at another place than this one (after gtube was moved or installed again): `Update` makes
it run this one.

gtube removes only the files that it made. A file that you changed since, so that it no longer
has gtube's first lines, stays, and the green line names it.

### What gtube writes and where

For an entry called `tube-firefox`:

| File | Where | What it is |
|---|---|---|
| The program | `~/.local/bin/tube-firefox` (`$XDG_BIN_HOME`), mode 0755; with `In the bin folder` off, `launchers/tube-firefox/launcher` in Tube's configuration folder | a shell script of four lines that runs `gtube -- /usr/bin/firefox "$@"` |
| The menu entry | `~/.local/share/applications/tube-firefox.desktop` (`$XDG_DATA_HOME`), mode 0644; only with `In the application menu` on | a desktop entry whose `Exec` is the program above |
| The icon | `~/.local/share/icons/hicolor/scalable/apps/tube-firefox.svg`, mode 0644; with the menu entry | the application's icon with Tube's logo, as SVG text |
| The record | `launchers/tube-firefox/record.json` in Tube's configuration folder (modes 0700 and 0600) | what gtube remembers of the entry: its names, its application, its files |

None of these files holds a profile, a key or a password: an entry only says which application
to run through Tube, and the VPN is selected in the window each time. Each file begins with a
line that names the launcher (`# tube-launcher: tube-firefox`; in the icon, a comment). gtube
writes over a file only when it has that line, and removes only such files: when another file
is in the place of one of them, the install stops before anything is written, and names it.
gtube writes nowhere else: not under `/usr`, not into a menu of the system, and it never asks
for a password of the machine.

## What the errors mean

An error is shown as a sentence, followed by its Tag in parentheses, for example
`The VPN server did not answer. (ServerPollTimeout)`. The Tag helps when you report a problem;
the log (see "The log") has the whole error. The sentences, and what to do:

**The VPN**

- "The VPN server refused the user name or the password." Check them, and type the password
  again.
- "The VPN server did not answer." The server is down, or your network blocks it. Try another
  server of the provider, or the profile's TCP variant.
- "The certificate of the VPN server was not accepted." The profile does not match the server.
  Download the profile again from the provider.
- "The VPN server closed the connection." The server ended the session. Connect again.
- "The VPN server asks for something that Tube does not support." The server needs an option
  that gopenvpn-conn does not have. The log names it.
- "Cancelled." You cancelled the connect.

**Profiles**

- "This profile needs a user name and a password." Give them on the login page, or with
  `--auth-file`, or with `--username` and `--password`.
- "This profile runs scripts (<options>). Tube never runs them." and "This profile runs scripts.
  Tube never runs them." Add it in the terminal UI, or with `--profile <file>` on a terminal,
  and answer `y` to add it without them.
- "Another profile is already called "<name>"." Choose another name; names are compared without
  case.
- "A profile needs a name." Type a name.
- "The name is too long (64 characters at most)." Choose a shorter name.
- "The file "<file>" of the profile is too large." A file that the profile names is larger than
  1 MiB. It is probably not the file that the profile means.
- ""<value>" is not an IP address." The DNS servers are IP addresses, such as `10.0.0.53`.
- "A profile can have 4 DNS servers at most." Remove some.
- "There is no profile called "<name>"." Check the name of `--profile`; `tube` without
  arguments shows the list.
- "There is no profile called "<name>", and no .ovpn file at that path." What `--profile` got is
  neither the name of a profile nor the path of a file, with or without `.ovpn`. Check the
  spelling, and the folder that you are in when the path is not a whole one.
- "More than one profile is called "<name>" when the case is ignored. Write the name exactly."
  Write the name with the same capitals as in the list.

**The parser of profiles**

- "The profile uses the option "<option>" on line <line>, which Tube does not support:
  <reason>." Tube does not support this option (compression, a proxy, a static key, ...). Ask
  the provider for a profile without it, or remove the line when the server does not need it.
- "The option "<option>" on line <line> of the profile is not valid: <reason>." The line has a
  mistake. Fix it with `t` on the profile's page, or in the file before you add it.
- "The profile has no "<option>"." The profile lacks something that a connection needs, usually
  `remote`. Download it again.
- "A file that the profile names with "<option>" cannot be used. Put it next to the profile, or
  inside the profile." The file is missing, or outside the profile's folder.
- "The profile cannot be read: a mistake on line <line>." The file is not a valid profile at
  that line.
- "The profile is too large." A profile is at most 1 MiB.

**The machine and the application**

- "This machine does not let an ordinary user make a user namespace, which Tube needs." See
  "What Tube needs".
- "Tube cannot open /dev/net/tun." The device is missing or you may not open it. On most
  machines `ls -l /dev/net/tun` shows `crw-rw-rw-`; ask the machine's administrator otherwise.
- "The program "<name>" was not found." and "The program was not found." The application is not
  in your `PATH`. Check its name, or give its full path.
- "The program cannot be executed." The file is not executable (`chmod +x`), or not a program.

**The menu of gtube**

- ""<path>" is already there and gtube did not make it. Choose another launcher name." and "A
  file is already there and gtube did not make it. Choose another launcher name." A file of
  yours, or of another program, has the name that the entry's file would get. gtube never writes
  over it: change the launcher name.
- "Another launcher is already called "<name>". Choose another launcher name." and "Another
  launcher already has this name. Choose another launcher name." An entry of another application
  has that launcher name (see "In the menu"), or a broken one has. Choose another, or remove
  that one first.
- "A launcher name has only small letters (a to z), digits and hyphens, begins with a letter or
  a digit, has no two hyphens in a row, and is 64 characters at most." It is the name of files:
  `tube-firefox`, `tube-firefox-work`.
- "The name in the menu is one line of 1 to 100 characters." Type a name.
- "Put the launcher in the application menu, in the bin folder, or in both." Turn one of the two
  marks on.
- "This application gets no launcher: <reason>." and "This application gets no launcher."
  The reason is "Snap applications are not supported", or "This entry runs Flatpak with an
  option that gtube does not know": the entry of a Flatpak application was written for a newer
  Flatpak than gtube knows.
- "The application is no longer in the list. Press Refresh." The application was removed, or
  changed, since gtube looked.
- "There is no launcher called "<name>"." and "The launcher is no longer there." It was removed
  meanwhile, by another gtube or by hand. `Refresh` shows what is there.
- "The application's menu entry has a text that cannot be written into a launcher." The entry
  of the application has a character in its command that no launcher can carry (a new line).
  Such an application gets no entry.
- "The folder "<dir>" cannot be made." and "A folder of the launcher cannot be made." gtube may
  not write there. Check who owns `~/.local/bin` and `~/.local/share`.
- ""<path>" cannot be deleted." and "A file of the launcher cannot be deleted." gtube may not
  delete that file. Delete it by hand, then remove the entry again.
- "The launchers cannot be read." The folder `launchers` of Tube's configuration folder cannot
  be read. Check that it is a folder of yours.
- "The time of the folder "<dir>" cannot be set, so the menu would not show the launcher's
  icon." and "The time of the folder of the icons cannot be set, so the menu would not show the
  launcher's icon." The folder `~/.local/share/icons/hicolor` is not yours. Check who owns it.
- "This application cannot run through Tube: <reason>." and "This application cannot run
  through Tube." `Open` was pressed for an application that gets no launcher (the reasons are
  the ones above).
- "gtube ("<gtube>") cannot be started." and "gtube cannot be started." `Open` runs the gtube
  that shows the window, at its own path; that file was moved or removed since it started. Start
  gtube again.

Any other error shows its own message. When it is not clear, look at the log, and report it
(`docs/SECURITY.md` says where).

## Where Tube keeps its files

| Folder | Where | What is in it |
|---|---|---|
| Configuration | `$TUBE_CONFIG_DIR`, else `$XDG_CONFIG_HOME/tube`, else `~/.config/tube` | your profiles: `profiles/<id>/meta.json`, `profiles/<id>/files/...`, and `profiles/<id>/password` when the password is remembered; `launchers/<launcher name>/record.json`, what gtube remembers of a menu entry that it made ("What gtube writes and where") |
| State | `$TUBE_STATE_DIR`, else `$XDG_STATE_HOME/tube`, else `~/.local/state/tube` | the log; `state.json` (the folder of the last add); `firefox-profile/` and `thunderbird-profile/` (Tube's own profiles of these programs), and `flatpak-firefox-profile/` and `flatpak-thunderbird-profile/` (the same for the ones of Flatpak) |
| Temporary | a new folder under `$XDG_RUNTIME_DIR`, else under the system's temporary folder | what the namespace needs while an application runs; removed at the end |

Every folder that Tube makes here has mode 0700 and every file mode 0600. The menu entries that
gtube installs are not here but in your folders of the desktop, where the desktop must read
them ("What gtube writes and where"); they hold no secret. Several Tubes may run at once, each
with its own VPN connection.

## The log

Tube writes a log to `tube.log` in the state folder, as JSON lines. When it passes 1 MiB it
becomes `tube.log.1`. The log has the start and the end of each run, the profile, the addresses
and DNS servers of the tunnel, the traffic counters, and every error with its Tag and where it
happened. It never has a key, a password, a token, or a line of a profile. Nothing is logged to
the terminal.
