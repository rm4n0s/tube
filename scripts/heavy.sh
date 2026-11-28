#!/usr/bin/env bash
# heavy.sh runs a heavy command (a full test run, the linter, a release build) in one of two slots that every agent on this
# machine shares, so that at most two heavy commands run at once (CLAUDE.md "Memory (OOM)"). With --alone it takes both slots
# and runs by itself: the tests against the real OpenVPN server.
#
#   scripts/heavy.sh -- GOMEMLIMIT=3GiB go test -race -p 2 ./...
#   scripts/heavy.sh --alone -- scripts/vpn-ns.sh -- go test -race -p 1 -tags tube_server ./...
#
# It waits for a free slot (printing once that it waits), runs the command, and exits with the command's status. The locks are
# flock(1) locks (on macOS, perl's flock) on files in $XDG_RUNTIME_DIR (or /tmp), released by the kernel when the command ends,
# also when it is killed.
# A third lock, the gate, keeps an --alone command from waiting for ever: it holds the gate while it waits for the two slots,
# and a command that is not alone takes a free slot only through the gate, so none starts while an --alone command waits.
set -euo pipefail

alone=0
while [[ $# -gt 0 ]]; do
	case "$1" in
	--alone) alone=1; shift ;;
	--) shift; break ;;
	*) break ;;
	esac
done
if [[ $# -eq 0 ]]; then
	echo "usage: scripts/heavy.sh [--alone] -- <command> [args...]" >&2
	exit 2
fi

dir="${XDG_RUNTIME_DIR:-/tmp}"

# macOS has no flock(1), and its bash (3.2) cannot open the locks as below: perl, which macOS
# has, takes the same locks with flock(2), in the same order, and starts the command with them
# held ($^F keeps them open across exec). Everything above this line is bash 3.2.
if ! command -v flock >/dev/null; then
	exec perl -MFcntl=:flock -e '
		$^F = 1000;
		my ($alone, $dir, @cmd) = @ARGV;
		sub lock_file { open(my $fh, ">", $_[0]) or die "heavy.sh: $_[0]: $!\n"; return $fh; }
		my $slot1 = lock_file("$dir/tube-heavy.1.lock");
		my $slot2 = lock_file("$dir/tube-heavy.2.lock");
		my $gate = lock_file("$dir/tube-heavy.gate.lock");
		if ($alone) {
			if (!flock($slot1, LOCK_EX | LOCK_NB) || !flock($slot2, LOCK_EX | LOCK_NB)) {
				flock($slot1, LOCK_UN);
				print STDERR "heavy.sh: waiting for both slots...\n";
				flock($gate, LOCK_EX);
				flock($slot1, LOCK_EX);
				flock($slot2, LOCK_EX);
			}
			close($gate);
		} else {
			my $waited = 0;
			while (1) {
				flock($gate, LOCK_SH);
				if (flock($slot1, LOCK_EX | LOCK_NB)) { close($slot2); close($gate); last; }
				if (flock($slot2, LOCK_EX | LOCK_NB)) { close($slot1); close($gate); last; }
				flock($gate, LOCK_UN);
				if (!$waited) { print STDERR "heavy.sh: waiting for a free slot...\n"; $waited = 1; }
				sleep 2;
			}
		}
		exec("env", @cmd) or die "heavy.sh: $cmd[0]: $!\n";
	' "$alone" "$dir" "$@"
fi

exec {slot1}>"$dir/tube-heavy.1.lock"
exec {slot2}>"$dir/tube-heavy.2.lock"
exec {gate}>"$dir/tube-heavy.gate.lock"

if [[ $alone -eq 1 ]]; then
	# The gate, then both slots, always in that order, holding nothing when it starts to wait (a slot that the quick try took
	# is given back first). A command that is not alone never waits while it holds a slot or the gate, so this cannot deadlock.
	if ! flock -n "$slot1" || ! flock -n "$slot2"; then
		flock -u "$slot1"
		echo "heavy.sh: waiting for both slots..." >&2
		flock -x "$gate"
		flock "$slot1"
		flock "$slot2"
	fi
	exec {gate}>&-
else
	waited=0
	while true; do
		# the gate is shared among the commands that are not alone and held only for the two tries
		flock -s "$gate"
		if flock -n "$slot1"; then
			exec {slot2}>&- {gate}>&-
			break
		fi
		if flock -n "$slot2"; then
			exec {slot1}>&- {gate}>&-
			break
		fi
		flock -u "$gate"
		if [[ $waited -eq 0 ]]; then
			echo "heavy.sh: waiting for a free slot..." >&2
			waited=1
		fi
		sleep 2
	done
fi

# env lets the command start with VAR=value assignments.
exec env "$@"
