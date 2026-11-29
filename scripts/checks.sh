#!/usr/bin/env bash
# checks.sh runs the standard checks of docs/IMPLEMENTATION.md rule 9 (CLAUDE.md "Definition of
# done"), in order, and stops at the first that fails. The heavy ones go through scripts/heavy.sh,
# so that at most two heavy commands run on this machine at once (CLAUDE.md "Memory (OOM)").
#
#   scripts/checks.sh               every check
#   scripts/checks.sh --no-server   every check but the tests against the real OpenVPN server
#                                   (while working; never to finish a step)
#
# A check whose script does not exist yet (scripts/error-tags.sh comes with step 0.2,
# scripts/vpn-ns.sh with step 1.4) is skipped with a line that says so. Exit status: 0 when every
# check passed, else 1.
set -uo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

server=1
for arg in "$@"; do
	case "$arg" in
	--no-server) server=0 ;;
	*)
		echo "usage: scripts/checks.sh [--no-server]" >&2
		exit 2
		;;
	esac
done

heavy="$root/scripts/heavy.sh"
failed=""

# check <name> <command...> runs one check and remembers the first that failed.
check() {
	local name="$1"
	shift
	[[ -n "$failed" ]] && return
	echo "==> $name"
	if ! "$@"; then
		failed="$name"
	fi
}

# gofmt_clean fails, listing them, when a file of assets, cmd or internal is not formatted.
gofmt_clean() {
	local files
	files="$(gofmt -l assets cmd internal)" || return 1
	if [[ -n "$files" ]]; then
		echo "not formatted (gofmt -w assets cmd internal):" >&2
		echo "$files" >&2
		return 1
	fi
}

# script_check <name> <script> <command...> runs a check that needs a script of this folder, or
# says that the script does not exist yet.
script_check() {
	local name="$1" script="$2"
	shift 2
	[[ -n "$failed" ]] && return
	if [[ ! -x "$root/scripts/$script" ]]; then
		echo "==> $name: skipped, scripts/$script does not exist yet"
		return
	fi
	check "$name" "$@"
}

check "gofmt" gofmt_clean
if [[ "$(uname -s)" == Darwin ]]; then
	# The Mac (docs/IMPLEMENTATION.md, M8 "The checks on the Mac"): vet and lint for both
	# systems, the tests for darwin; the Linux tests run in the Linux VM
	# (scripts/linux-vm-tests.sh).
	check "go vet (darwin)" go vet ./...
	check "go vet (linux)" env GOOS=linux go vet ./...
	check "golangci-lint (darwin)" "$heavy" -- golangci-lint run
	check "golangci-lint (linux)" "$heavy" -- GOOS=linux golangci-lint run
	check "golangci-lint (linux, tube_server)" "$heavy" -- GOOS=linux golangci-lint run --build-tags tube_server
	check "tests, race detector" "$heavy" -- GOMEMLIMIT=3GiB go test -race -p 2 ./...
	check "build without cgo" env CGO_ENABLED=0 go build ./...
	check "build without cgo (linux)" env CGO_ENABLED=0 GOOS=linux go build ./...
	check "tests without cgo" "$heavy" -- CGO_ENABLED=0 go test ./...
	script_check "error tags" error-tags.sh "$root/scripts/error-tags.sh" --untested
	echo "==> the Linux tests (the namespace, tube_server): not on the Mac; run scripts/linux-vm-tests.sh"
else
	check "go vet" go vet ./...
	# macOS from Linux (CLAUDE.md "Commands"): what builds there must go on building; its tests
	# run on the Mac.
	check "go vet (darwin)" env GOOS=darwin go vet ./...
	check "build (darwin)" env GOOS=darwin go build ./...
	check "golangci-lint" "$heavy" -- golangci-lint run
	check "golangci-lint (tube_server, tube_display)" "$heavy" -- golangci-lint run --build-tags tube_server,tube_display
	check "tests, race detector" "$heavy" -- GOMEMLIMIT=3GiB go test -race -p 2 ./...
	check "build without cgo" env CGO_ENABLED=0 go build ./...
	check "tests without cgo" "$heavy" -- CGO_ENABLED=0 go test ./...
	script_check "error tags" error-tags.sh "$root/scripts/error-tags.sh" --untested
	# The tests of gtube that open a real window run inside a headless compositor, never on the
	# desktop of the user.
	if command -v sway >/dev/null 2>&1 && command -v dbus-run-session >/dev/null 2>&1; then
		script_check "tests of gtube that open a window" headless.sh \
			"$heavy" -- "$root/scripts/headless.sh" -- go test -tags tube_display ./cmd/gtube/... ./internal/gui/...
	else
		echo "==> tests of gtube that open a window: skipped, sway is not installed (sudo dnf install sway grim dbus-daemon)"
	fi
	if [[ $server -eq 1 ]]; then
		script_check "tests against the real OpenVPN server" vpn-ns.sh \
			"$heavy" --alone -- "$root/scripts/vpn-ns.sh" -- go test -race -p 1 -tags tube_server ./...
		# gtube end to end: the real program in a window of the headless compositor, against the
		# real server, both inside the private namespace.
		if command -v sway >/dev/null 2>&1 && command -v dbus-run-session >/dev/null 2>&1; then
			script_check "gtube against the real OpenVPN server, in a window" vpn-ns.sh \
				"$heavy" --alone -- "$root/scripts/vpn-ns.sh" -- "$root/scripts/headless.sh" -- \
				go test -race -tags tube_server,tube_display ./cmd/gtube/...
		else
			echo "==> gtube against the real OpenVPN server, in a window: skipped, sway is not installed (sudo dnf install sway grim dbus-daemon)"
		fi
	else
		echo "==> tests against the real OpenVPN server: skipped, --no-server"
	fi
fi

if [[ -n "$failed" ]]; then
	echo "FAILED: $failed" >&2
	exit 1
fi
echo "all checks passed"
