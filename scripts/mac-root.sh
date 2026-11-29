#!/usr/bin/env bash
# Runs the root tests of macOS (docs/SPEC.md §19.13): builds the test binaries with the tag
# tube_mac_root as the user, runs them with sudo, and checks that nothing of the test helper is
# left (its launchd label, its groups, the rules of its anchors).
#
#   scripts/mac-root.sh [-run <regexp>]
#
# Run it yourself, in a terminal where you can type your password for sudo: an agent never types
# it (CLAUDE.md "Security"). The tests make utun devices and rules of pf only through the test
# helper of §19.13 (label io.github.rm4n0s.tube.test, groups _tubetest1 and _tubetest2, anchors
# com.apple/tubetest.<n>) and remove all of it.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

if [[ "$(uname -s)" != Darwin ]]; then
	echo "mac-root.sh: the root tests are macOS's" >&2
	exit 2
fi
if [[ "$EUID" -eq 0 ]]; then
	echo "mac-root.sh: run it as yourself; it asks sudo for the tests only" >&2
	exit 2
fi
run=()
if [[ $# -gt 0 ]]; then
	if [[ $# -ne 2 || "$1" != -run ]]; then
		echo "usage: scripts/mac-root.sh [-run <regexp>]" >&2
		exit 2
	fi
	run=(-test.run "$2")
fi

# The packages that have root tests.
packages=(./internal/core/helper ./cmd/tube)

out="$(mktemp -d "${TMPDIR:-/tmp}/tube-mac-root.XXXXXX")"
trap 'rm -rf "$out"' EXIT

for p in "${packages[@]}"; do
	echo "== building the root tests of $p"
	go test -c -tags tube_mac_root -o "$out/$(basename "$p").test" "$p"
done

failed=0
for p in "${packages[@]}"; do
	bin="$out/$(basename "$p").test"
	echo "== running the root tests of $p (sudo)"
	args=(-test.v -test.count=1 -test.timeout=5m)
	if [[ ${#run[@]} -gt 0 ]]; then
		args+=("${run[@]}")
	elif [[ "$p" == ./cmd/tube ]]; then
		# Only its root tests: the others are the user's, in the plain go test.
		args+=(-test.run AsRoot)
	fi
	# Each test binary runs in its package's folder, as go test runs it.
	if ! (cd "$p" && sudo "$bin" "${args[@]}"); then
		failed=1
	fi
done

echo "== checking that nothing of the test helper is left"
left=0
if launchctl print system/io.github.rm4n0s.tube.test >/dev/null 2>&1; then
	echo "left: launchd has io.github.rm4n0s.tube.test" >&2
	left=1
fi
for g in _tubetest1 _tubetest2; do
	if dscl . -read "/Groups/$g" >/dev/null 2>&1; then
		echo "left: the group $g" >&2
		left=1
	fi
done
for n in 1 2 9; do
	rules="$(sudo pfctl -a "com.apple/tubetest.$n" -s rules 2>/dev/null)"
	if [[ -n "$rules" ]]; then
		echo "left: the rules of com.apple/tubetest.$n:" >&2
		echo "$rules" >&2
		left=1
	fi
done
if pgrep -f 'tube-helper --config /private/tmp/tt' >/dev/null; then
	echo "left: a test helper runs" >&2
	left=1
fi

if [[ "$failed" -ne 0 || "$left" -ne 0 ]]; then
	echo "mac-root.sh: FAILED" >&2
	exit 1
fi
echo "mac-root.sh: passed"
