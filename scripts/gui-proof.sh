#!/usr/bin/env bash
# gui-proof.sh makes a proof of gtube (method G of docs/IMPLEMENTATION.md): it builds gtube, runs
# it isolated (scripts/isolated.sh) inside a headless compositor (scripts/headless.sh), clicks
# where it is told (with a virtual pointer: internal/gui/guitest/wlclick), and saves the window
# as a PNG. Nothing of it appears on the user's desktop,
# and gtube sees neither the user's profiles nor the applications and icons of the machine.
#
#   scripts/gui-proof.sh <out.png> [--config <fixture dir>] [--desktop <fixture dir>] [--size 1000x700]
#                        [--env NAME=value]...
#                        [--sleep <seconds> | --click X,Y | --double-click X,Y | --shot <file.png>]...
#                        -- [gtube arguments]
#
#   --config <dir>       the configuration folder to copy in (scripts/testdata/three-profiles)
#   --desktop <dir>      a folder that is XDG_DATA_DIRS for gtube: its applications/ and icons/
#                        are the applications and the icons of the "machine", and its bin/ is
#                        the PATH of a gtube that runs alone; an empty folder by default
#   --size <w>x<h>       the size of the window; 1000x700 by default
#   --env NAME=value     a variable of gtube's environment; may be given more than once
#   --sleep <seconds>    waits
#   --click X,Y          a click of the left button at that place of the window; then 0.5 s
#   --double-click X,Y   two clicks; then 0.5 s
#   --shot <file.png>    saves the window as it is now (besides the last picture, <out.png>)
#
# The steps run in the order they are given, after the window is there and one second has
# passed. gtube is stopped with SIGTERM at the end, and must be gone five seconds later.
# Exit status 64 for a mistake in these arguments, 1 when gtube did not open a window.
set -euo pipefail

usage() {
	echo "usage: scripts/gui-proof.sh <out.png> [--config <dir>] [--desktop <dir>] [--size 1000x700] [--env NAME=value]... [--sleep <s> | --click X,Y | --double-click X,Y | --shot <file.png>]... -- [gtube arguments]" >&2
	exit 64
}

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# The second run of this script is inside the isolated folders and the headless compositor.
if [[ "${1:-}" == "--inside" ]]; then
	shift
	out="$1"
	bin="$2"
	desktop="$3"
	nsteps="$4"
	shift 4
	steps=("${@:1:$nsteps}")
	shift "$nsteps"

	export XDG_DATA_DIRS="$TUBE_ISOLATED_ROOT/data-dirs"
	mkdir -p "$XDG_DATA_DIRS"
	if [[ -n "$desktop" ]]; then
		cp -R "$desktop"/. "$XDG_DATA_DIRS"/
	fi
	export GLUTTER_RENDERER=soft GLUTTER_BACKEND=wayland
	log="$TUBE_ISOLATED_ROOT/gtube.log"

	# gtube alone looks for the applications of the desktop and for the programs of PATH: its
	# PATH is then the bin folder of the fixture, with the bin folder of the isolated home, where
	# it puts its launchers, so that it lists nothing of the machine. With an application to run
	# PATH stays as it is: the application is a program of the machine (ping).
	run=("$bin" "$@")
	if [[ $# -eq 0 ]]; then
		mkdir -p "$XDG_DATA_DIRS/bin"
		run=(env "PATH=$XDG_DATA_DIRS/bin:$HOME/.local/bin" "$bin")
	fi

	# gtube runs in its own process group, and not longer than two minutes.
	setsid timeout -k 5 120 "${run[@]}" >"$log" 2>&1 &
	pid=$!
	stop() {
		if kill -0 "$pid" 2>/dev/null; then
			kill -TERM -- "-$pid" 2>/dev/null || kill -TERM "$pid" 2>/dev/null || true
			for _ in $(seq 1 50); do
				kill -0 "$pid" 2>/dev/null || break
				sleep 0.1
			done
			kill -KILL -- "-$pid" 2>/dev/null || true
		fi
		wait "$pid" 2>/dev/null || true
	}
	trap stop EXIT

	seen=0
	for _ in $(seq 1 150); do
		if swaymsg -t get_tree 2>/dev/null | grep -q '"app_id": "io.github.rm4n0s.gtube"'; then
			seen=1
			break
		fi
		kill -0 "$pid" 2>/dev/null || break
		sleep 0.1
	done
	if [[ $seen -ne 1 ]]; then
		echo "gui-proof.sh: gtube opened no window. Its output:" >&2
		sed 's/^/  /' "$log" >&2 || true
		exit 1
	fi
	sleep 1

	# The headless compositor has no input device, so its seat has no pointer: wlclick gives it
	# a virtual one for each click (internal/gui/guitest/wlpointer).
	for step in "${steps[@]}"; do
		kind="${step%%=*}"
		value="${step#*=}"
		case "$kind" in
		sleep) sleep "$value" ;;
		click | double-click)
			"$TUBE_PROOF_WLCLICK" "$TUBE_PROOF_SIZE" "$kind" "$value"
			sleep 0.5
			;;
		shot) grim "$value" ;;
		esac
	done
	grim "$out"
	stop
	trap - EXIT
	if [[ -s "$log" ]]; then
		echo "gui-proof.sh: gtube wrote:" >&2
		sed 's/^/  /' "$log" >&2 || true
	fi
	exit 0
fi

[[ $# -ge 1 ]] || usage
out="$1"
shift
config=""
desktop=""
size="1000x700"
envs=()
steps=()
while [[ $# -gt 0 ]]; do
	case "$1" in
	--config | --desktop | --size | --env | --sleep | --click | --double-click | --shot)
		[[ $# -ge 2 ]] || usage
		case "$1" in
		--config) config="$2" ;;
		--desktop) desktop="$2" ;;
		--size) size="$2" ;;
		--env) envs+=("$2") ;;
		--shot) steps+=("shot=$(realpath -m "$2")") ;;
		*) steps+=("${1#--}=$2") ;;
		esac
		shift 2
		;;
	--)
		shift
		break
		;;
	*) usage ;;
	esac
done
[[ "$size" =~ ^[0-9]+x[0-9]+$ ]] || usage
for e in ${envs[@]+"${envs[@]}"}; do
	[[ "$e" == *=* ]] || usage
done
for dir in "$config" "$desktop"; do
	if [[ -n "$dir" && ! -d "$dir" ]]; then
		echo "gui-proof.sh: the folder '$dir' does not exist" >&2
		exit 64
	fi
done
for tool in grim swaymsg go; do
	if ! command -v "$tool" >/dev/null 2>&1; then
		echo "gui-proof.sh: $tool is not installed (sudo dnf install sway grim)" >&2
		exit 1
	fi
done
[[ -n "$desktop" ]] && desktop="$(cd "$desktop" && pwd)"
out="$(realpath -m "$out")"
mkdir -p "$(dirname "$out")"

work="$(mktemp -d "${TMPDIR:-/tmp}/tube-gui-proof.XXXXXX")"
trap 'rm -rf "$work"' EXIT
(cd "$root" && go build -o "$work/gtube" ./cmd/gtube && go build -o "$work/wlclick" ./internal/gui/guitest/wlclick)
export TUBE_PROOF_WLCLICK="$work/wlclick" TUBE_PROOF_SIZE="$size"

iso=("$root/scripts/isolated.sh")
[[ -n "$config" ]] && iso+=(--config "$config")
HEADLESS_SIZE="$size" HEADLESS_FLOATING=0 "${iso[@]}" -- \
	env ${envs[@]+"${envs[@]}"} "$root/scripts/headless.sh" -- \
	"$0" --inside "$out" "$work/gtube" "$desktop" "${#steps[@]}" ${steps[@]+"${steps[@]}"} "$@"
