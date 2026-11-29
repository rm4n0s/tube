#!/usr/bin/env bash
# linux-vm-tests.sh runs the Linux tests of Tube (the namespace, tube_server) from a Mac, in the
# Linux VM of docs/SPEC.md §19.13: mardp's test machine in UTM, which mardp's scripts/vm.sh drives
# through UTM's guest agent (TUBE_VM_SCRIPT names another script with the same commands).
#
#   scripts/linux-vm-tests.sh               every test
#   scripts/linux-vm-tests.sh --no-server   without the tests against the real OpenVPN server
#
# The VM has no Go. The test binaries are cross-built here for linux/arm64, one per package
# (go test -c, without cgo, so without the race detector), and copied into the VM with the source
# tree that they read (testdata, docs, scripts). There they run one package at a time, each in
# its own folder, as an ordinary user, tubetest, which the script makes when the VM does not have
# it and removes again. The tube_server binaries run as scripts/vpn-ns.sh runs them: in a private
# user and network namespace, with TUBE_NS=1, and with TUBE_TEST_BIN naming a tube built for the
# VM.
#
# The output of the tests comes back, is printed, and is kept in the folder that the script
# prints. The script leaves the VM as it found it: its files and its user go, and a VM that it
# started is stopped. Exit status: 0 when every test binary passed, 1 when one failed or the VM
# could not be used, 2 for a mistake in the arguments.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

server=1
for arg in "$@"; do
	case "$arg" in
	--no-server) server=0 ;;
	*)
		echo "usage: scripts/linux-vm-tests.sh [--no-server]" >&2
		exit 2
		;;
	esac
done

vm="${TUBE_VM_SCRIPT:-$root/../mardp/scripts/vm.sh}"
if [[ ! -x "$vm" ]]; then
	echo "linux-vm-tests.sh: $vm is not there; TUBE_VM_SCRIPT names the script that drives the VM" >&2
	exit 1
fi

# guest is the folder of the run inside the VM; user is the ordinary user that runs the tests.
guest=/var/tmp/tube-vm-tests
user=tubetest
module="$(go list -m)"
work="$(mktemp -d "${TMPDIR:-/tmp}/tube-linux-vm-tests.XXXXXX")"
pack="$work/pack"
mkdir -p "$pack/bin" "$pack/server" "$pack/tube"
echo "linux-vm-tests.sh: the files of this run are in $work"

# build <folder of the binaries> [go test flags...] cross-builds one test binary per package
# that has tests, and adds "<name> <package folder>" to the folder's list.
build() {
	local out="$1" pkg rel name
	shift
	: >"$out/list"
	for pkg in $(GOOS=linux GOARCH=arm64 go list "$@" ./...); do
		rel="${pkg#"$module"}"
		rel="${rel#/}"
		[[ -z "$rel" ]] && rel=.
		name="$(echo "$rel" | tr / _)"
		GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go test -c -ldflags='-s -w' "$@" -o "$out/$name.test" "$pkg" >/dev/null
		# A package without tests gives no binary.
		if [[ -f "$out/$name.test" ]]; then
			echo "$name $rel" >>"$out/list"
		fi
	done
}

echo "==> cross-building the tests for linux/arm64"
build "$pack/bin"
if [[ $server -eq 1 ]]; then
	build "$pack/server" -tags tube_server
	# tube has a folder of its own: TestEndToEnd counts every process whose command line has
	# the folder of the program as one that Tube left.
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -ldflags='-s -w' -o "$pack/tube/tube" ./cmd/tube
fi
# The source tree that the tests read: what git tracks and the new files it does not ignore.
# Without COPYFILE_DISABLE, macOS's tar adds ._ files, which break the tests that parse sources.
git ls-files -z --cached --others --exclude-standard | COPYFILE_DISABLE=1 tar --null -T - -czf "$pack/src.tgz"

# The script that runs the tests in the VM, as the user, from the folder of the run.
cat >"$pack/user.sh" <<'EOF'
#!/bin/sh
# run <folder of the binaries> [env NAME=value...]: every binary of the folder, in its package's
# folder; the server binaries in a private user and network namespace.
base="$(cd "$(dirname "$0")" && pwd)"
failed=0
run() {
	set=$1
	shift
	while read -r name dir; do
		echo "=== $set $name ($dir)"
		if [ "$set" = server ]; then
			(cd "$base/src/$dir" && env TUBE_NS=1 TUBE_TEST_BIN="$base/tube/tube" \
				unshare -Urn sh -c 'ip link set lo up && exec "$@"' sh "$base/$set/$name.test" -test.timeout 20m)
		else
			(cd "$base/src/$dir" && "$base/$set/$name.test" -test.timeout 10m)
		fi
		status=$?
		if [ $status -eq 0 ]; then
			echo "ok   $set $name"
		else
			echo "FAIL $set $name (status $status)"
			failed=1
		fi
	done <"$base/$set/list"
}
run bin
[ -s "$base/server/list" ] && run server
exit $failed
EOF

COPYFILE_DISABLE=1 tar -czf "$work/pack.tgz" -C "$pack" .
echo "==> the VM"
"$vm" start

# cleanup removes the run's files and its user from the VM and stops a VM that the script
# started; it runs however the script ends. vm.sh stop powers the VM off, so the removals are
# written to the VM's disk (sync) before it: btrfs loses what it had not written, and once
# kept the run's folder and the user's home while userdel, which syncs, had removed the user.
# Whatever is left fails the run.
cleanup() {
	local status=$?
	"$vm" sh "rm -rf $guest /var/tmp/tube-vm-tests.tgz; if [ -f /var/tmp/tube-vm-tests.user ]; then userdel -r $user; rm -rf /home/$user; rm -f /var/tmp/tube-vm-tests.user; fi; sync" >/dev/null 2>&1 || true
	local left
	left="$("$vm" sh "ls -d $guest /var/tmp/tube-vm-tests.tgz /var/tmp/tube-vm-tests.user 2>/dev/null; if ! id $user >/dev/null 2>&1 && [ -d /home/$user ]; then echo /home/$user; fi")" || true
	"$vm" stop || true
	if [[ -n "${left//[[:space:]]/}" ]]; then
		echo "linux-vm-tests.sh: left in the VM: $left" >&2
		status=1
	fi
	exit "$status"
}
trap cleanup EXIT

"$vm" push "$work/pack.tgz" /var/tmp/tube-vm-tests.tgz
# The tests run in the background of the VM, which the script asks every few seconds whether
# they have ended: a call of the guest agent is not meant to last for many minutes.
"$vm" sh "set -e
rm -rf $guest
mkdir -p $guest/src
tar -xzf /var/tmp/tube-vm-tests.tgz -C $guest
rm -f /var/tmp/tube-vm-tests.tgz
tar -xzf $guest/src.tgz -C $guest/src
# A home of the user without the user is what a VM that went down during a run kept.
if ! id $user >/dev/null 2>&1; then rm -rf /home/$user; useradd -m $user; touch /var/tmp/tube-vm-tests.user; sync; fi
chown -R $user: $guest
cd $guest
nohup sh -c 'runuser -u $user -- env HOME=/home/$user sh $guest/user.sh >$guest/output.txt 2>&1; echo \$? >$guest/status' >/dev/null 2>&1 &
"

echo "==> running the tests in the VM (as $user)"
deadline=$((SECONDS + 90 * 60))
until "$vm" exec test -f "$guest/status" >/dev/null 2>&1; do
	if [[ $SECONDS -gt $deadline ]]; then
		echo "linux-vm-tests.sh: the tests did not end within 90 minutes" >&2
		"$vm" pull "$guest/output.txt" "$work/output.txt" || true
		exit 1
	fi
	sleep 10
done
"$vm" pull "$guest/output.txt" "$work/output.txt"
"$vm" pull "$guest/status" "$work/status"
cat "$work/output.txt"
status="$(tr -d '[:space:]' <"$work/status")"
echo "linux-vm-tests.sh: the output is in $work/output.txt"
if [[ "$status" != 0 ]]; then
	echo "FAILED: the Linux tests in the VM" >&2
	exit 1
fi
echo "all Linux tests in the VM passed"
