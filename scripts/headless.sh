#!/usr/bin/env bash
# headless.sh runs a command inside a headless Wayland compositor (sway) with a session bus of
# its own, and stops both afterwards. It is how the tests of gtube that open a real window
# (build tag tube_display) and the proofs of gtube (scripts/gui-proof.sh) run: nothing of them
# appears on the user's desktop, and nothing of the user's session (its bus, its notifications,
# its tray, its clipboard) is reached.
#
#   scripts/headless.sh -- <command> [args...]
#
# Inside the command:
#   WAYLAND_DISPLAY   the socket of the headless compositor
#   XDG_RUNTIME_DIR   a private folder that holds the socket, removed at the end
#   SWAYSOCK          sway's IPC socket, for swaymsg
#   TUBE_HEADLESS     1: a test with the tag tube_display skips without it
#   DISPLAY           unset, so that nothing falls back to the real X server
#   DBUS_SESSION_BUS_ADDRESS  a session bus of its own (dbus-run-session), which starts no service
#                     of the desktop: no portal, no notification server, no tray
#
# Environment:
#   HEADLESS_SIZE      the size of the output, WIDTHxHEIGHT; 1000x700 by default
#   HEADLESS_FLOATING  1 opens windows floating at the size they ask for; 0, the default, gives
#                      the one window the whole output, without a border, so that a picture of
#                      the output is a picture of the window, and a place of the output is a
#                      place of the window
#
# Exit status: the command's own; 2 when sway or dbus-run-session is not installed; 3 when sway
# did not start; 64 for a mistake in the arguments.
set -euo pipefail

usage() {
	echo "usage: scripts/headless.sh -- <command> [args...]" >&2
	exit 64
}

[[ "${1:-}" == "--" ]] || usage
shift
[[ $# -gt 0 ]] || usage

for tool in sway swaymsg dbus-run-session; do
	if ! command -v "$tool" >/dev/null 2>&1; then
		echo "headless.sh: $tool is not installed; install it with: sudo dnf install sway grim dbus-daemon" >&2
		exit 2
	fi
done

size="${HEADLESS_SIZE:-1000x700}"
floating="${HEADLESS_FLOATING:-0}"
if [[ ! "$size" =~ ^[0-9]+x[0-9]+$ ]]; then
	echo "headless.sh: HEADLESS_SIZE must look like 1000x700, got '$size'" >&2
	exit 64
fi

# The first run of the script makes the private runtime folder and the session bus, and starts
# the script again under that bus. The bus has no service folders: it starts no service of the
# desktop by itself (no portal, no gvfs, no notification server), so nothing of the machine's
# desktop is started, shown or mounted for the run. A program that asks the bus for one gets
# the answer that there is none.
if [[ -z "${TUBE_HEADLESS_RUNTIME:-}" ]]; then
	# The path of a Wayland socket is limited in length, so the folder's is short.
	runtime="$(mktemp -d "${TMPDIR:-/tmp}/tube-wl.XXXXXX")"
	chmod 700 "$runtime"
	trap 'rm -rf "$runtime"' EXIT
	cat >"$runtime/bus.conf" <<BUS
<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig>
  <type>session</type>
  <keep_umask/>
  <listen>unix:dir=$runtime</listen>
  <auth>EXTERNAL</auth>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>
  </policy>
</busconfig>
BUS
	set +e
	dbus-run-session --config-file="$runtime/bus.conf" -- env TUBE_HEADLESS_RUNTIME="$runtime" "$0" -- "$@"
	exit $?
fi

runtime="$TUBE_HEADLESS_RUNTIME"
unset TUBE_HEADLESS_RUNTIME
log="$runtime/compositor.log"
pid=""

cleanup() {
	if [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null; then
		kill "$pid" 2>/dev/null || true
		for _ in 1 2 3 4 5 6 7 8 9 10; do
			kill -0 "$pid" 2>/dev/null || break
			sleep 0.1
		done
		kill -9 "$pid" 2>/dev/null || true
		wait "$pid" 2>/dev/null || true
	fi
}
trap cleanup EXIT

export XDG_RUNTIME_DIR="$runtime"
unset WAYLAND_DISPLAY WAYLAND_SOCKET SWAYSOCK I3SOCK DISPLAY

# A configuration of its own keeps the user's sway configuration out of the run.
{
	echo "xwayland disable"
	echo "output HEADLESS-1 resolution $size scale 1"
	echo "output * bg #3b3b3b solid_color"
	echo "default_border none"
	echo "default_floating_border none"
	echo "focus_follows_mouse no"
	if [[ "$floating" == 1 ]]; then
		echo 'for_window [title=".*"] floating enable'
		echo 'for_window [app_id=".*"] floating enable'
	fi
} >"$runtime/sway.conf"

WLR_BACKENDS=headless WLR_LIBINPUT_NO_DEVICES=1 WLR_RENDERER="${WLR_RENDERER:-pixman}" \
	sway -c "$runtime/sway.conf" >"$log" 2>&1 &
pid=$!

# Wait for the socket, up to 10 seconds.
socket=""
for _ in $(seq 1 100); do
	kill -0 "$pid" 2>/dev/null || break
	for candidate in "$runtime"/wayland-*; do
		if [[ -S "$candidate" ]]; then
			socket="$(basename "$candidate")"
			break 2
		fi
	done
	sleep 0.1
done
if [[ -z "$socket" ]]; then
	echo "headless.sh: sway did not start a Wayland socket. Its output:" >&2
	sed 's/^/  /' "$log" >&2 || true
	exit 3
fi
export WAYLAND_DISPLAY="$socket"
# TUBE_HEADLESS tells a test that it is here, and not on the desktop of the user.
export TUBE_HEADLESS=1
for sock in "$runtime"/sway-ipc.*.sock; do
	[[ -S "$sock" ]] && export SWAYSOCK="$sock"
done

# Run the command and keep its exit status; the trap stops the compositor.
set +e
"$@"
exit $?
