# Manual checks

What only a real VPN provider or a real desktop application can show, and the tests therefore cannot (CLAUDE.md "Working through the steps"). Each item names its step and the exact command to run. When you have run one, tell the session what you saw: the answer is written into the step's entry of `docs/IMPLEMENTED.md` and the item is removed from this list.

## Step 3.2: `tube --profile` with a real provider

Build Tube and add a real profile first: run `./tube`, press `a`, type the path of the provider's `.ovpn` file, press Enter, then `q`.

```sh
go build -o tube ./cmd/tube
./tube
./tube --profile <a real profile> curl -s https://ifconfig.me; echo
curl -s https://ifconfig.me; echo
```

Expected: the first command prints the VPN's address, the second the machine's own address, and the two differ.

## Step 5.5 (a): Firefox through the VPN

With a real provider's profile added in the TUI, and a new, empty Firefox profile (Firefox's `-P` makes one: choose "Create Profile…", call it `tube-check`):

```sh
go build -o tube ./cmd/tube
./tube firefox -P tube-check --no-remote
```

Select the profile and press Enter. In that window, open a "what is my IP" page (for example https://ifconfig.me). In a normal Firefox window beside it, open the same page.

Expected: the window of Tube shows the VPN's address, the normal one the machine's own address.

## Step 5.5 (b): a Firefox that already runs

With your normal Firefox already open (changed on 2026-11-25: Firefox gets a profile of Tube's own, SPEC D28):

```sh
./tube firefox
```

Select a profile and press Enter.

Expected: a second Firefox opens, with none of your bookmarks or logins (it is Tube's own profile), and the Status tab has the line `firefox runs on a profile of its own, which Tube keeps: ...`. A "what is my IP" page (https://ifconfig.me) shows the VPN's address in that window, and the machine's own address in your normal Firefox beside it. `q`, `y` in Tube closes Tube's Firefox only. The second time, Tube's Firefox still has what you did in it the first time.

## Step 5.5 (c): adding a real provider's file

```sh
./tube true
```

Press `a`, type the path of a real provider's `.ovpn` file, and press Enter. Then try a file that Tube cannot use, if you have one (for example one with `comp-lzo`, or one that names files that are not next to it).

Expected: the real file is added, and its page (`e`) shows its servers and its login; the errors for a file that Tube cannot use are sentences that say what is wrong and on which line.

## Step 6.2: the run screen with Firefox

With a real provider's profile:

```sh
go build -o tube ./cmd/tube
./tube firefox -P tube-check --no-remote
```

Select the profile and press Enter. Play a video in that Firefox window. Then press Tab (the Output tab), then Shift-Tab (back to the Status tab: on the Output tab `q` would go to Firefox), and then `q`, `y`.

Expected: the Status tab's rates (`↓` on the first line, and `Received`) move while the video plays; the Output tab shows what Firefox prints; `q`, `y` closes Firefox and Tube ends.

## Step 6.3: switching and disconnecting with Firefox

With two real profiles (of two providers, or two countries of one provider):

```sh
go build -o tube ./cmd/tube
./tube firefox -P tube-check --no-remote
```

Select the first profile and press Enter. In Firefox, open a "what is my IP" page (for example https://ifconfig.me). In Tube, press Tab twice (the Network tab), select the second profile, press Enter, and reload the page. Then press `x`, `y`, and reload the page again.

Expected: the page shows the first VPN's address, then after the switch the second's; after `x` the page does not load; and at no moment does it show the machine's own address.

## Step 7.1 (a): sound and video in a browser

With a real provider's profile:

```sh
./tube firefox -P tube-check --no-remote
```

Select the profile and press Enter. Play a video with sound (a video site, or a web radio) for a few minutes.

Expected: the picture and the sound play as they do without Tube (the sound goes to the machine's speakers: the application shares the sound with the machine, only not its network), and the Status tab's `Received` grows.

## Step 7.1 (b): a long download

With a real provider's profile, a download of a large file (1 GB or more; a Linux distribution's image is a good one):

```sh
./tube --profile <a real profile> curl -L -o /tmp/tube-download.iso <the URL of a large file>
./tube curl -L -o /tmp/tube-download.iso <the URL of a large file>
```

In the second, select the profile and press Enter, and watch the Status tab until the download ends; then remove `/tmp/tube-download.iso`.

Expected: both downloads finish, at about the speed of the VPN without Tube; the Status tab's rate stays above zero while it runs and `Dropped` stays at or near 0; `curl` ends with status 0: in the second, Tube closes by itself when the download ends, and the terminal then says `tube: curl ended (status 0)`.

## Step 7.1 (c): suspend and resume while an application runs

With a real provider's profile:

```sh
./tube ping 1.1.1.1
```

Select the profile and press Enter, then Tab (the Output tab). Suspend the laptop for a minute or more, and wake it up. Watch the Output tab, then Tab to the Network tab and back to the Status tab.

Expected: after the wake-up, the replies stop for a while; the Status tab's events say `the VPN connection ended (...); the application has no network; connecting again…`, and then `connected again`, and the replies come back without anything typed. While it was not connected, no reply came (the machine's own network was never used). `q`, `y` ends it.

## Step 7.1 (d): a machine where user namespaces are off

On a machine (or a virtual machine) where ordinary users may not make user namespaces, for example a Debian with `sysctl kernel.unprivileged_userns_clone=0`, or an Ubuntu 24.04 with its default `kernel.apparmor_restrict_unprivileged_userns=1`:

```sh
./tube true; echo "status $?"
./tube --profile <any name> true; echo "status $?"
```

Expected: both end at once, with status 125, and with the sentence `This machine does not let an ordinary user make a user namespace, which Tube needs. See docs/GUIDE.md ("What Tube needs"). (SandboxUserNamespaceDenied)`; the TUI does not open, and nothing asks for root.

## The colors and the mouse (a change outside the steps, 2026-11-25): your terminal

The tests click with messages and the proofs through tmux; only your own terminal shows how the colors look and whether its mouse arrives.

```sh
go build -o tube ./cmd/tube
./tube
NO_COLOR=1 ./tube
```

Expected, in the first run: the name `Tube` and the selected row are on violet, the servers blue, the keys of the last line cyan, and everything can be read on your background (try a light and a dark profile of your terminal, if you use both). A click on a profile selects it; the wheel scrolls a long list; a click on `a add` opens the add page, where a double click opens a folder, a click on an `.ovpn` file writes it in the File field, and `[ Cancel ]` goes back; holding `shift` while dragging selects text. In the second run: no color, and the selected row is reversed.

## The colors and the mouse (b): an application through the VPN, with the mouse only

```sh
./tube ping -c 30 example.com
```

Expected: a double click on a real profile connects and runs `ping` (one click only selects it); clicks on `Output`, `Network` and `Status` show the tabs; the wheel scrolls the Output tab and `end` (a click on it) follows again; on the Network tab, a click on `x disconnect` and on `[y] Disconnect` takes the network away, and a double click on the profile gives it back; a click on `q quit` and `[y] Stop and quit` ends it.

## The menu of a field, the stars and the folder of the last add (a change outside the steps, 2026-11-25): your terminal and your clipboard

The tests give the model a clipboard of their own and the proofs a `wl-paste` of their own; only your desktop shows the real one.

```sh
go build -o tube ./cmd/tube
./tube firefox -P tube-check --no-remote
```

Expected: `a` opens the add page on your home folder the first time; after you added a profile from another folder, `a` opens on that folder, also after you started Tube again. On the login page of a profile with a password: copy the user name where your provider shows it (only what is after `Username:`), click the right button in the User name field: a menu with `Paste` opens under the mouse; a click on `Paste` puts the text in the field. The same for the password, which is drawn as stars, as many as it has characters, and never as its characters. With nothing copied (or a picture), the right click opens no menu, and the message line says `The clipboard has no text.` Then `enter`: Tube connects, and the first line shows the rates (`↓`, `↑`) also when the name of the profile is long.

## The remembered password (a change outside the steps, 2026-11-25)

With a real provider's profile that asks for a password:

```sh
./tube firefox
```

Expected: the login page has `[x] remember the password`; after a login that worked, quit, and start again: `enter` on the profile connects at once, without the login page. The profile's page (`e`) says `Password  remembered`; `p`, `y` forgets it, and the next `enter` shows the login page again. `./tube --profile <name> curl -s https://ifconfig.me` prints the VPN's address without asking for anything while the password is remembered.

## A profile file on the command line, and the DNS field (a change outside the steps, 2026-11-25)

The tests do this against a server of their own; only a real provider's file shows it with a real login. Use a provider's `.ovpn` file that is not a profile of Tube yet (or delete its profile in the TUI first).

```sh
go build -o tube ./cmd/tube
./tube --profile <the path of the .ovpn file, with or without .ovpn> curl -s https://ifconfig.me; echo
./tube --profile <the same path> curl -s https://ifconfig.me; echo
./tube
```

Expected, in the first run: `tube: added the profile "<the file's name>"`, then the questions `User name: `, `Password: ` (nothing is shown while you type), `DNS servers (empty: the ones of the VPN): ` (press Enter) and `Save the user name and the password with the profile? [Y/n] ` (press Enter), and then the VPN's address. The second run asks nothing and prints the VPN's address again. In the third, `a` shows the add page with the three fields File, Name and DNS; the profile's page (`e`) of the profile that the first run added says `Password  remembered`.

## Tube ends with its application (a change outside the steps, 2026-11-25)

The tests do this with `ping` and `sh`; only a real desktop application shows it with a window.

```sh
go build -o tube ./cmd/tube
./tube firefox
```

Select a profile and press Enter. When Firefox is open, close its window (or quit it with its own menu).

Expected: the terminal UI closes by itself, without a key; the terminal shows the last lines that Firefox printed, if any, and then `tube: firefox ended (status 0)`; `pgrep -a firefox` shows no Firefox of Tube left (your own Firefox, if it was open, still runs).

## Copying text from the TUI (a change outside the steps, 2026-11-25): your terminal and your clipboard

The tests drag with messages and give the model a clipboard of their own, and the proof drags through tmux into a `wl-copy` of its own; only your terminal and your desktop show the real ones.

```sh
go build -o tube ./cmd/tube
./tube ping -c 20 example.com
```

Expected: on the list of profiles, press the left button on the first letter of a server, move to its last letter and let go: the text is reversed while you hold the button, the message line then says `Copied <n> characters.`, and a paste in another program (a text editor) gives exactly that text. After a profile is selected: the same on the Output tab over two or three lines of `ping` (the paste has the lines, without spaces at their ends), and on the Status tab over the address. Holding `shift` while you drag still selects with the terminal itself.


## Step 8.7: `tube firefox` on macOS, with the helper

The root tests use a helper of their own and a server in the VM; only you can install the real helper (Tube never runs `sudo`), and only a real provider and a real Firefox show the rest. On the Mac, with Firefox in `/Applications` and a real provider's profile added in the TUI (`./tube`, `a`, the path of the `.ovpn` file, Enter, then `q`):

```sh
go build -o tube ./cmd/tube
sudo ./tube --install-helper
./tube --helper-status
./tube firefox
```

Select the profile and press Enter. Then:

1. In Tube's Firefox, open a "what is my address" page (https://ifconfig.me). Open the same page in Safari at the same time.
2. In Tube's Firefox, play a video (any video site) for a minute, with its sound.
3. Put the Mac to sleep (Apple menu, Sleep) for a minute while Firefox runs, wake it, and reload the page of 1.
4. On the Network tab of Tube, press `x` (disconnect), and reload the page in Tube's Firefox; then open another site there.
5. Quit Firefox.

Expected: `--install-helper` says what it does line by line and ends without an error; `--helper-status` says that the helper answers, with Tube's version. In 1, Tube's Firefox shows the VPN's address and Safari the machine's own address. In 2, the video plays with sound. In 3, after the wake Tube is still connected (or says that it reconnected), and the page shows the VPN's address again, never the machine's. In 4, nothing loads in Tube's Firefox, while Safari still loads pages. In 5, Tube closes by itself. If you do not want to keep the helper afterwards: `sudo ./tube --uninstall-helper`, and `./tube --helper-status` then says that no helper answers.

## Step 9.6 (a): gtube with a real provider

The tests run the real gtube with `ping` against a server of their own, in a compositor without a screen; only your desktop and a real provider show the rest. With a real provider's profile added (in `tube`, or with `Add` in gtube's own window), and the Firefox profile `tube-check` of step 5.5 (a):

```sh
go build -o gtube ./cmd/gtube
./gtube firefox -P tube-check --no-remote
```

Double-click the profile (or select it and press `Connect and run firefox`).

Expected: the window shows `Connecting to <profile>…`, then the run screen: the first line `firefox through <profile> connected <time>` with the rates, and the tabs `Status` (the address of the tunnel, the DNS servers, the counters moving), `Output` (what Firefox prints) and `Network`. A "what is my IP" page (https://ifconfig.me) in that Firefox shows the VPN's address, and the machine's own address in your normal Firefox beside it. Closing Firefox closes gtube's window too, and `pgrep -a gtube` shows nothing.

## Step 9.6 (b): closing gtube's window while the application runs

```sh
./gtube firefox -P tube-check --no-remote
```

Connect, then press the close button of gtube's window.

Expected, on a desktop that shows tray icons (KDE Plasma, XFCE, Cinnamon, or GNOME with the AppIndicator extension): the window leaves the screen and the task bar, Firefox goes on, the tray has Tube's logo with the tooltip `Tube: firefox through <profile>, connected`, and a notification says `Tube keeps firefox running. Its icon is in the tray.` A click on the icon (or `Show Tube` of its menu) brings the window back as it was. The menu also has a line with the state that cannot be clicked, `Disconnect` and `Stop firefox and quit`.

Expected, on GNOME without that extension (your desktop, unless you installed it): the window is minimized, Firefox goes on, and when you bring the window back from the overview or the dock, its message line says `This desktop shows no tray icons: Tube stays minimized while firefox runs.`

In both cases, tell the session which desktop it was, and whether the icon of the tray is sharp at the size of your panel.

## Step 9.6 (c): the notifications, and Stop

While gtube's window is hidden or minimized (check (b)), make the VPN end without closing Firefox: for example turn the network of the machine off for half a minute and on again (the Wi-Fi switch).

Expected: a notification `firefox has no network: the VPN ended. Tube is connecting again.`, and, once the network is back, `firefox is connected again through <profile>.`; a click on either shows gtube's window. With the window shown, the same change is drawn on its first line and no notification comes. While the window is hidden, the tooltip of the tray icon and the state line of its menu say `connecting again…` and then `connected` again (look before you click a notification).

Then press `Stop` on the run screen.

Expected: the question `firefox is still running. Stop it and quit?`; `Cancel` changes nothing; `Stop` closes Firefox, then gtube's window, and `pgrep -a 'gtube|firefox'` shows no Firefox of Tube left. `Stop firefox and quit` of the tray's menu does the same without the question.

## Step 10.6: a launcher in the menu of the desktop

This check writes into your real home folder: `~/.local/bin/tube-firefox`, `~/.local/share/applications/tube-firefox.desktop` and `~/.local/share/icons/hicolor/scalable/apps/tube-firefox.svg`. Its last part removes them again. A real provider's profile must be there (add it under the `Profiles` tab, with `Add`, if it is not).

```sh
go build -o gtube ./cmd/gtube
./gtube
```

1. Under `Apps`, wait for the list, type `fire` in the search field, and click `Firefox`. The pane on the right shows Firefox's icon with Tube's logo over its lower right corner, `Firefox (Tube)` and `tube-firefox`. Press `Install`.
2. Open the menu of the desktop and look for `Firefox (Tube)`. Start it.
3. In the window that opens (`Tube: firefox`), select the profile and connect. In the Firefox that starts, open a "what is my IP" page (for example https://ifconfig.me), and the same page in your normal Firefox.
4. Close that Firefox. In `./gtube`, under `In the menu (1)`, click `Firefox (Tube)` and press `Remove`, then `Remove` in the question.

Expected: (1) a green line says `Installed tube-firefox: look for "Firefox (Tube)" in the menu.`, and the row of Firefox says `in the menu`; (2) the menu has `Firefox (Tube)`, with Firefox's icon and Tube's logo on it, beside the normal Firefox; (3) Tube's Firefox shows the VPN's address and the normal one the machine's own; the window of gtube goes to the tray when it is closed while Firefox runs; (4) a green line says `Removed tube-firefox.`, the entry is gone from the menu, and the three files are gone.

## Fix (2026-11-29): the launcher's icon in the menu, and Open

You saw the menu show a launcher without the icon that gtube made. gtube now sets the time of change of `~/.local/share/icons/hicolor` after it writes or deletes an icon, which is what makes GTK, GNOME Shell and KDE look at that folder again. With the branch `fix/launcher-icon-and-open` built:

```sh
go build -o gtube ./cmd/gtube
./gtube
```

1. Select an application that already has a launcher (or install one), and press `Update`.
2. Within a few seconds, open the menu of the desktop and look at `<Application> (Tube)`.
3. Back in `./gtube`, with the same application selected, press `Open` (beside `Update`).

Expected: (2) the entry shows the application's icon with Tube's logo over its lower right corner, without logging out; (3) a green line says `Opening <Application> through Tube: select the VPN in its window.`, and the window `Tube: <program>` opens to select the VPN, while gtube's own window stays.

## Fix (2026-11-29): the launcher's icon in the tray

You asked that gtube's tray icon be the icon that gtube made for the application. The tests check the pictures that gtube gives the tray; only your panel shows them. On a desktop that shows tray icons (KDE Plasma, XFCE, Cinnamon, or GNOME with the AppIndicator extension), with a launcher of Firefox in the menu (step 10.6) made by a gtube of the branch `fix/tray-launcher-icon`:

```sh
go build -o gtube ./cmd/gtube
./gtube
```

1. Under `In the menu`, select `Firefox (Tube)` and press `Update`, so that the launcher runs this gtube.
2. Start `Firefox (Tube)` from the menu of the desktop, connect, and close gtube's window.
3. Then, with the launcher still there, run `./gtube ping 1.1.1.1` in a terminal, connect, and close its window.

Expected: (2) the tray shows Firefox's icon with Tube's logo over its lower right corner, sharp at the size of your panel, not Tube's logo alone; its tooltip and menu are as before. (3) ping has no launcher, so its tray icon is Tube's logo.

## Fix (2026-11-30): the panel showed Tube's icon for the application without Tube

You saw the regular Firefox in the panel under the icon that gtube made (`I opened regular firefox and on the panel showed icon of firefox that created for tube`). The entries of gtube named the window class of the application; they no longer do. The tests check what gtube writes; only your panel shows what the desktop does with it. With a gtube of the branch `fix/launcher-claims-app-window`:

```sh
go build -o gtube ./cmd/gtube
./gtube
```

1. Under `In the menu`, select each launcher in turn and press `Update`: the entries that are there still claim the windows until they are written again.
2. Close every Firefox, then start the regular Firefox from the menu and look at its icon in the panel.
3. Close it, start `Firefox (Tube)` from the menu, connect, and look at the panel again.

Expected: (2) the regular Firefox shows under Firefox's own icon, without Tube's logo. (3) The window of Firefox shows under Firefox's own icon too (it is Firefox's window, SPEC §17); Tube's window and the icon in the tray have the icon with Tube's logo. If (2) still shows Tube's logo after `Update`, log out and in once (a desktop may keep the old entries in memory), and tell the session which desktop it is.

## Step 11.1: gtube installed with Soft

With [Soft](https://github.com/rm4n0s/soft) installed:

```sh
soft install github.com/rm4n0s/tube
```

Then open the menu of the desktop and start `Tube`.

Expected: the menu has `Tube` (gtube, with Tube's logo) and `Tube (terminal)` (the terminal UI); `Tube` opens gtube's window with the tabs `Apps`, `In the menu` and `Profiles`; the task bar shows that window under the entry `Tube`, with its logo (the window's application ID, `io.github.rm4n0s.gtube`, is the entry's). A launcher that is installed from that window (step 10.6) runs the gtube that Soft installed.

## Flatpak applications (a change outside the steps, 2026-11-30)

You asked that Tube work with Flatpak applications. The tests run a Flatpak application of their own (a small program, with Flatpak 1.18) through Tube and through a real OpenVPN server; only your desktop shows a real one. With the branch `feat/flatpak` built, a profile of a real provider, and a Flatpak application that you have (`flatpak list --app` shows the IDs; a browser is best):

```sh
go build -o tube ./cmd/tube && go build -o gtube ./cmd/gtube
./gtube
```

1. In the list, find a Flatpak application: it has `Flatpak: <its ID>` under its name, and no `not supported`. Select it, press `Install`, and start `<Application> (Tube)` from the menu of the desktop. Select the VPN.
2. In the application, open a page that shows your address (for a browser), or do what needs the network.
3. Press `Stop` in gtube's window (or close the application), then run `flatpak ps`.
4. If you have Firefox as a Flatpak: start your normal Flatpak Firefox first, leave it open, then run `./tube flatpak run org.mozilla.firefox` (or `org.mozilla.Firefox`, as `flatpak list --app` names it), connect, and open a page that shows your address.
5. Remove the entry again in `./gtube` (`In the menu`, `Remove`).

Expected: (1) the entry has the application's icon with Tube's logo, and gtube's window opens with `Tube: <the ID>`; the application starts after `Connect`. (2) The page shows the address of the VPN, and names are found. (3) The application's window closes, gtube ends, and `flatpak ps` no longer lists the application. (4) A second Firefox window opens that is not your normal one (no bookmarks, no history), the Status tab says `firefox runs on a profile of its own, which Tube keeps`, and the page shows the address of the VPN, while the same page in your normal Firefox shows your own. (5) The entry is gone from the menu.
