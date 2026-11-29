#!/usr/bin/env bash
# mac-vm-server.sh starts and stops the OpenVPN server of the macOS test against a real server
# (docs/SPEC.md §19.13): it runs in the Linux VM of UTM, mardp's test machine, which mardp's
# scripts/vm.sh drives (TUBE_VM_SCRIPT names another script with the same commands).
#
#   scripts/mac-vm-server.sh start          prints the folder of the run
#   scripts/mac-vm-server.sh stop <folder>
#
# start makes the keys and the client's profile (TestMacVMPrepare of cmd/tube), and starts
# openvpn, a DNS server (dnsmasq, on the server's tunnel address) and the HTTP server of
# scripts/testdata/vm in the VM, on ports that nothing there uses, which it opens in the VM's
# firewall for the run only. The folder has the profile, test.ovpn, and the file env, which
# scripts/mac-root.sh --vm <folder> gives the root test. stop ends all of it in the VM, closes the
# ports, removes the files there and the folder here, and stops a VM that start started.
#
# It runs as you, not as root. The Mac reaches the VM only when the app that runs the test has
# macOS's Local Network permission. Exit status: 0 on success, 1 on a failure, 2 for a mistake in
# the arguments.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

usage() {
	echo "usage: scripts/mac-vm-server.sh start | stop <folder>" >&2
	exit 2
}

vm="${TUBE_VM_SCRIPT:-$root/../mardp/scripts/vm.sh}"
if [[ ! -x "$vm" ]]; then
	echo "mac-vm-server.sh: $vm is not there; TUBE_VM_SCRIPT names the script that drives the VM" >&2
	exit 1
fi
# guestdir is the folder of the run in the VM.
guestdir=/var/tmp/tube-mac-vm

# stop_vm ends everything of the run in the VM (its processes, its ports, its files) and stops
# the VM when vm.sh started it. vm.sh stop powers the VM off, so the removals are written to the
# VM's disk (sync) before it: btrfs loses what it had not written.
stop_vm() {
	"$vm" sh "for f in openvpn dnsmasq http; do [ -f $guestdir/\$f.pid ] && kill \$(cat $guestdir/\$f.pid) 2>/dev/null; done
sleep 1
if [ -f $guestdir/ports ]; then for port in \$(cat $guestdir/ports); do firewall-cmd -q --remove-port=\$port; done; fi
rm -rf $guestdir /var/tmp/tube-mac-vm.tgz
sync" || true
	# What is left, asked in a call of its own; the brackets keep pgrep from finding the shell
	# that runs it, whose command line has the pattern too.
	local left
	left="$("$vm" sh "[ -e $guestdir ] && echo $guestdir
pgrep -af '[o]penvpn --daemon tube-mac-vm|[a]nswer-from.py|[d]nsmasq --conf-file=/dev/null'
firewall-cmd --list-ports")" || true
	"$vm" stop || true
	if [[ -n "${left//[[:space:]]/}" ]]; then
		echo "mac-vm-server.sh: left in the VM: $left" >&2
		return 1
	fi
}

case "${1:-}" in
start)
	[[ $# -eq 1 ]] || usage
	dir="$(mktemp -d "${TMPDIR:-/tmp}/tube-mac-vm.XXXXXX")"
	ok=0
	trap '[[ $ok -eq 1 ]] || { stop_vm >/dev/null 2>&1 || true; rm -rf "$dir"; }' EXIT
	"$vm" start >&2
	guest="$("$vm" address)"
	host="$("$vm" host-address)"
	# Two ports of the VM that nothing uses: OpenVPN's (UDP) and the HTTP server's (TCP).
	used="$("$vm" exec ss -Hlntu)"
	while :; do
		ovpn=$((20000 + RANDOM % 20000))
		http=$((ovpn + 1))
		if ! grep -Eq ":($ovpn|$http)[[:space:]]" <<<"$used"; then
			break
		fi
	done
	TUBE_VM_PREPARE="$dir" TUBE_VM_REMOTE="$guest $ovpn" \
		go test -tags 'tube_mac_root tube_mac_vm' -run '^TestMacVMPrepare$' -count=1 ./cmd/tube >&2
	cp scripts/testdata/vm/answer-from.py "$dir/server/"
	COPYFILE_DISABLE=1 tar -czf "$dir/server.tgz" -C "$dir/server" .
	"$vm" push "$dir/server.tgz" /var/tmp/tube-mac-vm.tgz
	echo "mac-vm-server.sh: openvpn, dnsmasq and the HTTP server in the VM ($guest, ports $ovpn/udp and $http/tcp)" >&2
	"$vm" sh "set -e
g=$guestdir
rm -rf \$g
mkdir -m 700 \$g
tar -xzf /var/tmp/tube-mac-vm.tgz -C \$g
rm -f /var/tmp/tube-mac-vm.tgz
echo '$ovpn/udp $http/tcp 53/udp' >\$g/ports
for port in \$(cat \$g/ports); do firewall-cmd -q --add-port=\$port; done
openvpn --daemon tube-mac-vm --writepid \$g/openvpn.pid --log \$g/openvpn.log --mode server --tls-server --dev tubevm0 --dev-type tun --topology subnet --server 10.8.0.0 255.255.255.0 --proto udp --local $guest --port $ovpn --ca \$g/ca.crt --cert \$g/server.crt --key \$g/server.key --dh none --keepalive 1 4 --verb 4 --disable-dco --push 'dhcp-option DNS 10.8.0.1'
i=0
until grep -q 'Initialization Sequence Completed' \$g/openvpn.log 2>/dev/null; do
	i=\$((i + 1))
	if [ \$i -gt 100 ]; then cat \$g/openvpn.log; exit 1; fi
	sleep 0.2
done
dnsmasq --conf-file=/dev/null --pid-file=\$g/dnsmasq.pid --listen-address=10.8.0.1 --bind-interfaces --no-resolv --no-hosts --address=/tube-vm-test.example/10.8.0.1 --log-queries --log-facility=\$g/dnsmasq.log
nohup python3 -I \$g/answer-from.py $http >\$g/http.log 2>&1 &
echo \$! >\$g/http.pid
" >&2
	printf 'TUBE_VM_GUEST=%s\nTUBE_VM_HOST=%s\nTUBE_VM_HTTP=%s\n' "$guest" "$host" "$http" >"$dir/env"
	ok=1
	echo "$dir"
	;;
stop)
	[[ $# -eq 2 ]] || usage
	dir="$2"
	echo "== what the VM's servers saw" >&2
	"$vm" sh "tail -n 30 $guestdir/openvpn.log; cat $guestdir/dnsmasq.log $guestdir/http.log" >&2 || true
	status=0
	stop_vm >&2 || status=1
	if [[ -f "$dir/env" ]]; then
		rm -rf "$dir"
	fi
	if [[ $status -ne 0 ]]; then
		exit 1
	fi
	;;
*) usage ;;
esac
