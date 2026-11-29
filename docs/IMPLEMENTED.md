# Tube: Implemented steps

The log of the finished steps of `docs/IMPLEMENTATION.md`, in order (its rule 11).

## Step 0.1: The module and the checks
- Date: 2026-11-25
- What was done: the Go module (`github.com/rm4n0s/tube`, Go 1.27.3); `internal/app/version.go` (`devVersion`, `Version`, the value of a release build); `cmd/tube` with `--version` and "not implemented yet" (status 125); `.golangci.yml`; `scripts/heavy.sh` and `scripts/checks.sh`; a first `README.md`.
- Checks: `scripts/checks.sh` passed (the error tags and the tests against the real server are skipped: their scripts come with steps 0.2 and 1.4)
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec: none

## Step 0.2: The architecture tests and the error-tag tool
- Date: 2026-11-25
- What was done: `internal/archtest` (adapted from Cave's): `CheckBoundaries` for the rules 1 to 6 and 8 to 11 of SPEC §4.2 with a fixture tree that breaks each of them, and `ScanTags` with the `errortags` command and `scripts/error-tags.sh` for rule 7; `internal/core/errtest.Route`, the assertion of a route that tests use; `docs/ERROR-TAGS-UNTESTED.md` (empty); `github.com/rm4n0s/errors` v0.2.0.
- Checks: `scripts/checks.sh` passed (the tests against the real server are skipped: their script comes with step 1.4)
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec: SPEC §4.2 got four more rules, which CLAUDE.md asks for and Cave checks too: no `import "C"` (8), the allowed dependencies of `go.mod` (9), no invisible characters in the source (10), `InsecureSkipVerify` only in tests (11). Rule 1 also keeps `internal/core` from importing `internal/app`; rule 5 lets the packages that only tests use (`vpntest`, `nstest`) start programs; rule 7 counts a Tag as asserted the way Cave's tool does. A Tag of an exception that does not exist is not an error (only an exception without a reason is).

## Step 0.3: Storage, clock, sanitize and logging
- Date: 2026-11-25
- What was done: `internal/core/storage` (the folders of SPEC §5 from the environment, `EnsureDir` with mode 0700 whatever the umask, `NewTempDir`, atomic writes with mode 0600, `ReadFile` with a limit) and `storage/storagetest.Isolate`; `clock` (system and fake); `sanitize.Display` and the new `sanitize.HostName`; `logging` (JSON lines, mode 0600, rotation at 1 MiB, an existing log narrowed to 0600); `scripts/isolated.sh`. Taken from Cave and changed for Tube: no instance lock, no Windows code, no `ParseLevel`.
- Checks: `scripts/checks.sh` passed (the tests against the real server are skipped: their script comes with step 1.4). `scripts/isolated.sh` was run by hand: `TUBE_CONFIG_DIR` is a folder of mode `drwx------` under `/tmp/tube-iso.*`, which is gone afterwards; `sh -c 'exit 7'` gives 7; a missing `--` gives 64; a fixture folder that does not exist gives 64.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec: `EnsureDir` makes each missing folder itself (`os.Mkdir`, then `Chmod` to 0700) instead of `os.MkdirAll`: with a umask of 0777 the parents that `MkdirAll` makes have mode 000 and cannot hold the next folder. This adds the Tags `StorageDirStatFailed` (a link to nothing at the folder's path) and `StorageNotADir` (a file at the folder's path), each with its test. Only the folders that `EnsureDir` makes and the folder itself are set to 0700; an existing parent keeps its mode.

## Step 1.1: The store of profiles
- Date: 2026-11-25
- What was done: `internal/core/profiles`: `Load` (the parser of gopenvpn-conn over an `os.Root`, recording the files a profile names and keeping the limits of 16 files of 1 MiB), `Store` with `Add` (parse, copy, parse the copy, write `meta.json` last), `List`, `Get`, `Rename`, `SetUsername`, `SetDNS`, `MarkUsed`, `Delete`, `CleanName`, `ParseDNS`, and `ProblemOf` for the parser's errors; `profiles/profilestest` (a CA, server and client certificates with ECDSA P-256 keys, and client profiles, made at test time); gopenvpn-conn v1.0.1.
- Checks: `scripts/checks.sh` passed (the tests against the real server are skipped: their script comes with step 1.4)
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - `Add` does not make the path absolute, so there is no `ProfilePathInvalid`: a relative path works as it is (`os.OpenRoot` takes a relative folder). An empty path is `ProfilePathEmpty`.
  - There is no `ProfileMetaReadFailed`: a `meta.json` that cannot be read is the error of `storage.ReadFile`, returned untouched (trap 4). A `meta.json` of another version is `ProfileMetaNewer`, apart from `ProfileMetaInvalid` (one Tag, one place).
  - More Tags than the plan names, each with its test: `ProfileStatFailed` (the folder of a profile cannot be looked into), `ProfileCopyFolderOpenFailed` (the original's folder is gone before the copy). `ProfileMetaEncodeFailed` and `ProfileRandomFailed` cannot happen and are in `docs/ERROR-TAGS-UNTESTED.md`.
  - An id is 16 lowercase hexadecimal characters; capitals are refused. `List` skips entries of the store's folder that are not folders with such a name. `ErrNotFound` matches `ProfileNotFound` with `errors.Is`.
  - The test of the file limit uses 17 `ca` options (the parser lets `ca` repeat, and each names a file), so the real limit is tested, not a lowered one.
  - `Store` has an unexported hook, `afterLoad`, that the tests use to change the original between the parse and the copy.

## Step 1.2: Editing a profile, and profiles that name scripts
- Date: 2026-11-25
- What was done: `Store.Text` and `Store.ReplaceText`; `Store.Add` takes `AddOptions{WithoutScripts}` and refuses a profile that runs scripts with `ProfileRunsScripts` (metadata `"options"`), or stores it with each script line turned into `# tube: disabled: <the line>`; `withoutScripts`, which reads the profile once and parses its text again after each line it disables (16 at most); `loadWith`, which parses a text given in memory with the files of the folder.
- Checks: `scripts/checks.sh` passed (the tests against the real server are skipped: their script comes with step 1.4)
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - `ReplaceText` parses the new text in memory with `loadWith`, then writes it with `storage.WriteFileAtomic`. No candidate file, no rename, so no `ProfileTextReplaceFailed`: an atomic write already leaves the old text when it fails.
  - `Add` reads the profile's text once (in `withoutScripts`) and stores that text, so a change of the original after the parse does not reach the store. Reading the profile is now Tube's own error (`ProfileUnreadable`, `ProfileFolderUnreadable`), not the parser's. The test of step 1.1 that changed the original before the copy now damages a named file, which the parse of the copy still catches.
  - `Text` and `ReplaceText` refuse a broken profile (`ProfileBroken`), as SPEC §6.1 says a broken profile can only be deleted.
  - The names of the disabled options are given once each (two `up` lines give `up` once).

## Step 1.3: The tunnel
- Date: 2026-11-25
- What was done: `internal/core/vpn`: `Dial` (parses the stored profile, gives it the credentials, connects with gopenvpn-conn), the `Tunnel` interface and the real tunnel, `Network` and `NetworkFromState` (at most one address of each family, IPv4 first; the MTU from 576 to 65535; at most 8 DNS servers and 6 search domains, only host names), `KindOf` for the errors of a connection. `vpn/vpntest.Tunnel`, a tunnel in memory with `Deliver`, `Written`, `Fail`, `OnWrite`, deadlines and the MTU check.
- Checks: `scripts/checks.sh` passed (the tests against the real server are skipped: their script comes with step 1.4)
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec: the tests of a server that does not answer use a UDP socket of the loopback that is bound and never answers, instead of a port where nothing listens: a closed port answers with an ICMP refusal at once, so a cancel after 100 ms would come too late to be tested. The test of the cancel shows that gopenvpn-conn's error carries `context.Canceled`, so `KindOf` needs nothing more.

## Step 1.4: The real server in tests
- Date: 2026-11-25
- What was done: `scripts/vpn-ns.sh` (a private user and network namespace with its loopback up, `TUBE_NS=1`); `vpn/vpntest.StartServer` (tag `tube_server`): a real `openvpn` server on the loopback of the namespace with keys of `profilestest`, pushed DNS and search domain, an optional user name and password checked by a script of the test, optional IPv6, `Stop` and `Start`, and a client profile for it; `internal/core/packettest` (ICMP echo requests and replies for IPv4 and IPv6, built by hand); the tests that dial the real server with `vpn.Dial` and ping it through the tunnel over UDP, TCP and IPv6, and with a right and a wrong password.
- Checks: `scripts/checks.sh` passed, with the tests against the real server (OpenVPN 2.7 of the machine). `pgrep -a openvpn` shows nothing afterwards.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - The server tests run one package at a time (`go test -p 1`, in `scripts/checks.sh`, `CLAUDE.md` and rule 10): every server uses 10.8.0.0/24, and two servers of two packages at once would share the namespace's routes, so the kernel could send one server's replies to the other's device.
  - `scripts/checks.sh` also lints with `--build-tags tube_server`, so the files of the server tests are linted too.
  - `packettest` has the IPv6 echo and the reading functions (`Src`, `Dst`, `Version`) now, which step 2.3 would have added: the IPv6 test of this step needed them.
  - The test of `vpn` that uses the server is in the external package `vpn_test`: `vpntest` imports `vpn`.
  - `Server.Running` was added, for the test of `Stop` and `Start`.

## Step 2.1: Netlink
- Date: 2026-11-25
- What was done: `internal/core/netlink` (Linux only): `Open`, `LinkUp`, `SetMTU`, `AddAddr` (IPv6 without duplicate address detection), `DelAddr`, `AddDefaultRoute` (a route that exists is not an error), `Links`, `LinkIndex`, `Addrs`, `Routes`, over one socket of rtnetlink, with the messages built by hand in the machine's byte order; `internal/core/nstest` (`Main`, `Run`, `Require`): a function of a test run in a new user and network namespace as uid 0; `golang.org/x/sys` is a direct dependency.
- Checks: `scripts/checks.sh` passed, with the tests against the real server. The tests of `netlink` and `nstest` also passed three times in a row under the race detector.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - One private function, `roundTrip`, does the exchange of both `do` (an acknowledged request) and `dump`, so that each Tag is created in one place; the plan's `ack(messages, seq)` is `ackErrno(message)`, which reads the code of one `NLMSG_ERROR` message.
  - More Tags, each tested: `NetlinkAddressInvalid` (a prefix that is not valid or has a zone) and `NetlinkFamilyInvalid` (a default route of a family that is neither IPv4 nor IPv6). `NetlinkSocketFailed` and `NetlinkBindFailed` cannot be caused and are in `docs/ERROR-TAGS-UNTESTED.md`. `NetlinkReceiveFailed` and `NetlinkParseFailed` are tested through an unexported hook that replaces the read of the socket.
  - Two bugs were found by the tests and fixed: a dump that took more than one read kept messages pointing into a buffer that the next read overwrote (the IPv4 address came back as `/0`); an answer shorter than a netlink header made `roundTrip` read for ever (now `NetlinkParseFailed`).

## Step 2.2: The keeper and the TUN device
- Date: 2026-11-25
- What was done: `internal/core/sandbox`: the messages between Tube and the keeper (JSON, one per packet of a `SOCK_SEQPACKET` socket pair, a descriptor with `SCM_RIGHTS`); `openTun`; the keeper (`KeeperMain`, `IsKeeper`), which makes its mounts private, makes `tube0`, sends its descriptor with `ready` and serves until the socket closes; `Start`, `Device`, `Close` and `Check` on Tube's side, starting `/proc/self/exe` as `tube-keeper` in new user, network and mount namespaces; `cmd/tube` runs the keeper when it is started as one.
- Checks: `scripts/checks.sh` passed, with the tests against the real server. The sandbox tests also passed twice under the race detector. No keeper is left after the tests.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - More Tags than the plan names, each tested: `SandboxStartCancelled`, `SandboxDeadlineFailed` (a receive on a socket that this side closed), `SandboxMessageTooLarge`, `SandboxSendFailed`, `SandboxProtocolError`, `SandboxKeeperExit`. Five that cannot be caused are in `docs/ERROR-TAGS-UNTESTED.md` with their reasons.
  - `message` has only the fields this step uses; steps 2.3 to 2.5 add theirs. A descriptor that comes with a message is made close-on-exec and non-blocking inside `receive`, so a descriptor that cannot be is a message that cannot be read (`SandboxMessageInvalid`), not one more Tag.
  - The test binary also plays three misbehaving keepers (chosen by `TUBE_FAKE_KEEPER`), to test `SandboxProtocolError`, `SandboxKeeperFailed` and `SandboxKeeperExit`.
  - `Close` does its work in a named method, `close`: under the race detector the closure's frame is named `Close.1`, not `Close.func1`, and the route test broke. Trap 3 of `docs/IMPLEMENTATION.md` now says this.

## Step 2.3: Addresses, routes and the application
- Date: 2026-11-25
- What was done: the keeper configures the namespace (`configure.go`: the loopback, IPv6 off on `tube0` without an IPv6 address, the MTU and the addresses, a default route for each family, `ping_group_range`) over one netlink socket, and answers `configure` at any time; it starts the application on `run` in a nested user namespace as the user's own uid and gid, and sends `exited` with the code or the signal. Tube's side: `Configure`, `Run`, `Wait` and `ExitStatus`, with one reader goroutine that hands the keeper's answers to the request in flight. `sandboxtest`: the `Peer` that plays the VPN on the device, and the probe `report`.
- Checks: `scripts/checks.sh` passed, with the tests against the real server (the tests of `sandbox` pass inside `scripts/vpn-ns.sh` too). No keeper or application is left after the tests.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - `receive` has no deadline any more: on Tube's side one goroutine reads every message of the keeper, and the wait for an answer (`Sandbox.exchange`) has the step's timeout, so `SandboxKeeperSilent` is created there; `SandboxDeadlineFailed` is gone. Messages carry a sequence number (`seq`), which the keeper puts into its answer, so that a late answer is never taken for the answer to a later request.
  - A `failed` message carries the route of the keeper's error, which Tube puts into the metadata `keeper_route`: the tests assert the keeper's routes through it (`keeper.startApp.KeeperAppNotFound`, ...).
  - More Tags, each tested: `SandboxCancelled` (the context ended while Tube waited for an answer), `KeeperNoApplication` (a `run` to a keeper started only as a check). `KeeperAppStartFailed` is tested with a `run` of a uid that cannot be mapped.
  - `writeSetting` opens the existing file of the setting: `os.WriteFile` would have created a file that does not exist, and the test of a missing file found it.
  - Until step 2.5, the keeper kills the application with SIGKILL when the socket closes (step 2.5 makes it SIGTERM, then SIGKILL after the kill delay): no application is left behind in the meantime.
  - `packettest` had what this step needed already (step 1.4). Tests that the plan does not name: `TestRunWithoutAnApplication`, `TestRunRefusesBadIDs`, `TestAppCannotStart` (the first part of step 2.5's tests of "not found" and "not executable", which the new Tags needed), `TestWriteSetting`, `TestCancelled`, `TestKeeperLost`, `TestALateAnswerIsDropped`.

## Step 2.4: The names
- Date: 2026-11-25
- What was done: `ResolvConf` (at most 3 servers, 6 valid search domains, `options edns0`, a comment when there is no server); the keeper's `dnsFiles`, which on the first `configure` follows `/etc/resolv.conf` by hand, covers `/run/systemd/resolve`, `/run/nscd`, `/var/run/nscd` and `/run/avahi-daemon` with an empty `tmpfs`, and on every `configure` writes the file into the covered folder or into a file of the keeper's folder that is bind-mounted over it (rewritten in place later); `Configure` returns the warnings. `dnstest` (`Query`, `Question`, `Answer`), `packettest.UDP4` and `ParseUDP4`, `Peer.AnswerDNS`, and the probes `lookup` and `files`.
- Checks: `scripts/checks.sh` passed, with the tests against the real server. `getent hosts` inside the namespace gets its answer from the peer, through the device.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - `Options.TempDir` reaches the keeper as `TUBE_KEEPER_TMP`. `Start` removes every `TUBE_KEEPER_*` variable from the environment it is given, and the keeper removes them from the application's: the user's environment cannot steer the keeper, and the application does not see them.
  - An unexported option, `resolvConf`, gives the keeper another file in place of `/etc/resolv.conf` (`TUBE_KEEPER_RESOLV`), so that a machine with a plain file is tested here too (`TestResolvConfMountedOverAFile`), and a machine with none (`TestNoResolvConf`).
  - More Tags, each tested: `KeeperResolvLinkFailed` (a loop of links), `KeeperNoTempDir` (a file must be mounted and `Options.TempDir` is empty).
  - `writeResolv` writes with `os.WriteFile`, which truncates and writes the same file, so the bind-mounted file keeps its inode (trap 16).
  - The tests of `dnstest` compare the bytes with ones written by hand: `golang.org/x/net/dns/dnsmessage` is not an allowed dependency.

## Step 2.5: Signals and the ways an application ends
- Date: 2026-11-25
- What was done: the keeper catches SIGINT and SIGQUIT and drops them, passes SIGTERM and SIGHUP on to the application, sends the signal of a `signal` message, and when the socket closes ends the application with SIGTERM and, after the kill delay, SIGKILL. `Sandbox.Signal`; `Options.Terminal` (the application leads a new session on its own terminal); `LookPath` and `ExitCodeOf`; `internal/core/pty` (`Open`, `SetSize`); the probes `stubborn` and `sigint`.
- Checks: `scripts/checks.sh` passed, with the tests against the real server (the tests of `sandbox` and `pty` pass inside `scripts/vpn-ns.sh` too). After every test of the signals, no child of the test process is left.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - `LookPath` of a name with a slash only makes it absolute (`filepath.Abs`): `exec.LookPath` would refuse a file that cannot be executed as "not found" (127), and the shell's answer for it is 126, which the keeper gives (`SandboxAppNotExecutable`). A name found in a relative folder of `PATH` (`exec.ErrDot`) is not found. The cause of `SandboxLookPathFailed` is not kept: its text has the name as it is.
  - `pty.SetSize` reaches the descriptor through `SyscallConn`, so that the master side stays non-blocking and keeps its deadlines (`File.Fd` would make it blocking); a test asserts it.
  - `PtyNonblockFailed` is one more Tag. The Tags of `pty.Open` cannot be caused and are in `docs/ERROR-TAGS-UNTESTED.md`.
  - Tests that the plan does not name: `TestSigtermToTheKeeperIsPassedOn` (SIGHUP to the keeper reaches the application), `TestSetSizeFails`; `TestAppCannotStart` (step 2.3) checks `ExitCodeOf` too. `TestTheKeeperSurvivesCtrlC` sends SIGQUIT as well as SIGINT.

## Step 2.6: The pump
- Date: 2026-11-25
- What was done: `internal/core/pump`: two goroutines move packets between the device and the tunnel; a packet that the tunnel refuses for its size or that the device refuses (`EINVAL`, `EIO`, `ENOBUFS`, `EAGAIN`) is dropped and counted; a failure of the tunnel ends the pump with the tunnel's error, untouched, and a failure of the device with `PumpDeviceReadFailed` or `PumpDeviceWriteFailed`; `Stop` interrupts both reads with a deadline in the past, waits, and clears the deadlines so that the device and the tunnel can be used again; the counters can be read while it runs.
- Checks: `scripts/checks.sh` passed, with the tests against the real server. The tests of `pump` also passed three times in a row under the race detector.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - `Counters` has a named type for each way, `Traffic{Packets, Bytes}`, instead of an anonymous struct, so that tests and callers can write the values.
  - The fake device of the tests is a `vpntest.Tunnel` (it has the queue, the failures and the deadline that a device needs) with a `Write` that can be made to fail.
  - `Err` keeps the error of a pump that ended by itself after `Stop` is called; it is nil when `Stop` ended the pump.

## Step 2.7: The session
- Date: 2026-11-25
- What was done: `internal/core/session`: `Start` makes the temporary folder and the namespace (with `TUBE=1`, `TUBE_PROFILE`, `MOZ_NO_REMOTE=1` and the extra variables, each replacing one of the same name), configures it, writes the warnings as lines, starts the pump and the application, and undoes everything (and closes the tunnel) when a step fails; a watcher writes a line when the VPN connection ends while the application runs, with a reason made from the kind of the error; `Wait` cleans up and returns the exit status; `Signal`. The probes `ping-twice` and `linger`.
- Checks: `scripts/checks.sh` passed, with the tests against the real server: a ping through a real OpenVPN server, the session and the namespace works over IPv4 and IPv6.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - The two tests against the real server are one table test, `TestThroughARealServer` (IPv4 and IPv6).
  - The probes that talk to their test through files get the names of the files from `sandboxtest.ReadyFileVar`, `GoFileVar` and `OutFileVar`; `linger` writes `ready <pid>`, so that the test finds the application and, through `/proc/<pid>/stat`, the keeper, and waits for both to be gone.
  - A `Session.Signal` that does not reach the application is logged at the debug level.
  - `TestReason` checks the words of the line about the end of the VPN.

## Step 3.1: Connecting and explaining
- Date: 2026-11-25
- What was done: `app.App`: `Open` (the folders, the log with `tube started`, the store), `Close`, `Target`, `FindProfile` (the exact name, else the only one equal without case; not found, ambiguous, broken), `Connect` (the dial, then `MarkUsed` and, with `remember`, the user name; a failure is logged as `connect failed`), `Run` (`LookPath`, `session.Start`, `Wait`, with `run started` and `run ended` in the log), `Signal`. `app.Explain` and `app.ExitCode`.
- Checks: `scripts/checks.sh` passed, with the tests against the real server: a ping through the real server from `App.Run`, a remembered user name, and the sentence of a wrong password.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - The rows of `TestExplain` for the parser's problems and for the kinds of a failure of a connection are errors with the library's Tag strings (`"UnsupportedOption"`, `"AuthFailed"`, ...) written in the test: `internal/app` may not import gopenvpn-conn, in tests too (SPEC §4.2 rule 3). One row is a real profile that the parser refuses (`comp-lzo`), and the name that is taken is a real `Rename`.
  - `ProblemSyntax` without a line says `The profile cannot be read: a mistake.`; `sandbox.TagAppNotFound` (which has no name) says `The program was not found.`
  - The profiles `HOME` and `home` of `TestFindProfile` are made by writing the name into `meta.json` by hand: the store refuses two names that differ only by case.
  - `Run` returns an exit status with its error too (125, or 127/126 for an application that is not found or cannot be executed), so that the caller does not need `ExitCode` for these; `TestConnectNeedsCredentials` also checks that a password given to a server that does not answer stays out of the log, and that a failed connect changes nothing of the profile.

## Step 3.2: `tube --profile`
- Date: 2026-11-25
- What was done: the command line of SPEC §11 (`flags.go`, `usage.go`); the credentials from `--auth-file` (mode 0600 or narrower, two lines) or asked on `/dev/tty` with the echo off (`password.go`); `run` in `main.go`: the options, the early `LookPath`, `sandbox.Check`, `app.Open`, `--profile` (find, credentials, a connect that SIGINT, SIGTERM and SIGHUP cancel with status 130), and the run, during which SIGINT and SIGQUIT are caught and dropped and SIGTERM and SIGHUP are passed on to the application. Every message of Tube is one line on standard error that starts with `tube: `. `vpntest.StartDNS`. `docs/MANUAL-CHECKS.md`.
- Checks: `scripts/checks.sh` passed, with the tests against the real server: the built `tube` pings through a real OpenVPN server, ends with the application's status, finds names through the VPN with `getent`, refuses a wrong password with the sentence of `AuthFailed`, ends with 127 before connecting when the application is not there, and ends with 143 on SIGTERM with nothing left.
- Proofs: none
- Manual checks: pending, see docs/MANUAL-CHECKS.md
- Differences from the plan or the spec:
  - The echo of the terminal is switched off before `Password: ` is written, so that nothing typed after the prompt is ever echoed; the test types each answer only after its prompt is shown, as a user does.
  - More Tags, each tested: `TubeTerminalWriteFailed` (a prompt cannot be written) and `TubeTerminalLineTooLong` (more than 4 KiB without a new line); `TubeTerminalReadFailed` is a read that fails otherwise. `openTerminal` takes the path of the terminal, so that `TubeNoTerminal` is tested.
  - The hint after a mistake in the arguments is a line of Tube too: `tube: Try 'tube --help'.`
  - The end-to-end tests are subtests of one `TestEndToEnd`, which builds the binary once into its temporary folder; the last subtest checks that no process with that folder in its command line is left.
  - `App.Signal` keeps a signal that comes while the application is being started (after the line `connected`, before the App holds the session) and passes it on as soon as the session exists: the end-to-end test of SIGTERM found the gap.
  - The manual check of this step needs a profile in the store, which only the TUI (step 5.3) can add for a user.

## Step 4.1: Connect again
- Date: 2026-11-25
- What was done: the session's watcher became a controller (`reconnect.go`): one goroutine that owns the tunnel and the pump and selects over the end of the pump, the end of a wait, the result of a redial and the end of the application. When the tunnel fails it says so, waits 1, 2, 4, 8, 15 and then 30 seconds on the session's clock, calls `Options.Redial`, configures the namespace for the new tunnel and starts a new pump (`tube: connected again`); a refused login stops the tries; the end of the application cuts a wait short and cancels a redial in flight (a tunnel that it still returns is closed). `App.Run` gives the session a `Redial` that dials the same profile again with the credentials of `Connect`, which the App keeps in memory until `Close`.
- Checks: `scripts/checks.sh` passed, with the tests against the real server: under `tube --profile test ping -i 1 -c 25`, the real server stops and starts again three seconds later, and the replies come back through the new connection.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - The probe `ping-twice` of step 2.7 became `ping-steps`, which pings each address of its arguments in turn, each after the test allows it (files `<go>.<i>` and `<ready>.<i>`); `TestReconnect` and `TestNoNetworkBetweenTheTunnels` use it with two and three addresses, and the test of step 2.7 with two. The probe `report` waits for the file of `GoFileVar` when it is set, so that it reports after the reconnect.
  - `TestReconnect` has two subtests: the pings, and the report of the new address with one default route.
  - The session keeps the traffic of all its pumps (`traffic`), which the end of the run logs; step 4.2 shows it in the status.
  - The end-to-end test of the restart is a subtest of `TestEndToEnd`, `the server restarts`.

## Step 4.2: Disconnecting, switching, and the session's status
- Date: 2026-11-25
- What was done: the controller of step 4.1 also takes the user's commands: `Disconnect` (the pump stops, the tunnel is closed, no tries) and `Use` (the tries stop, the old tunnel is closed, the namespace is configured for the new one and a new pump starts; when the namespace cannot be configured, the new tunnel is closed and the session stays disconnected; after the end, `SessionEnded`). `Status` (state, since, profile, network, DNS, the traffic of all the pumps, whether the application runs and its exit status), `Done`, and `Options.OnChange`, called by the controller after each change of the state and at the end of the application. The probe `ping-on-demand`.
- Checks: `scripts/checks.sh` passed, with the tests against the real server. The tests of `session` also passed with `-race -count=3`.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - The session keeps the connection in use in its own fields (`tunnel`, `pump`, the profile's name, its DNS servers, its `Redial`), which `Start` sets from the options and `Use` replaces; there is no separate first `Connection` value.
  - A tunnel that fails with no `Redial` leaves the session in `StateDisconnected` (nothing will connect it again until `Use`).
  - `State` has a `String` method, for the logs and the tests.
  - `Disconnect` returns when it is done, and a `Disconnect` or `Use` that comes after the application ended does nothing (`Use` closes the given tunnel and returns `SessionEnded`).
  - The status of a disconnected session keeps the DNS servers that `resolv.conf` still has, and has the zero network.

## Step 4.3: The log of a terminal
- Date: 2026-11-25
- What was done: `internal/core/termlog`: `Log` turns what a program writes to a terminal into plain lines: UTF-8 that is cut between writes is finished by the next one and invalid bytes become U+FFFD; `\n` and `\r\n` end a line; a lone `\r` lets the next text empty the line (a progress bar); backspace and tabs; every control character, format character and line or paragraph separator is dropped; escape sequences (CSI, OSC, DCS/SOS/PM/APC, ESC and one byte) are dropped, also when they are cut between writes, and one that has not ended after 256 bytes is given up. The lines are bounded in width and number; `Len`, `Range`, `OnWrite`.
- Checks: `scripts/checks.sh` passed, with the tests against the real server.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - A CSI that meets a byte which cannot be part of it ends there, and that byte is read as text (so a new line inside a broken sequence still ends the line).
  - The byte after the first 256 of a sequence that never ends is read normally; the test checks that none of the first 256 reaches a line.
  - `Log.String` joins all the lines, for logs and tests.
  - The first version of the test had the invisible characters it tests written as themselves; they are escapes now (SPEC §4.2 rule 10).

## Step 5.1: The snapshot and the commands
- Date: 2026-11-25
- What was done: `App.Snapshot` (the target made safe, the profiles as the TUI shows them, the clock's time); the commands of SPEC §12.2 (`AddProfile` with `~/` and the default name, `RenameProfile`, `SetUsername`, `SetDNS`, `DeleteProfile`, `BeginEdit`/`EndEdit` through a file of mode 0600 in the App's temporary folder, which `Close` removes); `Subscribe`, called after every change that worked, also when `Connect` marked the profile used or saved the user name; the `Application` interface, `IsRunsScripts` and `IsAuthFailed`; `apptest.Fake` with `Sample()` and `Empty()`.
- Checks: `scripts/checks.sh` passed, with the tests against the real server.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - SPEC §12.2 already said that the commands block, take a context and run inside a `tea.Cmd` of the TUI: task 5 had nothing to change.
  - The fake does not record `Snapshot` and `Subscribe` in `Calls`; its `AddProfile` returns the id `id-new`, `BeginEdit` the path `/edit/<id>.ovpn`, and `EndEdit` says that the profile changed.
  - `IsRunsScripts` makes the list of options safe with `sanitize.Display` (200 characters).

## Step 5.2: The frame, the list and the profiles page
- Date: 2026-11-25
- What was done: `internal/tui` on Bubble Tea v2.1.2 and Lip Gloss v2.1.1: `fit`, `clean`, `ago`, `wrap`; the `list`; one table of key bindings for the footer and the help page; the styles; the `Model` (snapshot, size, page, message line, `Result`); the frame (title, rules, page, message, keys; "The terminal is too small" below 40×10); the profiles page (the latest used selected first, the selection kept on the same profile across snapshots, broken profiles with their reason); the help page; `tui.Run` (subscription, ticker, a cancelled context is not an error). `cmd/tube` opens the TUI without `--profile`, after the lookup of the application, and refuses without a terminal (`TubeNotATerminal`). The fixture `scripts/testdata/three-profiles` and its generator; `scripts/tui-proof.sh`.
- Checks: `scripts/checks.sh` passed, with the tests against the real server. Every golden file was read.
- Proofs: `docs/implemented-proof-images/5.2-profiles.txt` (the header `select a profile to run true`, `Home`, `Lab` and `Work` with `password`, the footer) and `5.2-help.txt` (the keys and the three sentences); read, and they show what the step describes. No tmux or tube process was left.
- Manual checks: none
- Differences from the plan or the spec:
  - The list has a line of column names (`Name`, `Server`, `Last used`) above the rows.
  - The help page's three sentences are wrapped to the width (`wrap`), not cut.
  - `run` of `cmd/tube` takes `stdin` and `stdout` as `*os.File` and standard error as an `io.Writer`; the check of the terminal comes after the lookup of the application, so that a missing application is still 127 (SPEC §8.5), and is a function of its own, `checkTerminal`, so that its Tag has a route test.
  - `tui.Options` has an unexported size for a program without a terminal, for the tests of `Run`; `TuiRunFailed` is tested with an input that fails.
  - The tests of `internal/tui` assert routes with `HasRoute` themselves: the TUI may not import `errtest` (SPEC §4.2 rule 2, which covers test files).
  - The fixture's generator gives `profilestest` a `testing.TB` of its own that ends the program on `Fatalf`; it was run with `TZ=UTC`, so that the fixture says nothing of this machine's time zone.

## Step 5.3: Adding and deleting
- Date: 2026-11-25
- What was done: the text `field` (cursor, paste, limit, placeholder, secret); the `question` box drawn over the page, which takes every key (`y` yes; `n`, `esc`, `enter` no); the completion of paths (`complete`: `~`, common prefix by whole runes, folders with `/`, hidden names only when asked, names cleaned); the add page (path and name, `tab` completes, `enter` adds, `esc` goes back, the error of the app in a sentence until the next key, "Adding…" while it runs, the question for a profile that runs scripts and the add again without them on yes); `d` asks before deleting the selected profile. After an add, the new profile is selected and the message says "Added <name>."; after a delete, "Deleted <name>.". The TUI now cleans every text of a snapshot (names, servers, reasons, the application's arguments), the message line and the add page's error before it draws them.
- Checks: `scripts/checks.sh` passed, with the tests against the real server. Every golden file was read (`add-empty`, `add-candidates`, `add-error`, `delete-question`, and `help`, changed).
- Proofs: `docs/implemented-proof-images/5.3-add.txt` (the sentence of the parser for `comp-lzo` on line 3) and `5.3-delete.txt` (the question over the list, `[y] Delete   [n] Cancel`, the question's keys in the footer); read, and they show what the step describes. No tmux or tube process was left.
- Manual checks: none
- Differences from the plan or the spec:
  - The help page has one wrapped line per page ("Profiles — ↑↓ jk: move · …"), so that it fits 40×10 with the keys of the add page and the question.
  - The completion runs as a command (`completedMsg`), not inside `Update`, since it reads folders.
  - The test of a real `app.App` gives the folders through the App's environment (`TUBE_CONFIG_DIR`, `TUBE_STATE_DIR`, `XDG_RUNTIME_DIR`, `HOME`), not through `storagetest.Isolate`: the TUI may not import the core's helpers (SPEC §4.2 rule 2). Its broken profile is typed as `~/bad.ovpn` in that home folder, so the golden file does not hold a temporary path.
  - The test of hostile names of step 5.2 held U+FFFD where it meant ESC, and checked the screen with the styles stripped, so it did not see that the escape sequences of a name reached the terminal raw. It now uses real ESC and C1 bytes and checks the raw view; the TUI cleans the snapshot (above).

## Step 5.4: The profile's page and the editor
- Date: 2026-11-25
- What was done: `e` on the list opens a profile's page: `Name`, `Servers` (at most 8, then `… and N more`), `Login`, `User name`, `DNS servers`, `Last used`, `Files`, `Ignored options` (at most 3 lines), each cut to the width; a broken profile shows `Cannot be used` with its reason and takes only `d` and `esc`. `r`, `u`, `n` open one field under the lines (filled with the current value; `enter` saves, `esc` closes; an error leaves the field open with its text); `t` edits the text in the user's editor (`findEditor`: `$VISUAL`, `$EDITOR`, `nano`, `vi`, split at spaces, never a shell; `BeginEdit`, `tea.ExecProcess`, `EndEdit` even when the editor failed; `Saved.`, `Nothing changed.`, `The profile was not changed: …`, `No editor found. Set EDITOR.`); `d` deletes and goes back to the list; a profile that leaves the snapshot closes its page. `tui.Run` takes the editor's variables from `Options.Env` when it is set.
- Checks: `scripts/checks.sh` passed, with the tests against the real server. Every golden file was read (the eight `profile-*`, and `help` and `profiles-sample-40x10`, changed).
- Proofs: `docs/implemented-proof-images/5.4-profile.txt` (the page of `Home` with every label of task 1, the page's keys in the footer); read, and it shows what the step describes. No tmux or tube process was left.
- Manual checks: none
- Differences from the plan or the spec:
  - The footer's labels of the page are short (`u user`, `n DNS`, `t edit`), and a footer that does not fit with three spaces between the keys gets two; at 60 columns with an application the page's footer is still cut in its last key (`esc b…`), from 62 columns it fits.
  - When a field is open and the page is too short for the lines and the field, the lines are cut so that the field stays visible.
  - A text that was saved counts even when the editor then ended with an error; an editor that failed without a change shows `The profile was not changed: the editor failed: …`.
  - `enter` on the list stays "not built yet" until step 5.5; on the profile's page it does so only with an application.

## Step 5.5: Login, connecting and running
- Date: 2026-11-25
- What was done: `enter` on a profile, on the list or on its page, with an application: the login page for a profile with a password (`User name` filled with the remembered one, `Password` drawn as nothing, `[x] remember the user name`; the cursor in the password when a user name is filled in; `Give the user name and the password.`; `esc` goes back and forgets the password), the connecting page for another (`Connecting to <name>…  <N> s`, `esc cancels`: `Cancelling…`, then `Cancelled.` on the list or the login page), and `This profile cannot be used: <reason>` for a broken one. A refused password goes back to the login page with the user name kept and the password cleared; another error goes back to the list with its sentence. A connect that succeeds sets `Result().Run` and ends the TUI; `cmd/tube` then runs the application as with `--profile`. `ctrl+c` while connecting cancels and quits. Without an application, `enter` on the list opens the profile's page. `vpntest/cmd/server` (tag `tube_server`) starts the test server outside a test, for the proofs; `scripts/tui-proof.sh` has `--config-in-place`.
- Checks: `scripts/checks.sh` passed, with the tests against the real server, among them `TestTheTUIRunsPing` (the real binary in a pseudo-terminal: `enter` on `test`, then `64 bytes from 10.8.0.1`, status 0). Every golden file was read (`login-remembered`, `login-empty`, `connecting-0`, `connecting-12`, and `help`, changed).
- Proofs: `docs/implemented-proof-images/5.5-ran.txt` (inside the namespace: the profile added through the TUI, then `enter`: `tube: connected to test; running ping` and `2 packets transmitted, 2 received, 0% packet loss`) and `5.5-connecting.txt` (a profile whose remote is `127.0.0.1 9`, added and selected: `Connecting to Nowhere…  3 s`, `esc cancels`); read, and they show what the step describes. No openvpn, tmux or tube process was left.
- Manual checks: pending, see docs/MANUAL-CHECKS.md (5.5 a, b and c)
- Differences from the plan or the spec:
  - `vpntest/cmd/server` gives `StartServer` a small type that implements the methods of `testing.TB` that it uses (`Helper`, `Fatalf`, `Skip`, `TempDir`, `Cleanup`, `Logf`), over a nil `testing.TB` for the others: it changes nothing of `vpntest`. It copies the client profile and the files next to it into `--dir`.
  - The profile of `5.5-connecting.txt` is the fixture's `Home` with its `remote` line replaced by `remote 127.0.0.1 9`, so that it has a real `<ca>` block without a new program.
  - A connect that the user cancelled goes back even when it succeeded at the same moment; the App closes that tunnel at the next connect or when it closes.
  - The connecting page goes back to the profile's page (not the list) after a cancel, when it was started from there; after an error it goes to the list, as the plan says.
  - The help page lists the keys of the login and connecting pages.

## Step 6.1: Running the application under the App
- Date: 2026-11-25
- What was done: `App.Start` runs the application on a pseudo-terminal (`TERM=dumb`, the slave side as its terminal, the master side copied into a `termlog` of 5000 lines until EIO) and returns; `RunState` (the session's status, the rates of the last second from a sampler on the App's clock, the last 100 events made of Tube's lines without `tube: `, sanitized), `OutputLen`, `OutputRange`, `Input` (`AppInputFailed`), `ResizeOutput` (kept for a later Start too), `Disconnect`, `Switch` (dial first, then `session.Use`; a failed dial changes nothing), `Stop`, and `Finish` (stops, waits, closes the terminal, waits for the goroutines; `Close` calls it). The notifications of the output, the session, the events and the sampler are joined: at most one each 50 ms. `Connect` and `Switch` share one dial (logging, marking as used, remembering the user name); `Run` and `Start` share `takeTunnel`. The `Application` interface and `apptest.Fake` have the new methods (`Running()`, `Typed`, `Size`); `vpntest.ServerOptions` has `Subnet`.
- Checks: `scripts/checks.sh` passed, with the tests against the real server (`TestSwitch`, `TestSwitchToAWrongPassword`, `TestSwitchAfterDisconnect`, `TestServerSubnet`). The App's tests passed three times in a row with the race detector.
- Proofs: none (the step has no proof; the tests are its proof). No openvpn, tmux or tube process was left.
- Manual checks: none
- Differences from the plan or the spec:
  - SIGTERM and SIGHUP are now followed by SIGKILL five seconds later in the App (`killLater`), for `Stop` and for the signals of `--profile`, as SPEC §10 says; until now the keeper passed SIGTERM on and nothing followed it. `TestStopKills` shows it with a probe that ignores SIGTERM and a short delay.
  - `Finish` without `Start` returns 0 and no error (there is nothing to finish), so that `AppNotStarted` is created in one place, `Switch`.
  - The routes of `AppNotConnected` and `AppNoTarget` now go through `App.takeTunnel` (`App.Run->App.takeTunnel.AppNotConnected`), since each Tag is created in one place.
  - `TestSwitch` cannot show the refusal by a ping of the first server through the second tunnel: both test servers live in the namespace of `scripts/vpn-ns.sh`, whose kernel owns both tunnel addresses and answers either. It shows instead that the first server was told that the client left (`exit message received by peer`), and the refusal of the network after a disconnect is shown by `TestSwitchAfterDisconnect` (no answer).
  - `Finish` waits one second at most for the last output before it closes the terminal, so that a program the application left behind with the terminal does not keep Tube waiting.

## Step 6.2: The Status and the Output tabs
- Date: 2026-11-25
- What was done: after a connect, the TUI calls `Start` (the connecting page says `Connected to <name>. Starting the application…`) and shows the run screen: the header (the application, the profile, the state with its time, the rates; the rates go first, then the time, when it is narrow), the tabs `[Status]  Output` (`tab`, `shift+tab`, around the ends), the tab's page, the message line and the keys. The Status tab: the application, the VPN, the address, the DNS servers, the MTU, the traffic both ways, the dropped packets, and the newest events that fit. The Output tab: the window of the output (it follows the end; `pgup`, `pgdown`, `home`, `end`; `scrolled back · end: follow`; `No output yet.`), and every other key and pasted text go to the application. `q` or `ctrl+c` on the Status tab asks `<application> is still running. Stop it and quit?`; yes calls `Stop()`, says `Stopping <application>…` and quits when it has ended; a second `ctrl+c` quits at once; after the end, `<application> ended with status N. Press q to quit.` and `q` quits. `units.go` (`bytesText`, `rateText`, `durationText`, `countText`). `tui.Result` is `{Started}`; `cmd/tube` returns `App.Finish()`'s status after the TUI, and SIGTERM and SIGHUP end the TUI (then `Finish` stops the application). The help page has the keys of the two tabs.
- Checks: `scripts/checks.sh` passed, with the tests against the real server (`TestTheTUIRunsPing` now on the run screen, and `TestQuitStopsTheApplication`: status 143, no `sleep` left). Every golden file was read (the twelve `status-*`, the four `output-*`, the three `run-header-*`, and `help`, changed).
- Proofs: `docs/implemented-proof-images/6.2-status.txt` (the Status tab of `ping` through `test`: `10.8.0.2/24`, MTU 1500, 2 packets each way, the events) and `6.2-output.txt` (the Output tab with ping's `64 bytes from 10.8.0.1` lines); read, and they show what the step describes. No openvpn, tmux, tube or ping process was left.
- Manual checks: pending, see docs/MANUAL-CHECKS.md (6.2)
- Differences from the plan or the spec:
  - After the application ended, the header shows `<application> ended (status N) through <profile>` without a state or rates, and the Status tab's VPN line says `closed when the application ended` with `-` for the address, the DNS servers and the MTU: the session closes the VPN with the application.
  - The message line shows `Stopping <application>…` and the sentence of the end whenever nothing else is on it, so that a key does not clear them for good.
  - The Output tab's keys line after the end is `q: quit · tab: next tab · pgup pgdn: scroll`.
  - `tui.Run` returns the model's result also when its context was cancelled (Bubble Tea returns the model when it was killed), so that `cmd/tube` knows to call `Finish`.
  - At 60×16 the Status tab has no room left for events.

## Step 6.3: The Network tab
- Date: 2026-11-25
- What was done: the run screen's third tab, `Network`: the line of what the application has (`<application> uses Work.`, `… has no network: connecting again to Work…`, `… disconnected.`, `… the server refused the login.`, `… has ended.`), and the profiles with `*` and `in use` (or `connecting again…`) for the one in use; the selection starts on it. `enter` switches (through the login page of step 5.5 for a profile with a password, which then switches and goes back to this tab); while it runs, `Connecting to <name>… <N> s   esc cancels`, and `esc` cancels; then `Now using <name>.`, a refused login back on the login page, or the sentence of another error. `enter` on the profile in use says `<application> already uses <name>.`; a broken profile says why; `x` asks `Disconnect? <application> keeps running without network.` (nothing when there is nothing to disconnect); after the end, `enter` and `x` say `<application> has ended.` `q`, `ctrl+c` and `?` as on the Status tab. The help page has the tab's keys.
- Checks: `scripts/checks.sh` passed, with the tests against the real server, among them `TestDisconnectInTheTUI` (the real binary in a pseudo-terminal: replies on the Output tab; `x`, `y` on the Network tab; no reply for three seconds on the Output tab; `enter` on the profile; replies again). Every golden file was read (the nine `network-*`; the run screen's goldens and `help` changed only in the tabs line and the help's new line).
- Proofs: `docs/implemented-proof-images/6.3-network.txt` (`ping uses test.`, `>*test … in use`) and `6.3-disconnected.txt` (after `x`, `y`: `ping has no network: disconnected.`, the header `disconnected`); read, and they show what the step describes. No openvpn, tmux, tube or ping process was left.
- Manual checks: pending, see docs/MANUAL-CHECKS.md (6.3)
- Differences from the plan or the spec:
  - The mark of the profile in use is the second character of the row's mark: `>*` when it is also selected, ` *` when not.
  - `ctrl+c` on a page that the run screen opened (the login page of a switch, the help page) goes back to the run screen instead of quitting, so that the application is never left without the question of §13.11.
  - The row's last column is no longer padded to 12 cells, so that `connecting again…` fits; the profiles page looks the same.

## Step 7.1: The documents and the release build
- Date: 2026-11-25
- What was done: `README.md` (what Tube is, two examples, the first lines of a proof of the Status tab, what it needs with the three settings of the kernel, building and installing, the limits, the documents, the license and the trademark note); `docs/GUIDE.md` (the headings of the plan, with the keys of every page and tab, the exit statuses, and every sentence of `app.Explain` with what to do); `docs/SECURITY.md` (the promises of SPEC §14 and how each is kept and tested, what Tube does not promise, how to report a problem); `scripts/build-release.sh` (linux/amd64 and linux/arm64, `-trimpath`, the version set with `-X`, archives with fixed times and owners, `SHA256SUMS`; status 64 for a mistake). `app.Sentences()`, made from the table that `Explain` now uses for the Tags it knows. `docs/MANUAL-CHECKS.md` has four items more (sound and video, a long download, a suspend and resume, a machine without user namespaces).
- Checks: `scripts/checks.sh` passed, with the tests against the real server; `TestTheGuideExplainsEveryError` passes; `scripts/heavy.sh --alone -- go test -tags tube_release -run Release ./internal/archtest` passed (both archives, `sha256sum -c`, the amd64 archive holds `LICENSE`, `README.md` and `tube`, the unpacked `tube --version` prints `tube 9.9.9`, and two builds of one version are the same bytes); `golangci-lint run --build-tags tube_release` reports nothing. The three documents were read against the code: their commands, flags, keys and file names exist (`tube --help` and `tube --version` were run).
- Proofs: none (the step has no proof). No openvpn, tmux or tube process was left.
- Manual checks: pending, see docs/MANUAL-CHECKS.md (7.1 a to d)
- Differences from the plan or the spec:
  - `app.Sentences()` writes the pieces that come from an error as placeholders (`"<name>"`, `line <line>`), and also lists the sentences of the kinds of a failed connection and of the parser's problems, since the guide explains them too.
  - The tar command lists the files in their sorted order itself: `--sort=name` sorts only what tar finds in folders. The archives are compressed with `gzip -n`, so that they hold no time.
  - The item of step 6.2 in `docs/MANUAL-CHECKS.md` said to press `q` on the Output tab, where it goes to Firefox; it now goes back to the Status tab first. The item of step 3.2 now says how to add the profile in the TUI.
  - `TestReleaseBuild` also checks that two builds of one version are the same, and `TestReleaseRefusesAMistake` the status 64.

## Change outside the steps: The colors, the mouse and the list of folders
- Date: 2026-11-25
- Why: the user, 2026-11-25: "I dislike the UI of the TUI. I expect to be more colorful, be able to use mouse and when adding ovpn path, I want to show a file browser that I can surf with my mouse" (SPEC D21, D22, D23). Done on the branch `feat/colorful-mouse-tui`, not as a step of `docs/IMPLEMENTATION.md`.
- What was done: `internal/tui/styles.go` has a set of colors for a dark and for a light terminal (the background is asked for at the start), and reversed selections without colors. `mouse.go`: the pages draw lines that know their parts that can be clicked; a click selects a row, shows a tab, presses a button or a key of the last line, and puts the cursor in a field; a double click is `enter` on a row; the wheel scrolls the lists and the Output tab. `folder.go` and `page_add.go`: the add page lists a folder (the folder above, the folders, the `.ovpn` files; `all files` for the rest), walked through with the mouse or the keys, and the list follows the File field. The login, connecting, question and add pages have buttons. `scripts/tui-proof.sh` got `--click` and `--double-click`.
- Checks: `scripts/checks.sh` passed, with the tests against the real server.
- Proofs: `ui-add-folder.txt` (the list of a folder, the file chosen with a click), `ui-status.txt` (the run screen after a double click on the profile), `ui-network.txt` (the tabs, `x disconnect` and `[y] Disconnect`, all with clicks), made inside `scripts/vpn-ns.sh` with the server of step 5.5. The proofs of the steps are left as they are: they are records of their steps. The colors were looked at as pictures made of the raw screens, for a dark and for a light terminal (the proofs are text and have none).
- Manual checks: pending, see docs/MANUAL-CHECKS.md ("The colors and the mouse", a and b)
- Differences from the spec before the change: §13.3 was two fields with the path's candidates under them; the candidates are now the list, which follows the path, and the labels of the fields are on the fields' lines, so that the page fits in 10 rows. The golden files `add-empty.txt` and `add-candidates.txt` became `add-empty-100/60/40.txt`, `add-chosen.txt`, `add-all-files.txt` and `add-completed.txt`. `README.md` shows the first lines of `ui-status.txt` in place of `6.2-status.txt`.

## Change outside the steps: The home folder, the menu of a field, the stars, and the rates beside a long name
- Date: 2026-11-25
- Why: the user, 2026-11-25: "the file browser will start from the home and the latest used folder path will be remembered for the next add", "the username and password will have right click menu with paste button if clipboard has string, and also the password show ******** and not empty" (SPEC D24, D25, D26), and "the VPN doesn't work. In Documents folder I put a .ovpn file and a \"pass\" file, use that to test it with firefox. I want the firefox show the IP of VPN in my IP, the bandwidth show on the TUI and when quiting the tube then also the firefox is closed". Done on the branch `feat/home-folder-paste-menu`.
- What was done: `internal/app/state.go`: the folder of the last add is kept in `state.json` of the state folder and is in the snapshot; the add page starts there, and in the home folder when there is none or it is gone. `internal/tui/menu.go`: a click of the right button in a field reads the clipboard (`wl-paste`, `xclip` or `xsel`; else the terminal is asked) and opens a menu with `Paste`. `field.go`: a secret field draws a `*` for each character, and a click puts its cursor. `run_screen.go`: the first line of the run screen cuts the name of the profile before it leaves out the rates. `scripts/tui-proof.sh` got `--env` and `--right-click`, and gives the program no display of the machine.
- What the test with the user's profile showed (a real provider, at the user's request; the session's exception to "no server on the internet" and "no application of the user"; isolated from the user's own Tube folders, with a new, temporary Firefox profile, and with no credential printed or kept):
  - The login was refused because the file `pass` holds the lines with labels (`<label>: <value>`): the reference client (`openvpn --dev null`) is refused with it too. With the values alone, Tube connects.
  - `tube --profile <name> --auth-file <file> curl https://ifconfig.me` prints the VPN's address, `curl` alone the machine's; they differ. A headless Firefox through Tube shows the VPN's address on the same page (a screenshot).
  - In the TUI, with a Firefox window: the credentials were given through the menu of the fields; the first line showed the rates while Firefox downloaded 40 MB (up to 35 MB/s), and `Received` counted 55 MB; before this change the long name of the provider's file hid the rates at 100 columns, which was the one defect found.
  - `q`, `y` closed Firefox (no process of it left after 0.3 s, no `tube`, status 143); so did the loss of the terminal.
- Checks: `scripts/checks.sh` passed, with the tests against the real server.
- Proofs: `ui-add-home.txt` (the first add: the home folder), `ui-add-remembered.txt` (a new run of Tube opens the add page on the folder of the add of the run before), `ui-paste-menu.txt` (the user name pasted from the menu, the menu open on a password of two stars; the clipboard is `scripts/testdata/clipboard/wl-paste`).
- Manual checks: pending, see docs/MANUAL-CHECKS.md ("The menu of a field, the stars and the folder of the last add"). The items of the steps 3.2, 5.5 (a) and 6.2 were seen to hold in the test above, with a temporary Firefox profile and from a private tmux; they stay in the list until the user has seen them in their own terminal.
- Differences from the spec before the change: §13.6 drew the password as nothing, and CLAUDE.md said "a password field shows no characters": both now say a `*` for each character (D26). The add page started in the working folder (§13.3); it starts in the home folder or the remembered one (D24). `internal/tui` runs a second kind of program, the one that prints the clipboard (§4.2 rule 5, §13.13).

## Change outside the steps: The remembered password, and a Firefox of Tube's own
- Date: 2026-11-25
- Why: the user, 2026-11-25: "two changes 1) make it remember password. 2) if the user has already open firefox, then the new firefox windows uses the default network of the user, not the VPN". Asked where the password is kept and how Firefox gets inside the VPN, the user chose "A file by the profile" and "Tube's own profile" (SPEC D27, D28). Done on the branch `feat/remember-password-firefox-profile`.
- What was done: `internal/core/profiles/password.go`: the password of a profile in the file `password` of its folder, mode 0600, and `HasPassword` on the profile. `internal/app`: `Remember` says what a connect keeps (the user name, the password, or forget it); a connect without credentials uses the remembered ones; `ForgetPassword`; `FindProfile` returns a struct; `ownprofile.go` starts `firefox` and `thunderbird` as `--no-remote --profile <state>/<name>-profile ...` unless the arguments choose a profile, and the session writes a line about it. `cmd/tube`: `--profile` uses the remembered password when there is no `--auth-file`. `internal/tui`: the login page has the mark "remember the password"; a profile whose password is remembered connects (or is switched to) without the login page, and gets it when the server refuses the password; the profile's page says whether it is remembered, and `p` forgets it.
- Why `MOZ_NO_REMOTE` was not enough (seen with Firefox 160, on a virtual display with temporary profiles, no window on the desktop): a second start on a profile that is open ends at once with status 0, also with `MOZ_NO_REMOTE=1` and with `--no-remote`: it is handed to the Firefox that runs. A start with `--no-remote` on another profile stays a process of its own.
- Checks: `scripts/checks.sh` passed, with the tests against the real server (the remembered password connects without a terminal, a stale one is refused, `--auth-file` wins and changes nothing; a program of the test called `firefox` gets the arguments and the line).
- Proofs: `ui-login-marks.txt` (the login page with both marks), `ui-profile-remembered.txt` (the page of a profile whose password is remembered).
- Manual checks: pending, see docs/MANUAL-CHECKS.md ("Step 5.5 (b)", rewritten, and "The remembered password"). Not seen by the session: Tube's Firefox through a real VPN beside the user's open Firefox (it needs a real provider; the parts were seen apart).
- Differences from the spec before the change: D12 ("never written to a file") and D15 (`MOZ_NO_REMOTE` keeps a second Firefox out) no longer hold as written; §6.6, §8.7, §11, §13.4, §13.6 and §14 say what holds now. `Connect` and `Switch` of `app.Application` take a `Remember`, not a bool.

## Change outside the steps: DNS servers when adding, and a profile file on the command line
- Date: 2026-11-25
- Why: the user, 2026-11-25: "First make it possible when adding/editing openvpn profile to also add the DNS. Secondly, put a flag that will not open a TUI, but add the filename of the ovpn (with or without .ovpn) and start the application and show its output directly (so no TUI. If username/password and dns missing, then ask them one by one and then ask to save them. And also if the user know that any of these missing, then use a common partner to add them without being interactive, like using a flag))" (SPEC D29, D30). Done on the branch `feat/add-dns-and-profile-file`, not as a step of `docs/IMPLEMENTATION.md`.
- What was done: the add page has a third field, **DNS** (`internal/tui/page_add.go`), and `App.AddProfile` takes the DNS servers: they are checked first, so a mistake adds nothing. Editing them was there already (the profile's page, `n`). `App.FindOrAddProfile` (`internal/app/app.go`) finds the profile that `--profile` names, also written with `.ovpn`, or adds the file at that path, with or without `.ovpn`; `App.UseDNS` gives a run DNS servers in place of the profile's. `cmd/tube/ask.go`: what the run is missing is asked on the terminal (`User name: `, `Password: `, `DNS servers (empty: the ones of the VPN): `), then `Save ... with the profile? [Y/n]`; a profile file that runs scripts is added without them after a yes. New options, all with `--profile`: `--username`, `--password`, `--dns`, `--save` (`cmd/tube/flags.go`, `usage.go`). The proof server (`vpntest/cmd/server`) can ask for a login.
- Chosen without asking, and told to the user: the option is the existing `--profile` (a name is tried first, then a file), not a new one; the names of the four options; the DNS servers are asked for only for a profile that was just added or together with the login, so that a profile without DNS servers of its own, which is the usual one, is not asked about at every run; an empty line answers the save with yes, as the marks of the login page are on by default; without `--save`, options change nothing of the profile.
- Checks: `scripts/checks.sh` passed, with the tests against the real server (a file is added once and then used as its profile; the login of the options, kept only with `--save` and only when the server took it, in a file of mode 0600; `--dns` for one run, saved, and empty; the questions on a pseudo-terminal, saved and not saved; no terminal: an error that names the options).
- Proofs: `ui-add-dns.txt` (the add page with DNS servers typed), `cli-profile-file.txt` (a profile file on the command line: added, the questions with a wrong DNS answer asked again, the save, `ping` through the VPN), `cli-profile-saved.txt` (the same command again asks nothing). The two of the command line were made with `scripts/tui-proof.sh`, which runs any `tube` command in its private tmux.
- Manual checks: pending, see docs/MANUAL-CHECKS.md ("A profile file on the command line, and the DNS field")
- Differences from the spec before the change: §11 said that `--profile` takes a name only and that "a script changes nothing" of the profile (§6.6); it now has §11.1 and §11.2. `AddProfile` of `app.Application` takes the DNS servers. The value of `--password` is in the list of processes while Tube runs, which the spec did not allow for a password before: §14, §17 and `docs/SECURITY.md` say so, and recommend `--auth-file`. The error of a `--profile` that is neither a profile nor a file is `AppNoProfileOrFile` (it was `AppProfileNotFound`), and shows a path up to 512 characters.

## Change outside the steps: Tube ends with its application
- Date: 2026-11-25
- Why: the user, 2026-11-25: "when firefox or other application is closed, then close the tube too" (SPEC D31). Done on the branch `feat/close-with-application`, not as a step of `docs/IMPLEMENTATION.md`.
- What was done: the model quits when the run state says that the application has ended (`internal/tui/run_screen.go`), on every tab and page; `tui.Result.Ended` says that it ended without being stopped from the TUI. `cmd/tube/main.go` then writes the last 20 lines of the application's output on standard output and `tube: <application> ended (status <n>)` on standard error. The fake application of `apptest` runs after a start that worked. `--profile` already ended with its application.
- Chosen without asking, and told to the user: the lines that are written after the TUI closed (the user asked only for the closing; without them a command that ends at once, or fails, leaves nothing to read), and their number.
- Checks: `scripts/checks.sh` passed, with the tests against the real server (`ping` in the TUI: Tube ends with status 0 without a key, and the end of ping's output and Tube's line are on the terminal; a command that prints 30 lines and fails: the last 20 and its status 3; after a quit with `q` nothing is written).
- Proofs: `ui-ended.txt` (the terminal after `tube ping -c 3` in the TUI: one `enter` on the profile and no key after it; the first line of ping's output is cut by the line that tmux writes when the program has ended).
- Manual checks: pending, see docs/MANUAL-CHECKS.md ("Tube ends with its application")
- Differences from the spec before the change: D16 and §13.8, §13.9, §13.11 said that the TUI stays open after the application ended until `q`; they now say that it closes (D31). The golden files `status-ended-*.txt` are the last frame, without "Press q to quit".

## Change outside the steps: Copying text from the TUI
- Date: 2026-11-25
- Why: the user, 2026-11-25: "I want to be able to copy text from tube's TUI" (SPEC D32). Done on the branch `feat/copy-text`, not as a step of `docs/IMPLEMENTATION.md`.
- What was done: `internal/tui/selection.go`: a press of the left button is remembered; a move with the button held selects the text of the screen from the cell of the press to the cell under the mouse, drawn reversed; letting go copies it, as plain text, and the message line says how many characters. The text goes to `wl-copy`, `xclip` or `xsel` (the first that is there, with a display), else the terminal is asked (OSC 52). The press still does what a click does. The help page names the drag. `scripts/tui-proof.sh` has `--drag '<text>'`, and `scripts/testdata/clipboard/wl-copy` is the clipboard that the proofs copy to.
- Chosen without asking, and told to the user: a drag that copies when the button is let go (no key, no menu); only what is on the screen can be selected; the lines of a box are copied with the text between them.
- Checks: `scripts/checks.sh` passed, with the tests against the real server.
- Proofs: `ui-copy.txt` (a drag over the server of a profile, through tmux: the message line says `Copied 19 characters.`; the file that the proof's `wl-copy` wrote held exactly `vpn.example.com:443`). That the selection is drawn reversed while the button is held was looked at in a private tmux with the attributes of the cells, and is a test.
- Manual checks: pending, see docs/MANUAL-CHECKS.md ("Copying text from the TUI"). Not seen by the session: the real `wl-copy` and the user's terminal (a check must not write the user's clipboard).
- Differences from the spec before the change: §13.12 and §17 said that text is selected only by the terminal, with `Shift`; a drag now selects and copies (§13.14), and `Shift` still works. `internal/tui` runs a third kind of program, the one that takes the clipboard (§4.2 rule 5).

## Change outside the steps: The logo
- Date: 2026-11-25
- Why: the user, 2026-11-25: "create a logo with a cat that shoots paper bullets by blowing a tube". Done on the branch `feat/logo`, not as a step of `docs/IMPLEMENTATION.md`.
- What was done: `docs/logo.svg`, drawn by hand as an SVG of 512x512: an orange cat with its eyes shut tight blows through a yellow tube that a paw holds, and three balls of crumpled paper fly out of it, on a violet rounded square (the violet of the TUI). `README.md` shows it at the top. No code changed.
- Checks: the SVG was rendered with `rsvg-convert` at 512 and at 64 pixels and looked at; `go test ./internal/archtest/...` passed. The full `scripts/checks.sh` was not run again: no Go file changed.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec: none

## Change outside the steps: errors v0.3.0, and routes that cross goroutines
- Date: 2026-11-26
- Why: the user, 2026-11-26, about all of their projects: "update all the projects with the new version of errors package, with new tests (to use the new capabilities) and then publish your changes with tag versions". Done on the branch `feat/errors-v0.3.0`, not as a step of `docs/IMPLEMENTATION.md`.
- What was done: `github.com/rm4n0s/errors` v0.3.0 (it was v0.2.0); nothing else of `go.mod` changed, and no test or golden file broke (no route of a test had a frame of the Go runtime in it). Where an error is made in one goroutine and returned, logged or shown in another, the work is now handed over through `errors.Async`, so that the route starts at the function that handed it over:
  - `internal/core/pump`: `Start` hands both directions over; a failure of the device has the route `Start->Pump.toTunnel.PumpDeviceReadFailed` (and `Start->Pump.fromTunnel.PumpDeviceWriteFailed`). The error of the tunnel is not returned through it: gopenvpn-conn gives the one error that ended a connection to `Read` and to `Write`, so both goroutines can hold the same value, and `errors.Async` changes the error that it returns.
  - `internal/core/sandbox`: `Start` hands the reader of the keeper's messages over; the error that ends the reading, which a request then returns, has the route `Start->Sandbox.read->receive.SandboxSocketClosed`.
  - `internal/core/session`: `Start` hands the wait for the application over (`Start->Session.waitApp->Sandbox.Wait.SandboxKeeperLost`); the controller hands a try to connect again over (`Session.control->controller.redial->controller.redial.func1->...`); `Use` hands the switch over to the controller where it is asked for, so the route of a switch that failed starts at its caller (`Session.Use->Session.Use.func1->controller.use->controller.connect->Session.configure->Sandbox.Configure->Sandbox.configure.SandboxConfigureFailed`).
  - `internal/tui`: every command that calls the App and brings its error to `Update` in a message (the snapshot, add, rename, user name, DNS servers, delete, forget the password, begin and end an edit, connect, start, the input, switch) is handed over in the function that makes the command (`Model.Update->...->Model.connect->Model.connect.func1->App.Connect->...`).
- Not used, because nothing in Tube fits: `errors.AsyncRecover` (no goroutine of Tube turns a panic into an error, and the spec asks for none), `errors.Join` and `errors.All` (no place collects the errors of several goroutines; the pump ends with the first failure, SPEC §9). The keeper's reader was left as it is: its error never leaves the keeper's loop, which only looks at its Tag.
- Tests: the whole route across the goroutine, from the function that handed the work over to the Tag: `TestTheDeviceFails` and `TestTheErrorOfTheTunnelKeepsItsRoute` (pump), `TestTheErrorOfTheReaderStartsAtStart` (sandbox, with two keepers that misbehave), `TestTheErrorOfARedialStartsAtTheController` (read back from the log), `TestTheErrorOfALostKeeperStartsAtStart` (the keeper is killed) and `TestUseWithANetworkThatCannotBeConfigured` (session), `TestTheErrorOfACommandStartsAtUpdate` (the TUI: thirteen commands, each run in a goroutine of its own by the harness, against an application that makes its error where the command runs).
- Checks: `scripts/checks.sh` passed, with the tests against the real server.
- Proofs: none (nothing that the user sees changed)
- Manual checks: none
- Differences from the spec before the change: none in what Tube does. §15 now says where the route of an error that crossed goroutines begins. CLAUDE.md "Error handling" has the rules for goroutines, `errors.Join` and `errors.All`.
- Seen, and not Tube's to change: when work that is handed over through `errors.Async` hands more work over itself (the session's controller starts a pump while it does a `Use`; the command of the TUI that starts the application starts the session's goroutines), and the inner error does not come back through the outer hand-over, its route has the frame `handOff.func1` of the errors package and the function of the outer goroutine in it, in place of the function that handed the outer work over (seen with a session that was started inside such work, whose keeper was then killed: `<the goroutine>->handOff.func1-><the work>->Start->Session.waitApp->Sandbox.Wait.SandboxKeeperLost`). The route is still true.

## Change outside the steps: errors v0.3.1
- Date: 2026-11-26
- Why: the user, 2026-11-26, asked for the bug-fix release v0.3.1 of `github.com/rm4n0s/errors` and for every project to be updated to it and released with a new version tag. Done on the branch `feat/errors-v0.3.1`, not as a step of `docs/IMPLEMENTATION.md`.
- What was done: `github.com/rm4n0s/errors` v0.3.1 (it was v0.3.0), and the version in CLAUDE.md "Error handling"; nothing else of `go.mod` changed and no code, test or golden file changed. v0.3.1 changes no API: `errors.Async` is now safe for an error that other goroutines already hold (it no longer replaces the stack in place), and a route stops at an `Async` wrapper that the error did not return through, so the frame `handOff.func1` that is described in the entry above is no longer in such a route. The code that avoids passing a shared error through `errors.Async` (the pump's error of the tunnel) stays: it is still correct.
- Checks: gofmt, `go vet ./...`, `golangci-lint run` (also with `--build-tags tube_server`), `go test -race -p 2 ./...`, `CGO_ENABLED=0 go build ./...`, `CGO_ENABLED=0 go test ./...`, `scripts/error-tags.sh --untested` and the tests against the real server passed. The linter ran with `--allow-parallel-runners` because other agents of this machine ran golangci-lint at the same time.
- Proofs: none (nothing that the user sees changed)
- Manual checks: none
- Differences from the spec: none

## Change outside the steps: gopenvpn-conn v1.0.4, and a Go with the fixes of the standard library
- Date: 2026-11-26
- Why: the user, 2026-11-26, in a second list of changes for all of their projects: use gopenvpn-conn v1.0.4, make `govulncheck` find nothing, and have errors v0.3.1 everywhere. Done on the branch `fix/gopenvpn-conn-v1.0.4-govulncheck`, not as a step of `docs/IMPLEMENTATION.md`; the user asked for it to be published as a tagged version (`v0.8.10`, the next patch version).
- What was done:
  - `github.com/rm4n0s/gopenvpn-conn` v1.0.1 -> v1.0.4 (`go get`, `go mod tidy`; no other module changed). What changed in it (its `docs/IMPLEMENTED.md`): v1.0.2 clamps the TCP MSS in the `Conn`, as OpenVPN's `mssfix` (the SYN that goes out and the SYN-ACK that comes in; no IP fragments in the tunnel); v1.0.3 moved the library to errors v0.3.1 and makes the route of a session's error start at the call that started the session (`Dialer.Dial->Conn.HandshakeContext->Session.Handshake->Session.start->Session.loop.ServerPollTimeout`), and it no longer returns one shared error in a way that races with `errors.Async`; v1.0.4 makes `IV_VER` say the real library version (`gopenvpn-conn 1.0.4`). Nothing of Tube broke: no test of Tube asserted a route inside the library, so no expectation changed. `CLAUDE.md` names v1.0.4 as the version to be had or newer.
  - `govulncheck` (`go run golang.org/x/vuln/cmd/govulncheck@latest ./...`, also with `-tags tube_server`) named one vulnerability, GO-2026-6859 (`net/http`, found in go1.27.3, fixed in go1.27.4; Tube does not call it). Fixed with `go get toolchain@go1.27.4`: the line `toolchain go1.27.4` of `go.mod`; the `go` line stays 1.27.3 and no module was raised for it. Both scans now say `No vulnerabilities found.`
  - errors v0.3.1: `go.mod` already required it and `CLAUDE.md` named it (the entry above); nothing in the documents, comments or fixtures names an older version for the current state, so nothing was changed.
- The pump still does not pass the error of the tunnel through `errors.Async`, and its comment and `TestTheErrorOfTheTunnelKeepsItsRoute` are unchanged: gopenvpn-conn still keeps one error for the connection and gives it to `Read` and to `Write`, so both goroutines of the pump still hold the same value, and a hand-off would still change its route under the one that did not return it. v1.0.3 made that safe from a data race, not unchanged.
- No workaround of `docs/GOPENVPN-CONN-ISSUES.md` exists (the file does not), so none was removed.
- Tests: `TestTheTunnelClampsTheMSS` (`internal/core/vpn`, tag `tube_server`): a TCP SYN that offers an MSS of 1460 goes through the tunnel to a listener at the server's tunnel address, and the SYN-ACK that comes back offers less (1396 with v1.0.4; with v1.0.1 the same test fails: the SYN-ACK offers 1460). The server of the test has its own clamp off for it (`vpntest.ServerOptions.NoMSSFix`, new: `--mssfix 0`), because the OpenVPN server clamps the SYN-ACK itself and the test would not see the client's clamp. `TestSYN4` (`packettest`, the new `SYN4` and `SYNMSS4` that build and read a SYN).
- Checks: `scripts/checks.sh` passed (gofmt, `go vet`, `golangci-lint run` with and without `--build-tags tube_server`, `go test -race -p 2 ./...`, the `CGO_ENABLED=0` build and tests, `scripts/error-tags.sh --untested`, and the tests against the real server, which ran with 426 passes, 0 failures and 6 skips of subtests that need a folder that cannot be read, a case that a namespace's root does not give). `govulncheck ./...` and `govulncheck -tags tube_server ./...`: `No vulnerabilities found.` No `openvpn` or `tube` process was left.
- Proofs: none (nothing that the user sees changed)
- Manual checks: none
- Differences from the spec: none

## Step 8.1: The proofs on the Mac
- Date: 2026-11-29
- What was done: `internal/core/helper/proof` (`//go:build darwin && tube_mac_proof`, used by no other code), a program run once with `sudo` by the user in the Terminal panel. It makes the group `_tubeproof` (gid 470), a utun device with `inet 10.66.0.2 10.66.0.2`, an anchor `com.apple/tube.proof` loaded from standard input, and a setgid copy of itself (an APFS clone, root:`_tubeproof`, 2555) in `/Library/PrivilegedHelperTools/io.github.rm4n0s.tube.proof/`. It checks §19.6 to §19.8 against them and removes all of it at the end (also `/Library/PrivilegedHelperTools`, which did not exist before), and checks that it did.
- What it showed: the device with `A A` has no route but to its own address; the group's TCP and UDP go into the device and are answered, the user's do not, a child of `sh -c` keeps the group; the rules of a slot that is not configured or is over drop the group; the setgid copy starts with the group as its effective group, `setregid(G, G)` works, and `setegid`, `setgid` and `setregid` back to the user's group are refused after it, a program it starts has the group as both; the probe to `192.0.2.1:9` with its nonce is seen in the device with the machine's address `192.168.0.114`; a group program sent to `10.66.0.3` goes into the device, the user's does not; `pfctl -s info` and `-s rules` give what the watchdog needs.
- What did not hold: the loopback lines of §19.6. A tag of pf does not stay on a packet of `lo0` from its way out to its way in, and with `keep state` on `lo0` the group did not reach its own servers while it did reach the user's. `group` on a packet's way in names the receiving socket. Rules that match only on the way out (the group reaches the port of tube-socks and nothing else on `lo0`; nobody else reaches that port) did exactly what was wanted, in TCP and UDP.
- IPv6 could not be shown: the Mac has no IPv6 default route.
- Checks: `gofmt` and `go vet -tags tube_mac_proof ./internal/core/helper/proof` (what the step asks). The first run had four false failures of the program itself (FINs of an earlier connection that the fake tunnel never closed, counted as packets of the next check; pfctl's lines about ALTQ read as rules); the program was fixed (the device answers a FIN with a reset, packets of earlier flows are not counted, the ALTQ lines are left out) and run again.
- Proofs: `8.1-mac.txt` (the second run: 38 checks passed, 0 failed, and the four sets of loopback rules side by side)
- Manual checks: none
- Differences from the plan or the spec: SPEC §19.6 has the loopback rules that worked (D41, new), and says that the `inet6` line is not shown yet and in what form `pfctl` writes the rules back; §19.5's `configure` carries the port of tube-socks; §19.8 says that tube-socks takes connections only after the rules have its port; §19.12 has the limit (a server that the application starts on `127.0.0.1` is not reachable, unlike Linux). Step 8.3's `Rules` takes the port. The proof program is in `internal/core/helper/proof`, so archtest's rule 5 (os/exec) is given an exception for it in step 8.2.

## Step 8.2: Tube builds on macOS
- Date: 2026-11-29
- What was done:
  - `internal/core/sandbox`: `sandbox.go` (no OS tag) has the package's doc, its Tags (new: `SandboxUnsupported`), `Options` and `Check`; the Linux code is in `_linux.go` files (`sandbox_linux.go`, `configure_linux.go`, `dns_linux.go`, `keeper_linux.go`, `protocol_linux.go`, `tun_linux.go`, and `sandboxtest`'s `peer_linux.go` and `probe_linux.go`); `lookpath.go` and `status.go` (`ExitStatus`) have no tag. `sandbox_darwin.go`: `Start` (and so `Check`) and the methods return `SandboxUnsupported` ("not built yet on macOS"). `tube` built for the Mac prints `tube: not built yet on macOS (SandboxUnsupported)` and ends with 125; `tube --version` works.
  - `internal/core/session`: the `//go:build linux` lines are gone (its tests stay Linux-only: they start sandboxes). `internal/app`, `internal/tui` and `cmd/tube` build on darwin: the keeper's entry in `main` (`runKeeper`) and the ioctls of the terminal's modes (`TCGETS`/`TCSETS`, on the Mac `TIOCGETA`/`TIOCSETA`) are in `system_linux.go` and `system_darwin.go`; the `TestMain`s that serve the keeper and the probe are in `testmain_linux_test.go`.
  - `internal/core/pty`: `pty.go` (no tag: the doc, the Tags, `SetSize`), `pty_linux.go`, `pty_darwin.go` (`/dev/ptmx`, `TIOCPTYGRANT`, `TIOCPTYUNLK`, `TIOCPTYGNAME`; new Tag `PtyGrantFailed`, listed in `docs/ERROR-TAGS-UNTESTED.md` with the other ioctls'). Its tests run on the Mac.
  - `internal/core/nstest`: `nstest_darwin.go`, whose `Require` and `Run` skip ("macOS has no user and network namespaces").
  - archtest: rule 5 allows `os/exec` in `internal/core/helper`, where `exec.Command` and `exec.CommandContext` may name only `/sbin/pfctl`, `/sbin/ifconfig`, `/usr/bin/dscl` and `/bin/launchctl`, as string literals (the proof of step 8.1, `internal/core/helper/proof`, is the exception); rule 12: only `cmd/tube` imports `internal/core/helper`, and every file there builds only on darwin (checked over every combination of the tags of its `//go:build` line). Fixtures for each case.
  - `scripts/checks.sh` on darwin: `gofmt`, `go vet` for darwin and linux, `golangci-lint` for darwin, linux and linux with `tube_server`, the race tests, the `CGO_ENABLED=0` builds for both systems and tests, the error tags; the Linux tests are `scripts/linux-vm-tests.sh`. `scripts/heavy.sh` on the Mac, which has no `flock`, takes the same slots with perl's `flock` (`/usr/bin/perl`).
  - `scripts/linux-vm-tests.sh` (new; the user chose mardp's UTM VM, driven by mardp's `scripts/vm.sh`, which `TUBE_VM_SCRIPT` can replace): cross-builds the test binaries for linux/arm64 (`go test -c` per package, also with `tube_server`), and a `tube` for the server tests (`TUBE_TEST_BIN`: the VM has no Go), packs them with the source tree (`COPYFILE_DISABLE=1`), runs them in the VM as the user `tubetest` (made and removed by the script), the server ones in a private user and network namespace as `scripts/vpn-ns.sh` does, and brings the output back. It leaves the VM as it found it.
- Tests: `TestSandboxIsNotBuiltOnMacOS` (darwin, by its routes `Start->unsupported.SandboxUnsupported` and `Check->Start->unsupported.SandboxUnsupported`); the old ones pass on the Mac and in the Linux VM.
- Checks: `scripts/checks.sh` on the Mac passed (all of the above; `golangci-lint` for linux with `tube_server`: 0 issues). `scripts/linux-vm-tests.sh` against mardp's UTM VM (Linux, arm64): all 48 test binaries passed, 24 plain and 24 with `tube_server` (in the namespace: the pings through the tunnel, the end-to-end tests). Its first run had one failure of the script itself: `tube` was in the folder of the run, where the test binaries and `user.sh` run too, and `TestEndToEnd`'s "nothing is left" takes every process with the program's folder in its command line for one that Tube left; `tube` now has a folder of its own. The VM was stopped again, its user and files gone. No `openvpn` or `tube` process was left on the Mac.
- Proofs: none (nothing that the user sees changed on Linux; on the Mac, the line above)
- Manual checks: none
- Differences from the plan or the spec:
  - The methods of `Sandbox` are declared in each OS's file, not once in `sandbox.go` over an OS part: a wrapper would add its name to every route of the Linux sandbox. `sandbox.go` has what is shared. The darwin errors are made in one function, `unsupported()`, against the rule of "no helper that only builds an error", because the error-tags check refuses the same Tag made at six calls; the route says so (`Start->unsupported...`).
  - The hooks of the tests of `sandbox` (the start of the keeper, the `resolv.conf` read) are package variables that the tests set and restore (`setStartKeeper`, `setResolvConf`), not fields of `Options`, so that `Options` is the same on both systems; the linter refused the unused fields on darwin.
  - The `tube_server` tests are `tube_server && linux`; on the Mac the ones against a server come in step 8.7 (`tube_mac_vm`).
  - `TestReleaseBuild` skips when `go` is not in `PATH` (in the VM). `TestFindOrAddProfile`'s case that needs a file system that tells cases apart skips on one that does not (the Mac's APFS).
  - On macOS a read of the master side of a pseudo-terminal after its end gives `io.EOF`, not `EIO`: the doc of `pty.Open` and `TestTheEnd` say so.

## Step 8.3: The messages, the rules of pf, the device's rewriting
- Date: 2026-11-29
- What was done:
  - `internal/core/helperwire` (new, no OS tag): the messages of SPEC §19.5 (`Message`, the `Type...` constants, `Network`), `Write(conn, msg, fd)` and `Read(conn) (msg, fd, err)`: a 4-byte length and JSON of at most 64 KiB on a stream socket, the descriptor with the first bytes (`SCM_RIGHTS`); a descriptor that comes is close-on-exec, every one beyond the first is closed, and so is each one of a message that is refused. `CheckNetwork` (at most one IPv4 and one IPv6 address, none unspecified, loopback, multicast, link-local or IPv4-mapped; an MTU of 576 to 65535). `rules.go`: `Rules(slot, network, device, socksPort)` and `RulesOver(slot)`, the text of §19.6 from checked values only (the slot 1 to 8, a group that is not 0, a device `utun` and a number); no loopback lines but the drop while the port of tube-socks is 0, the `inet` line with an IPv4 address, the `inet6` line with an IPv6 one.
  - `internal/core/sandbox/rewrite.go` (no OS tag): `Rewriter` with `Out` and `In` as §19.7 says, for IPv4 and IPv6 (hop-by-hop, destination options and fragment headers walked, a routing header refused), TCP and UDP, and ICMP and ICMPv6 errors of a known flow, the packet inside them too, whole or cut short; checksums corrected by RFC 1624 (IPv4's header, TCP, UDP, ICMP and ICMPv6, UDP over IPv4 without a checksum left without); flows forgotten after pf's default times, with `clock.Clock`; a fragment that is not the first goes with the flow of its remote address that saw a packet last; `SetAddrs` forgets the flows of a family whose address changed; at most 65536 flows; counters for what was rewritten and each reason to drop.
  - `internal/core/sandbox/probe.go` (no OS tag): `ProbeDestination`, `ProbePacket(src, nonce)` and `IsProbe(packet, nonce)` (§19.8).
  - `internal/core/packettest`: TCP, UDP and ICMP-error packets of both families with their checksums, `Fragments` and `Reassemble`, and `Valid`, which checks every checksum by summing the whole packet (and the packet inside an ICMP error).
- Tests: `helperwire`: every message type through a socket pair, a descriptor with its message, the refusals by their routes (`Read.HelperMessageTooLarge`, `Read.HelperMessageInvalid`, `Read->readFull.HelperMessageCut`, `Read->readFull.HelperSocketClosed`, `Read->readFull.HelperReceiveFailed`, `Write.HelperSendTooLarge`, `Write.HelperSendFailed`, the six of `CheckNetwork`, the three of the rules), a refused message's descriptors closed, 2, 6 and 253 descriptors with one message (the first given, the others closed); golden files of the rules (IPv4 before tube-socks listens, IPv4, IPv4 and IPv6, IPv6, over). `sandbox`: tables of TCP and UDP of both families out and in (equal to the packet built with the other address, and `Valid`), UDP without a checksum, two interfaces' addresses, the drops (no flow, another address, echo request and reply, cut short, a routing header, no address of the family), "fragmentation needed" and "packet too big" whole and cut short and of no flow, an error of the machine about a packet of a flow, the fragments of both families out and in (the second first), put together and `Valid`, fragments of a flow that only answers, the times of pf for UDP and each TCP state, the sweep, too many flows, `SetAddrs`, two goroutines (race detector), the probe and nine packets that are not it.
- Checks: `scripts/checks.sh` on the Mac passed. `scripts/linux-vm-tests.sh`: all test binaries passed in the VM (the new ones included). No `openvpn` or `tube` process was left.
- Proofs: none (nothing that the user sees)
- Manual checks: none
- Differences from the plan or the spec:
  - `Rules` and `RulesOver` also return an error (the checked values); `ProbePacket` takes the source address too.
  - SPEC §19.5 says how many descriptors the reader has room for and why (macOS puts every descriptor of a send into the reader but tells only of those that fit; seen on macOS 27.2), and §19.7 has the times of pf used, the limit of flows, how fragments find their flow, and that a new address forgets its family's flows.
  - Three Tags that no test can make happen are in `docs/ERROR-TAGS-UNTESTED.md`: `HelperMessageEncodeFailed`, `HelperDescriptorFailed`, `HelperDescriptorsCut`.

## Step 8.4: The helper
- Date: 2026-11-29
- What was done:
  - `internal/core/helper` (darwin): `Machine`, what the helper does to the machine (make a utun device, set its addresses, load, read and flush an anchor, take and give back pf's token, read pf's status, list the processes of a group, signal them), with `RealMachine`, which runs only the programs of rule 5, and a fake in the tests. `Server`: the socket (mode 0666), at most 32 connections, the peer's uid and groups by `LOCAL_PEERCRED`, the slots of §19.4, the messages of §19.5, the watchdog of §19.10 (every second: pf on, the anchor's rules the loaded ones), the end of a run (the rules of a run that is over, SIGTERM, SIGKILL five seconds later, the slot freed when no process of its group is left), the start after a crash (every slot's rules over, its processes stopped, a new token of pf), and its log.
  - Installing and removing (`Install`, `Uninstall`, `Status`, `Hello`) as §19.3, over a `Paths` value; `DefaultPaths` is the real helper's, and the root tests have their own. `Run` is the helper's `main`: `tube-helper --config <helper.json>`, the config checked (`HelperConfigInvalid`), the log 0644.
  - `cmd/tube`: `--install-helper`, `--uninstall-helper`, `--helper-status`, each alone; the binary started as `tube-helper` is the helper. On Linux the three are refused (`TubeHelperNotHere`).
  - `logging.OpenWithMode`: a log with another mode than 0600, also after a rotation (the helper's is 0644).
  - `helperwire`: the `status` message and `SlotUse`.
  - `scripts/mac-root.sh` (new): builds the root tests (`-tags tube_mac_root`) as the user, runs them with `sudo`, and checks that the test helper's launchd label, groups, anchors and process are gone.
- Tests: with the fake machine, over socket pairs: every message; the refusals (hello first, another version, another user, another group, a used token, a token of another slot, no free slot, a bad `Network` or port, too many connections); only 8 unused tokens kept; the rules of a run that is over after the connection closed, the SIGTERM and the SIGKILL; a slot freed only when its processes are gone; the kill and `broken` after the rules went away or pf went off; the start after a crash; `status`; `Serve` and its end. Installing without root (`HelperInstallNeedsRoot`), `pf.conf` without the anchor, the machine's own `pf.conf`, a busy helper, the helper's refusal relayed, the config's checks, the plist (`plutil -lint`), the file errors, no free group id, `RealMachine`'s errors as a user. `cmd/tube`: the options alone, the status and the "not installed" answer. Root tests (`root_test.go`, tag `tube_mac_root`): the test helper installed (launchers setgid of their groups, the groups' ids, the socket 0666, the log 0644, the rules of a slot without a run); a slot opened (the device, pf on), configured with IPv4 and IPv6 (the addresses and MTU on the device, pf's rules the loaded ones, the line of tube-socks); a launcher of another group refused, one of the slot's group let in; the run's end (the slot free, its rules those of a run that is over, the device gone, pf's token given back and pf as before); the watchdog (the anchor flushed by hand: a process of the group killed by SIGKILL, `broken` sent, the rules loaded again); `HelperPlistWriteFailed`, `HelperRemoveFailed` (an immutable file), `HelperRulesLoadFailed`, `HelperAddressFailed` and `HelperPFGiveFailed` as root; the helper removed.
- Checks: `scripts/checks.sh` on the Mac passed (with `golangci-lint` also over the tag `tube_mac_root`). `scripts/linux-vm-tests.sh`: all test binaries passed in the VM. `scripts/mac-root.sh` passed (run by the user in the Terminal panel); afterwards neither the label `io.github.rm4n0s.tube.test`, nor the groups `_tubetest1` and `_tubetest2`, nor a folder of the test, nor a `tube-helper` process was left. No `openvpn` or `tube` process was left.
- Proofs: none (the root tests show the device and the rules)
- Manual checks: none
- Differences from the plan or the spec (SPEC §19.3, §19.5 and §19.10 updated):
  - A `status` message, which `--helper-status` and the install's check for runs use; `close` gets no answer.
  - Each token lets a launcher in once; a slot keeps at most 8 unused tokens.
  - The 10-second deadline of a message holds until a slot is open; after that the connection is the run's and is read without one. Answers keep a 10-second write deadline.
  - The plist has `Program` and `ProgramArguments` (`tube-helper --config <helper.json>`); `helper.json` has the socket, the log, the anchors' prefix and the slots too.
  - The watchdog compares the anchor's rules with the loaded ones by their count (a `{ tcp udp }` line being two) and the last line, the drop of the group's UDP.
  - The helper's refusal reaches Tube as `HelperRefused`, with the helper's Tag in its metadata: a Tag is a literal at one place.
  - The three helper options go alone (`TubeHelperOptionAlone`).
  - 16 Tags that no test can make happen are in `docs/ERROR-TAGS-UNTESTED.md` (failures of launchd, Directory Services and the kernel that a test cannot cause without touching the machine; `HelperBootstrapFailed` would need a broken label, which would make `launchctl bootout` act on the whole system domain).

## Step 8.5: A run on macOS
- Date: 2026-11-29
- What was done:
  - `internal/core/sandbox` for darwin: `Start` (the `hello` and `open` of §19.5, the utun device that the helper sends), `Configure`, `Run` (the launcher with its 49-byte header on descriptor 3, the probe waited for on the device, then the byte `g`), `Signal`, `Wait`, `Close`, with the terminal and the pseudo-terminal of §8.5; `Check` is the `hello` of §19.11 with the version and a free slot. `Utun`: the 4 bytes of the family, the `Rewriter` of step 8.3, the probe kept from the pump, `SetReadDeadline`.
  - The launcher (`launch_darwin.go`, §19.8): first in `main`, when the effective group is not the real group; admitted by the helper with the slot's token, its group made the real and saved one, the probe sent, the application exec'd on `g`.
  - Applications in `/Applications` and `~/Applications` found by name (`lookapp*.go`) when they are not in `PATH`.
  - D40: `MacNoICMP` for `ping`, `ping6`, `traceroute`, `traceroute6` and `mtr`, before anything is asked or connected.
  - `helperwire.Socket`: the real helper's socket, or the test helper's with the tag `tube_mac_root`.
  - `packettest.SYNACK4`, the answer to a SYN, for the peer of the root tests.
  - `scripts/mac-root.sh` runs the root tests of `internal/core/helper` and, of `cmd/tube`, only those named `AsRoot`.
- Tests: with a fake helper over a socket pair: every step of `Start`, `Configure` and `Run` and their refusals; the probe (no probe, a wrong nonce, the launcher ended, the rules gone before the probe, the launcher killed by the helper or by someone else); `Wait` (a signal, `broken`, killed then `broken`, the helper lost); `Close` of an application that ignores SIGTERM; the device; the launcher's failures; the applications' folders. Root tests (`cmd/tube/root_darwin_test.go`, tag `tube_mac_root`), with the test helper installed and a peer that plays the VPN on the device: UDP and TCP answered through the tunnel, the packets in the pump with the tunnel's address; nothing before `configure` (a process of the group reaches neither the peer nor the loopback, and `Run` ends with `MacProbeNotSeen`, the application not started); nothing after the tunnel ended (no packet, the rules keep the route into the dead device); Tube killed (a Tube of the test run as the user who ran `sudo`, whose application cannot take another group: the rules of a run that is over, the application stopped although it ignores SIGTERM); the anchor flushed (`MacRulesGone`, status 125, the application dead); the anchor flushed before the start (`MacProbeNotSeen`, the application never runs).
- Checks: `scripts/checks.sh` on the Mac passed, and `golangci-lint` over the tag `tube_mac_root`. `scripts/linux-vm-tests.sh`: all test binaries passed in the VM. `scripts/mac-root.sh` passed (run by the user in the Terminal panel); afterwards nothing of the test helper was left. No `openvpn` or `tube` process was left.
- Proofs: none (the root tests show the run)
- Manual checks: none
- Differences from the plan or the spec (SPEC §19.8, §19.10, §19.11 and §19.13 updated):
  - Tube's macOS Tags begin with `Mac` (`MacProbeNotSeen`, `MacRulesGone`, `MacHelperLost`, ...); the two Tags of the wire, `MacHelperOtherVersion` and `MacNoFreeSlot`, are constants of `helperwire`.
  - `MacProbeNotSeen` also when the watchdog killed the launcher before its probe, with the helper's reason in its metadata.
  - The launcher's failures each have a Tag of their own (`MacLauncherNoHeader`, `MacLauncherNoDeadline` besides the plan's).
  - `SandboxUnsupported` was removed: nothing made it any more.
  - The fake helper's tests wait until the application said it runs before they signal it: a signal that comes while the launcher is still in its exec was lost once on macOS (the process lived on after a SIGKILL that `kill` reported sent). Tube's own `Close` does not depend on one signal: the SIGKILL follows the SIGTERM, and the helper stops the group when the run ends.
  - 8 Tags that no test can make happen are in `docs/ERROR-TAGS-UNTESTED.md` (failures of the kernel on a pipe, a socket or a signal).

## Step 8.6: The names on macOS
- Date: 2026-11-29
- What was done:
  - `internal/core/socks` (plain Go, no OS tag): tube-socks' SOCKS5 server (`CONNECT` only, no authentication, a name or an IPv4 or IPv6 address; the loopback, unspecified and multicast addresses refused with reply 2; at most 512 connections; the replies of RFC 1928 for a refused, unreachable or timed-out connection), its resolver (`/etc/hosts` first, then UDP and on truncation TCP to port 53 of the run's DNS servers, one after the other; the search domains for a name without a dot, then the name alone; AAAA only when the tunnel has IPv6), the messages over the socket pair (`port`, `failed`, `network`, `accept`, one JSON object per line), `Serve` and `Main`, and `UserJS`.
  - tube-socks is `tube` with `tube-socks` as its argv[0] (`runSocks` in `main`, after the launcher's check), started through the slot's launcher before the application with the slot's first token; its socket pair is its descriptor 4. The darwin sandbox's `Run`: tube-socks, its port, `configure` again with `socks_port`, `network`, `accept`, a new token from the helper (`token`), the `user.js` of Tube's own profile, then the application with `ALL_PROXY` and `all_proxy` in place of the user's. The launcher's pipe, nonce and probe are one method, `launch`, for both programs. `Configure` sends `network` to tube-socks again after a reconnect or a switch, with the profile's DNS servers or else the VPN's. `Close` closes the socket pair after the application, and kills tube-socks after the kill delay if it did not end.
  - `sandbox.Options.OwnProfile`, from the app (the folder of Tube's own Firefox or Thunderbird profile) through the session; `sandbox.NamesNote`, the line of §19.9, which the app adds to the run's notes on macOS unless the application runs on Tube's own profile ("" on Linux).
  - The preferences of §19.9 checked in Firefox's current source (searchfox, mozilla-central, 2026-11-29): `network.proxy.socks_remote_dns` now means SOCKS4, SOCKS5 has `network.proxy.socks5_remote_dns`; the others still mean what §19.9 says. The `user.js` sets both, and the proxy itself (`network.proxy.type`, `socks`, `socks_port`, `socks_version`, `no_proxies_on`).
- Tests: `socks` against DNS servers (UDP and TCP on one port) and an echo server of the test on `127.0.0.1`: the queries, the answers and every way an answer is invalid, the hosts file, the search domains, truncation, the next server, cancellation, the SOCKS5 handshake and its refusals, connect by name and by address, the relay, the control messages and `Serve` (nothing before `accept`, a new network, the end of the socket pair, invalid messages), the `user.js`. The darwin sandbox with the fake helper, which now gives new tokens and lets each in once: the two launchers, the port of tube-socks in the second `configure` and in a later one, the application's `ALL_PROXY`, tube-socks refusing the loopback, tube-socks ended by `Close`; the failures of tube-socks' launcher (not started, not admitted, no probe), no token, tube-socks that says nothing, a `user.js` that cannot be written, and the application's launcher failures as before; the `user.js` written (mode 0600, nothing else left). The app: the notes and the sandbox's options of a run. A root test (`names through tube-socks`): the application asks tube-socks for a name on port 80; the query goes into the device to the run's DNS server, the peer answers, and the connection to the address goes through the tunnel; the test, outside the slot's group, does not reach tube-socks' port.
- Checks: `scripts/checks.sh` on the Mac passed, and `golangci-lint` over the tag `tube_mac_root`. `scripts/linux-vm-tests.sh`: all test binaries passed in the VM. `scripts/mac-root.sh` passed (run by the user in the Terminal panel), with the new subtest "names through tube-socks"; afterwards nothing of the test helper was left. No `openvpn` or `tube` process was left.
- Proofs: none (the root test shows the names through the tunnel)
- Manual checks: none
- Differences from the plan or the spec (SPEC §19.9 updated):
  - Fixed on the way: the runs of the TUI (`App.Run`) gave the session no sandbox options, so on macOS their `hello` carried no version and the helper refused it; both kinds of run now get the version (and the own profile) from one place.
  - On macOS the launcher that cannot be started is `MacLaunchFailed` (it was `SandboxRunFailed`, which is the keeper's on Linux), with the program in its metadata.
  - tube-socks gets the application's environment, of which it reads nothing.
  - `MacSocksStartFailed` and `SocksListenFailed` are in `docs/ERROR-TAGS-UNTESTED.md` (out of descriptors only).

## Step 8.7: The real server, the documents, the release
- Date: 2026-11-29
- What was done:
  - `cmd/tube/mac_vm_test.go` (tags `tube_mac_root` and `tube_mac_vm`): `TestMacVMPrepare` makes the certificates and keys of the server as `vpntest` does, and the client's profile, whose remote is the VM; `TestMacVMAsRoot`, run as root by `scripts/mac-root.sh --vm`, installs the test helper, adds the profile to folders of its own (owned by the user, never the user's real ones), and runs the real program, `tube --profile test`, as the user who ran `sudo`, with the test binary as the application (`TUBE_ROOT_APP=vm`).
  - `scripts/mac-vm-server.sh start | stop <folder>`: in the Linux VM of UTM (mardp's `scripts/vm.sh`), on free ports that it opens in the VM's firewall for the run only, `openvpn` (subnet `10.8.0.0/24`, `dhcp-option DNS 10.8.0.1`), `dnsmasq` on `10.8.0.1` that knows `tube-vm-test.example`, and `scripts/testdata/vm/answer-from.py`, an HTTP server that answers `from <the client's address>`; `stop` prints what they saw, ends them, closes the ports, removes the files and stops the VM. It runs from the agent's shell: `utmctl` does not answer when it is run from the Terminal panel. `scripts/mac-root.sh --vm <folder>` builds `tube` with the tag `tube_mac_root` and the version of the test helper, and gives the root tests of `cmd/tube` the folder.
  - README: macOS in the introduction, in how it works (the helper), in what it needs, in the build (the darwin archives, the quarantine mark) and in the limits. GUIDE: "On macOS" (installing the helper, what it does and does not, removing it, Firefox and the names, the limits, the quarantine mark), with the exact messages of the macOS errors. SECURITY: "On macOS", each promise of §14 and how macOS keeps it, and where macOS is weaker.
  - `scripts/build-release.sh` also makes `tube-<v>-darwin-arm64.tar.gz` and `tube-<v>-darwin-amd64.tar.gz`. On macOS it uses bsdtar with `--format ustar --uid 0 --gid 0 --numeric-owner --no-xattrs --no-acls --no-fflags`, `COPYFILE_DISABLE=1`, and gives the files the time 0 with `touch` (bsdtar has no `--mtime`); `shasum -a 256` where there is no `sha256sum`.
  - `docs/MANUAL-CHECKS.md`: "Step 8.7", `tube firefox` on macOS with the helper installed by the user.
- Tests: `TestMacVMAsRoot`: the application is seen by the VM's HTTP server with the tunnel's address (`10.8.0.2`) at the server's tunnel address, at the VM's own address (so nothing of it went to the VM outside the tunnel), and by the name through tube-socks and the VPN's DNS server; the test, outside the slot's group, is seen with the Mac's address. `release_test.go`: the four archives, each with exactly `tube`, `LICENSE`, `README.md`; the sums checked with `sha256sum -c` or `shasum -a 256 -c`; the archive of the machine's own system unpacked and its `tube --version`; two builds give the same sums.
- Checks: `scripts/checks.sh` on the Mac passed, and `golangci-lint` over the tags `tube_mac_root tube_mac_vm`. `scripts/heavy.sh --alone -- go test -tags tube_release -run Release ./internal/archtest` passed on the Mac (the darwin-arm64 archive unpacked and run). `scripts/mac-vm-server.sh start`, then `scripts/mac-root.sh --vm <folder>` (run by the user in the Terminal panel): every root test passed, `TestMacVMAsRoot` among them, and nothing of the test helper was left; the VM's logs showed the three requests and the DNS query from `10.8.0.2` and the test's request from `192.168.64.1`. `scripts/mac-vm-server.sh stop` then left nothing in the VM: no process, no port, no file (checked by a second start and stop). `scripts/linux-vm-tests.sh`: all test binaries passed in the VM. No `openvpn` or `tube` process was left on the Mac.
- Proofs: none (the VM's logs above show where the requests came from)
- Manual checks: pending, see docs/MANUAL-CHECKS.md ("Step 8.7")
- Differences from the plan or the spec (SPEC §19.13 and CLAUDE.md updated):
  - The `tube_mac_vm` test runs as root with the root tests (tags `tube_mac_root tube_mac_vm`), not as a plain `go test -p 1 -tags tube_mac_vm ./...`: on macOS `tube --profile` needs the helper, and the tests may only use the test helper, which only root can install. The server is started from the agent's shell by `scripts/mac-vm-server.sh`, apart from `mac-root.sh`, because `utmctl` does not answer when it is run from the Terminal panel.
  - The first `stop` left the run's folder in the VM (its processes and ports were gone), and its check of a leftover `openvpn` matched the guest's own shell (`pgrep -f`). The check now asks in a call of its own for the folder, the three servers (with bracketed patterns) and the open ports, and fails when anything is left.
  - Fixed on the way: `scripts/linux-vm-tests.sh` removes a `/home/<user>` that an interrupted run left without its user.
  - Seen once in the root tests' helper log: after `anchor flushed before the start`, the helper's last flush of every slot's anchor when it stops failed for slot 1, which was already freed and flushed, with `pfctl: pfctl_clear_rules: Resource busy` (`HelperRulesFlushFailed`, logged only); the test passed, and the leftover check of `mac-root.sh` found nothing of the anchors.

## The plan of gtube (M9 to M11)
- Date: 2026-11-29
- Why: the user, 2026-11-29: "I want now a new binary called gtube that will work only on linux and will work like my other project called jailcat which means it will create apps on desktop menu based on existing apps but will run from specific vpn and on their app's logo will have the logo of tube", and, while it was planned: "when an app (with tube logo on it) pressed, it will open a gui from tube to select the VPN before starting the app". Asked, the user chose: Glutter with a `NOTICE` that has the Apache-2 linking exception; a window that "shows the bandwidth, connection, output etc like the TUI and when closed it goes to the tray"; everything of the profiles in the window; new milestones.
- What was done, on the branch `feat/gtube-plan`: `docs/SPEC.md` got the decisions D42 to D49, §20 (the window), §21 (the menu), §16.7, rule 13 of §4.2, the rows of §14 and the milestones M9 to M11; `docs/IMPLEMENTATION.md` got those milestones and the proof methods G, W and F; `NOTICE` is new; `CLAUDE.md` has the rules for gtube, Glutter and what gtube installs. No code.
- Read for it: Jailcat (`gh repo clone rm4n0s/jailcat` into the session's scratchpad) and Glutter v1.17.18 in the Go module cache.

## Step 9.1: Glutter, and a window that says Tube
- Date: 2026-11-29
- What was done: `github.com/rm4n0s/glutter` v1.17.18 (with purego, go-text/typesetting, godbus/dbus, x/image and x/text as indirect modules; `NOTICE` names them); `CGO_ENABLED=0 go build ./...` still passes. `cmd/gtube`: the keeper's entry, `--version`, `--help`, the application after the options, the App, the windows. `internal/gui`: `Run`, the root widget `App` (Material 3 from Tube's violet, light and dark), the colors that say something (`theme.go`), and a first page that says what will happen. `internal/gui/guitest`: the tester of the windows' tests. `internal/archtest`: rule 13, with fixtures. `scripts/headless.sh` (a headless sway on a session bus of its own, which starts no service of the desktop) and `scripts/gui-proof.sh`; `scripts/checks.sh` runs the tests with the tag `tube_display` inside it.
- Checks: `scripts/checks.sh` passed
- Proofs: `docs/implemented-proof-images/9.1-window.png` (method G: the real gtube, isolated, in the headless compositor)
- Manual checks: none
- Differences from the plan or the spec:
  - `gui.Run` returns Glutter's errors as they are (they are `*errors.Error` already: `NoDisplay`), so there is no Tag `GuiRunFailed`. `gui.Options` has `Target` (for the title of the window) and `Logger` besides the clock and the application ID.
  - An option that gtube does not have is `GtubeUsage` (as `TubeUsage` of `tube`), not `GtubeUnknownOption`: the standard `flag` package makes one error for every mistake.
  - The tests need no `-tags debug_mode`: on Linux the target platform of a `gluttertest` test is Linux. `guitest.New` fails a test that runs on another one. CLAUDE.md "Using Glutter" says so.
  - No monospace font was added to `guitest` yet: the first page has no text of one width. Step 9.5 (the Output tab) decides it.
  - `scripts/gui-proof.sh` takes its picture with `grim` of the whole output: the window is given the whole output, without a border, so a place of the picture is a place of the window. It has `--desktop` (the `XDG_DATA_DIRS` of the proof) and `--shot` besides what the step lists.
  - Seen while it was built: a private session bus with the machine's service folders starts the desktop's portals and `gvfs` (which mounts a folder) for a proof. The bus of `scripts/headless.sh` therefore has no service folders. And Glutter's gamepad service logs through `slog.Default()`, not through the logger of `RunAppOpts`: gtube turns the service off (`Gamepads: "off"`), which it does not need. Not asked of the user as a bug of Glutter: it is one line on standard error, and gtube has no use for gamepads; it is written here so that it can be told.

## Step 9.2: The profiles page
- Date: 2026-11-29
- What was done: `internal/gui`: the `Shell` (the one state that talks to the application: the snapshot, the selected profile, the message line; it subscribes to the application's changes and reads the snapshot again after each), the profiles page (`ProfilesPage`, `ProfileRow`: name, first server and how many more, whether a password is asked for or remembered, last used, or why the profile is broken; the profile used last is selected; a click selects, the arrows move, the buttons follow what the selected profile allows), the question dialog (`ask`) and the delete. A command of the application runs through Glutter's `State.GoErr`, so the route of its error starts at the shell's method (`shellState.deleteProfile->StateOf[...].GoErr->...`). `internal/app/units` is new: the texts of sizes, rates, times, counts and "3 days ago", moved out of `internal/tui` so that both user interfaces say them with the same words.
- Checks: `scripts/checks.sh` passed
- Proofs: `docs/implemented-proof-images/9.2-profiles.png` (method W; the same picture as the golden image `profiles.png`)
- Manual checks: none
- Differences from the plan or the spec:
  - No `work.go`: Glutter has `State.GoErr`, which calls `errors.Async` itself and gives the error to a function on the UI goroutine. Every command of the shell uses it.
  - The units were moved to `internal/app/units` (exported: `Bytes`, `Rate`, `Duration`, `Count`, `Ago`) with their tests, and the TUI calls them there, in place of a copy in `internal/gui`: one text, one test. The TUI's golden files did not change.
  - `Connect`, `Add` and `Details` are drawn and do nothing yet (steps 9.3 and 9.4); `Add` and `Details` cannot be pressed until then.
  - The golden images are drawn with the fonts that Glutter bundles for tests (Roboto): a name in another script is drawn as boxes there (the sample has one), not in the real window, which has the fonts of the machine.
  - The shell keeps the whole error beside its sentence (`shellState.err`), so that a test can read the route of an error that the window only shows.

## Step 9.3: Adding and changing profiles
- Date: 2026-11-29
- What was done: `internal/gui`: the add dialog (`AddDialog`: the File field with `Browse…`, which opens the file chooser of the desktop in the folder of the last add, the Name and the DNS servers with their hints, the error of the add under the fields, and the question about a profile that runs scripts), the page of one profile (`ProfilePage`: what SPEC §13.4 lists, with the arrow back), the dialog of one text (`FieldDialog`: rename, user name, DNS servers; an error stays in it), forgetting the remembered password and deleting from the page, each after a question. A double click on a profile, or enter, opens its page when there is no application. The page of a profile that is gone closes.
- Checks: `scripts/checks.sh` passed
- Proofs: `docs/implemented-proof-images/9.3-add.png`, `9.3-profile.png` (method W)
- Manual checks: none
- Differences from the plan or the spec:
  - The profile's page is a page of the shell with an arrow back in the bar, not a route of the navigator: the shell keeps which profile is open, and the page follows the snapshot (a rename shows at once; a profile that is deleted elsewhere closes its page).
  - The dialogs run their own command (the add; the save of one text) in their own state, so that an error stays where the fields are; the shell gives them the function of the application to call. The shell still runs everything else.
  - `Connect` on the profile's page is drawn and cannot be pressed until step 8.4.

## Step 9.4: Login, connecting, and the application
- Date: 2026-11-29
- What was done: `internal/gui`: the login page (`LoginPage`: the user name, the password in a field that draws dots, the two marks, both on; the password lives in the field's controller and is cleared when the page is left), the connecting page (`ConnectingPage`: the profile, the seconds of the clock, `Cancel`), and the shell's connect as the TUI has it: at once for a profile that needs no password or has a remembered one, after the login page for one that asks; a refused login comes back to the login page with the user name kept and the password field empty, also when it was the remembered password that was refused; `Cancel` cancels the context of the connect. After a connect the application is started (`App.Start`), and the window ends by itself when the run state says that the application has ended (D31). `gui.Run` returns what the windows did (`Result`). The error window (`gui.RunError`, `ErrorApp`). `cmd/gtube`: the application is looked for, the machine is checked, and an error before the window is told on standard error and in the error window; the exit statuses of SPEC §20.1; `App.Finish` after the windows.
- Checks: `scripts/checks.sh` passed
- Proofs: `docs/implemented-proof-images/9.4-login.png`, `9.4-connecting.png` (method W)
- Manual checks: none
- Differences from the plan or the spec:
  - The connecting page has no golden image: its circle turns, and where it stands depends on how many frames a test needed. `TestTheConnectingPage` checks its texts, and the proof shows it.
  - The run screen of this step is one line (`firefox is running through Home.`); step 9.5 replaces it.
  - A login page that comes back after a refusal is a new widget (its key counts the tries): a refusal that comes back within one frame would else keep the state of the page, and the password in its field.

## Step 9.5: The run screen
- Date: 2026-11-29
- What was done: `internal/gui`: the run screen (`RunPage`: the first line with the application, the profile, the state, the rates down and up, and the three tabs), the Status tab (`StatusTab`: the rows of the TUI and the events), the Output tab (`OutputTab`: the plain lines of the application in the machine's monospace font, in a list that rests at its end and keeps its place while the user reads further up; a field with `Send`, which writes the text and a carriage return, and `Ctrl-C`), and the Network tab (`NetworkTab`: what the application has now, the profiles with the one in use marked, `Use` and a double click to switch, with the login page when a password is asked for and with `Cancel` while the new profile connects, and `Disconnect` after a question). The shell reads the run state on every change of the application and every second of the clock, and gives the application's terminal 100 columns by 30 rows once.
- Checks: `scripts/checks.sh` passed
- Proofs: `docs/implemented-proof-images/9.5-status.png`, `9.5-output.png`, `9.5-network.png` (method W)
- Manual checks: none
- Differences from the plan or the spec:
  - The tabs are three buttons of gtube's own (the one that is shown is filled), not Material's `TabBar`: the shell keeps which tab is shown, so that the Network tab is there again after a login page, and no controller with a ticker is needed.
  - The arrows of down and up are icons, not the characters `↓` and `↑`: an icon is drawn whatever font the text has. The Status tab says `Received` and `Sent`.
  - No monospace font was added to the tests: the Output tab asks for the machine's `monospace`, and in a test, which has only Glutter's bundled fonts, its lines are drawn with Roboto. The golden image shows the lines, not their font.
  - The bar of the window says what will happen only until the application runs; the run screen has its own first line.
  - `apptest.Fake.Change` is new: a test changes the fake through it once a window is open, because the windows read the application in goroutines of their own (the race detector found the tests that did not).
  - Found by a test: the two halves of a double click were remembered in one place for the profiles page and for the Network tab, so the click that started the application could be the first half of a double click on the Network tab. Each has its own now.


## Step 9.6: The tray, and the end
- Date: 2026-11-29
- What was done: `assets` (package `assets`: `TrayIcon()`, Tube's logo as a PNG of 64 pixels, with a README that says how it is made; archtest: `assets` is a source folder now, and imports nothing of the module). `internal/gui/tray.go`: while the application runs and the desktop shows tray icons (`desktop.TrayAvailable`, asked when the run screen opens), Tube's icon is in the tray, with the tooltip and the menu of SPEC §20.5; the close button (`AppLifecycleListener.OnExitRequested`) ends gtube before an application runs and once it is being stopped or has ended, and while it runs hides the window (with the icon) or minimizes it (without), explained once by a notification or by the message line; the notifications of the state while the window is away; `Stop` on the run screen (a question, then `App.Stop`), and `Stop <application> and quit` and `Disconnect` of the tray's menu. `App.Logger` gives the windows Tube's log (`gui.Options.Log`): a notification that the desktop refused is logged once. `internal/gui/guitest/wlpointer` and `guitest/wlclick`: a virtual pointer for the headless compositor. `cmd/gtube/e2e_server_test.go` (tags `tube_server` and `tube_display`): the real gtube, in a window of the headless compositor inside the namespace of `scripts/vpn-ns.sh`, runs `ping` to the test server's address in the tunnel after a real double click on the profile, and ends with ping's status 0, nothing on standard error and no process left; `scripts/checks.sh` runs it. Glutter v1.17.19 (see the differences). `docs/MANUAL-CHECKS.md`: three items.
- Checks: `scripts/checks.sh` passed
- Proofs: `docs/implemented-proof-images/9.6-run.png` (method G: the real gtube while `ping` runs through the test server; the picture is taken by the end-to-end test with `TUBE_PROOF_DIR` set)
- Manual checks: pending, see docs/MANUAL-CHECKS.md ("Step 9.6 (a)", "(b)", "(c)")
- Differences from the plan or the spec:
  - **`swaymsg` cannot click in the headless compositor**: its seat has no input device, so no window gets `seat ... cursor press` (`swaymsg -t get_seats` says `"capabilities": 0`). This was true since step 9.1: `scripts/gui-proof.sh --click` and `--double-click` never reached a window (the proofs of 9.2 to 9.5 that needed a page behind a click were made with method W). The end-to-end test and the script now click with a virtual pointer of the compositor (`wlr-virtual-pointer-unstable-v1`), through a Wayland client of about 300 lines with no dependency, tested against a compositor of the test.
  - The desktop is asked for its tray again at each close, not only once: a panel that ended while the application ran would leave a hidden window that nothing could bring back. The window is hidden only when the icon is in the tree and the desktop still shows tray icons.
  - `Disconnect` of the tray's menu asks no question (a hidden window could not), and it is there unless the application is disconnected already, as on the Network tab; SPEC §20.5 says so now.
  - The notifications are shown one after the other: two changes in a row (`connecting again…`, `connected`) were shown by two goroutines in any order; the race detector's run found it.
  - The end of the desktop's session is not treated as the close button: gtube ends.
  - **Glutter was fixed for this step** (the user, 2026-11-29, asked how to go on with three gaps of Glutter v1.17.18: "Fix the glutter, it is in the same github-projects folder, publish and then update glutter for this project"). Glutter's step 65.1, published as v1.17.19: the tree of an app that hid every window is built when its state changes, so the tray's tooltip and menu follow the state while gtube's window is hidden (on v1.17.18 they kept what was true when the window was closed); `IsMinimized()` is true right after `SetMinimized(true)` on a window that had the focus; `gluttertest.FakeDesktop.DisableNotifications()`. gtube uses all three: `TestTheTrayFollowsTheStateWhileTheWindowIsHidden`; "away" is `IsHidden() || IsMinimized()` with no mark of gtube's own (an action of the user in a window that the desktop did not minimize ends it with `SetMinimized(false)`); the test of a failed notification runs against a desktop without notifications, and the logged error is Glutter's `NotificationsUnavailable`. `CLAUDE.md` and the plan name v1.17.19.
  - The bar of the window got the color of a scrolled list on the Output tab: `ScrolledUnderElevation: 0` of step 9.5 did not prevent it, and its golden image had the tinted bar. The bar listens to no list now, and the image was made again.
  - The run started through the login page of another profile did not end the window when the application ended (the run state was read only on the run screen): found by a test of this step.
  - Every widget test gets its fake desktop from `guitest.New`: with the tray, a test without one would have asked the session bus of the machine.

## Change outside the steps: gtube after macOS
- Date: 2026-11-29
- Why: the push of gtube's first milestone was refused. While it was built on the Linux machine as M8 (steps 8.1 to 8.6, SPEC §19 and §20, D33 to D40, v0.9.0), macOS was built on the Mac, also as M8 (steps 8.1 to 8.7, §19, D33 to D41), and published as v0.9.0 and v0.9.1. Two histories from the same commit (`v0.8.11`) had the same milestone, step tags, version, sections and decisions. Nothing was pushed with force, and no published tag was touched.
- What was done: what is published stayed, and gtube took the next free numbers. Its seven commits (the plan, steps 8.1 to 8.6) were made again, each with its tree renumbered and its message (`Step 9.1` to `Step 9.6`), and put after macOS's last commit:

  | gtube | was | is |
  |---|---|---|
  | milestones | M8, M9, M10 | M9, M10, M11 |
  | versions | v0.9.0, v0.10.0, v0.11.0 | v0.10.0, v0.11.0, v0.12.0 |
  | steps | 8.1 to 8.6, 9.1 to 9.6, 10.1 | 9.1 to 9.6, 10.1 to 10.6, 11.1 |
  | the spec | §19, §20, §16.6, rule 12 of §4.2 | §20, §21, §16.7, rule 13 |
  | decisions | D33 to D40 | D42 to D49 |
  | proofs | `8.<n>-*.png` | `9.<n>-*.png` (the same pictures, renamed) |

  The renumbering was done by a script over the lines that gtube's work had added (the base had none of these numbers), and checked by comparing every changed word with the list above. Where both sides had added to the same place (the table of decisions, the rules of §4.2, the table of files, §16, the known limits, the milestones, the plan, this log, the manual checks, `scripts/checks.sh`, `internal/archtest`), macOS's part comes first and gtube's after it.
- What gtube needed to live beside macOS:
  - **gtube is for Linux only** (D42), in a repository that now builds for macOS too: every Go file of `cmd/gtube` and `internal/gui` has `//go:build linux`, so a build and the tests on the Mac leave gtube out (its widget tests need Linux as the target platform). `internal/archtest` checks it (rule 13, with fixtures: a file by its name, a file by its build line, a file that also builds for macOS); the check of rule 12 that a file builds only for macOS was made general for it (`onlyFor`).
  - `sandbox.Check` takes Tube's version since macOS: `cmd/gtube` gives it.
  - `scripts/checks.sh` on Linux also runs `GOOS=darwin go vet ./...` and `GOOS=darwin go build ./...`, which CLAUDE.md asks for on Linux since step 8.2 and the script did not run; gtube's checks (the lint with `tube_display`, the tests that open a window, gtube end to end) are in the Linux branch of the script.
  - The local tags `step-8.1` to `step-8.6` and `v0.9.0` of the gtube work, never published, gave way to the published ones of macOS; the old commits are kept on the local branch `backup/gtube-m8-before-macos`.
- Checks: `scripts/checks.sh` passed on Linux, on the tip, with the two new checks for macOS (the steps 9.1 to 9.6 had each passed it before the move; after it, only the tip was checked, not each commit). **Not run: everything on the Mac** (`scripts/checks.sh` there, `scripts/mac-root.sh`, `scripts/linux-vm-tests.sh`, which would now also run gtube's widget tests in the Linux VM): this machine is Linux.
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec: the plan says in M9's first lines what happened to the numbers; step 11.1 says that the archives for macOS have no gtube.

## Step 10.1: Desktop entries
- Date: 2026-11-29
- What was done: `internal/core/desktopentry`, taken from Jailcat's `internal/desktopentry` with its tests and fixtures (`testdata/README.md` says what they are): `Parse`, `Write`, `Entry`, `Group` (`String`, `LocaleString`, `Strings`, `Bool`, `Set`, `SetLocale`, `SetStrings`, `SetBool`, `Comment`), `SplitExec`, `QuoteExecArg`, `JoinExec`, `EscapeValue`, `EscapeList`, `FileID`. Its API is Jailcat's. `Parse` reads at most `MaxFileBytes` (1 MiB) of a file and stops there (`DesktopEntryTooLarge`). The tests are Jailcat's on Tube's `errtest.Route`, with the names of Tube in the built entry, and new ones for the limit, for what an error says of a file, for control characters, and for hostile text (spaces, quotes, `$`, backticks, `$(…)`, new lines, `%`, `;`, `[Desktop Entry]`, a second group, text that is not ASCII) in a value, a localized value, a list and an argument of `Exec`: it comes back as it was and adds no line, key or group. The tests cover every statement of the package.
- Checks: `scripts/checks.sh` passed
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - **One Tag, one place.** Jailcat made three of its Tags in several places. `MalformedLine` is now `LineHasNUL`, `MalformedGroupHeader`, `MalformedKey` and `MalformedLine` (a line without `=`); `InvalidFieldCode` is `FieldCodeCutShort` (a `%` at the end), `InvalidFieldCode` (a code that the specification does not list, read) and `FieldCodeNotListed` (the same, asked of `JoinExec`); `NotInApplicationsDir` is `ApplicationsDirUnrelated` (the two paths cannot be compared) and `NotInApplicationsDir`. `InvalidValue` is `DesktopEntryValueInvalid` (SPEC §21.4). The other Tags have Jailcat's names, as constants `Tag…`.
  - **The writer is stricter than Jailcat's.** The specification allows no control character in a value, and only the line feed, the tab and the carriage return have an escape. Jailcat refused a NUL; Tube refuses every other control character too, in a value (`DesktopEntryValueInvalid`) and in a comment (`InvalidComment`), because "a value that cannot be written safely is an error". `Write` also refuses an entry that `Parse` read with such a character in a value or a comment (`UnwritableLine`), a tab included: nothing of Tube writes a parsed entry back, and if something ever does, it cannot pass on what `Set` would refuse.
  - **What an error says of a file is safe to log.** The texts of a file in an error's metadata (a line, a key, a group's name, the value of `Exec`, the paths of `FileID`) pass `sanitize.Display`, cut to 200 characters (a path to 1024). `ApplicationsDirUnrelated` does not keep the error of `filepath.Rel` as its cause: its text is the two paths as they are.
  - The tests no longer use `fmt.Errorf` for a reader or a writer that fails (CLAUDE.md "Error handling"): they return an error of `io`.

## Step 10.2: The applications of the desktop
- Date: 2026-11-29
- What was done: `internal/core/deskapps`, from Jailcat's `apps` and `xdg`. `Resolve(env)` gives the `Dirs` of the desktop (the applications folders in their order, the icon folders and the pixmaps folders, the folder of the desktop's settings, the user's folder of programs, the user's applications and icons folders, the folders of `PATH`), `Dirs.BinInPath`, `Locale(env)`. `Scan(ctx, dirs, locale)` finds the desktop entries and the programs of `PATH` by SPEC §21.2: the first folder wins for an ID and for a name; only `Type=Application`; `Hidden`, a `TryExec` that is not found and a program that is not found leave an entry out; `env …` is passed over; Flatpak and Snap are listed with `NotSupported`; an entry with `X-Tube-Launcher`, an entry that runs `tube` or `gtube`, the programs `tube` and `gtube`, and a launcher in the user's folder of programs (by its header) are not applications; a program that a listed entry runs is not listed twice; at most 5,000 entries and 20,000 programs, an entry of at most 1 MiB. `App` has the fixed arguments and the field code of `Exec`, the categories, `StartupNotify`, `StartupWMClass` and the actions (with `SameProgram`). `Search(apps, text, filter, showHidden)` is §21.3. `storagetest.Isolate` also sets `XDG_DATA_DIRS` and `XDG_BIN_HOME`, and its test shows that every folder of `deskapps.Resolve` is then the test's. The fixtures are Jailcat's small desktop without what was firejail's, with Tube's own entries added (`testdata/README.md`); the tests cover every statement.
- Checks: `scripts/checks.sh` passed
- Proofs: none
- Manual checks: none
- Differences from the plan or the spec:
  - `Search` takes `showHidden` as a fourth argument: §21.3's `Show hidden applications` is part of what a search shows.
  - `Scan` gives no list of what it left out, as the plan says (Jailcat's had one, with the reasons); the tests name each case and show that it is not listed.
  - **What cannot be shown as it is, is left out, not shown changed.** The names, comments, keywords, categories and the window class of an entry pass `sanitize.Display` (bounded: 200 characters for a name, 500 for a comment, 50 words of 100, 20 actions). A path, an ID, a program's name and the name of an icon are used to find files, so they cannot be changed: an entry or a program whose path or ID has a control character is not listed, and such an icon name is no icon.
  - **The field codes.** `FieldCodes` is the first of `%f`, `%F`, `%u`, `%U` that is a word of its own; `%i`, `%c` and `%k` are dropped (the menu would fill them with the launcher's own icon, name and file); a code inside a longer word (`--file=%f`) is text, as in Jailcat. The place of the code among the arguments is not kept: a launcher gives the fixed arguments first, then what the desktop opens (§21.4).
  - A program of snapd is one under `/snap/` or `/var/lib/snapd/` (§21.2); Jailcat knew only `/snap/bin/`.
  - A launcher in the user's folder of programs is known by its header in the first 512 bytes, not by its name (the user chooses the name); only that folder is looked at, because gtube writes launchers nowhere else in `PATH`.
  - The Tags are Jailcat's names: `HomeNotAbsolute`, `ScanCancelled`.

## Step 10.3: Icons with Tube's logo
- Date: 2026-11-29
- What was done: `assets/badge.svg` and `assets.Badge()`: Tube's logo in a circle with a white rim, 64 by 64, SVG 1.1, with the ids `tube-badge-sky` and `tube-badge-pipe` (`assets/README.md` says how it is made from `docs/logo.svg`; a test reads it as XML). `internal/core/icons`, from Jailcat's `icons`: `Lookup(ctx, dirs, theme, value)` finds the file of an application's icon by the Icon Theme Specification, the largest first, in the folders of `deskapps.Dirs`; `CurrentTheme(ctx, dirs)` reads the name of the user's theme from the settings files of GTK and KDE; `LoadTheme`; `Compose(ctx, source, badge, name, letter)` writes the icon of a launcher as SVG text: the source over a canvas of 128 (an SVG cleaned and nested, a PNG as a `data:` image), the badge at 45% over the lower right corner, and `<!-- tube-launcher: <name> -->` as the first child of the root. Without a source that can be used the icon is the letter icon of §21.5 (a rounded square whose color follows from a hash of the launcher's name, out of eight pairs that all have a contrast of 4.5 with the white letter), and `note` says why. The goldens were made again with the new badge and read; the tests of the cleaning (scripts, event attributes, references that leave the file, foreign objects, styles, id clashes, the limits) are Jailcat's.
- Checks: `scripts/checks.sh` passed
- Proofs: `docs/implemented-proof-images/10.3-icon-svg.png` (the golden `code.svg`), `10.3-icon-png.png` (`png.svg`), `10.3-icon-letter.png` (`letter-1.svg`), each made with `rsvg-convert -w 128` and looked at: Tube's logo is on the lower right corner of each
- Manual checks: none
- Differences from the plan or the spec:
  - **No error for an icon that is not there or cannot be used.** Jailcat made `IconNotFound`, `IconSourceUnsupported`, `LookupCanceled` and others in many places each, which Tube's rule of one Tag in one place does not allow, and Tube needs none of them as errors: `Lookup` gives the zero `Source` when nothing is found (a file or a theme that cannot be looked at is passed over), and `Compose` gives the letter icon with a `note` (`The application's icon cannot be used (it has no size), so the launcher's icon is a letter.`). The errors that are left are `IconLookupCancelled`, `IconComposeCancelled`, `IconNameInvalid` and `IconBadgeUnusable`, each made in one place.
  - **A launcher name has no two hyphens in a row** (SPEC §21.1, new): the name is written into a comment of the icon, and an XML comment cannot hold `--`. `Compose` refuses such a name (`IconNameInvalid`); step 10.4's `CheckName` and `DefaultName` follow (the plan says so now).
  - `letter` is the text whose first character is shown (the menu name), not one letter: `Compose` takes the first character that can be printed, in upper case, and `?` when there is none.
  - The badge keeps its own ids (`tube-badge-…`) in the icon; the ids of a source get `s` and eight hexadecimal digits of the source's hash before them, and the letter icon's id begins with `tube-letter-`, so the three cannot meet. A test puts a source with the badge's own id under the badge.
  - An `index.theme` of more than 1 MiB is not read, and at most 2,048 directories of a theme are kept (Jailcat had no limits there).
  - No test writes proof images: method F renders the goldens by hand.

## Step 10.4: Launchers
- Date: 2026-11-29
- What was done: `internal/core/launchers`. `CheckName` and `DefaultName` (`tube-` and the program's name brought down to `[a-z0-9-]`, a run of hyphens made one, `-2`, `-3` when taken; at most 64 characters), `CheckMenuName` and `DefaultMenuName` (the application's name and ` (Tube)`, at most 100 characters, one line, no control character). `Script` writes the program of a launcher, every word in POSIX single quotes (`shellquote.go`); `Entry` writes its desktop entry by the rules of SPEC §21.4 (what is copied, what never is, the actions that run the same program, `StartupWMClass`, `X-Tube-Launcher`), through `desktopentry`, so every value is escaped by that package. `Store` (`Open(configDir)`) keeps the records under `launchers/` of the configuration folder: `List` gives them sorted, a broken one with only its name and the reason in a sentence; `Install` looks at every target before it writes anything (missing, gtube's for this name, or anything else, which is `LauncherFileExists` with the path), then writes the icon, the program, the desktop entry and the record, each atomically with its mode (0644, 0755, 0644; 0700 and 0600 in the configuration folder), makes a folder of the desktop that is missing with 0755 whatever the umask is and leaves one that exists as it is, and removes what it wrote when a later write fails; `Remove` deletes the files of the record that still have the header, says which it left, and deletes the record's folder.
- Checks: `scripts/checks.sh` passed
- Proofs (method F): the golden files `internal/core/launchers/testdata/firefox.sh.golden` and `firefox.desktop.golden`, which are the text of SPEC §21.4 with the parts that its example leaves out (`GenericName`, the three actions):
  ```sh
  #!/bin/sh
  # Generated by Tube (gtube). Do not edit: change it in gtube.
  # tube-launcher: tube-firefox
  exec '/home/ada/go/bin/gtube' -- '/usr/bin/firefox' "$@"
  ```
  ```ini
  [Desktop Entry]
  # Generated by Tube (gtube). Do not edit: change it in gtube.
  # tube-launcher: tube-firefox
  Type=Application
  Name=Firefox (Tube)
  GenericName=Web Browser
  Comment=Browse the Web
  Exec=/home/ada/.local/bin/tube-firefox %u
  Icon=tube-firefox
  Categories=Network;WebBrowser;
  Keywords=web;browser;internet;
  Terminal=false
  StartupNotify=true
  StartupWMClass=firefox
  Actions=new-window;new-private-window;profile-manager-window;
  X-Tube-Launcher=tube-firefox

  [Desktop Action new-window]
  Name=New Window
  Exec=/home/ada/.local/bin/tube-firefox --new-window %u

  [Desktop Action new-private-window]
  Name=New Private Window
  Exec=/home/ada/.local/bin/tube-firefox --private-window %u

  [Desktop Action profile-manager-window]
  Name=Profile Manager
  Exec=/home/ada/.local/bin/tube-firefox --ProfileManager
  ```
  `code.sh.golden` and `code.desktop.golden` (an `Exec` with arguments of its own) and `curl.sh.golden` and `curl.desktop.golden` (a program of `PATH`) were read too. A test runs each written program with the real `/bin/sh` and a stand-in for gtube that prints its arguments: words with spaces, quotes, `$`, backticks, `%`, backslashes and letters that are not ASCII arrive as they were written.
- Manual checks: none
- Differences from the plan or the spec:
  - `Entry(spec, app, program)` takes the path of the launcher's program, which `Install` knows (the bin folder or the configuration folder) and `Spec` does not, and returns a `*desktopentry.Entry`, as `desktopentry.NewEntry` does.
  - `Install`, `Remove` and `List` are methods of `Store`, which holds the folder of the records; `Store.Now` is the clock of the record's `created` (the tests set it).
  - **The icon must name the launcher** (`LauncherIconUnmarked`): `Install` takes only an icon that has `<!-- tube-launcher: <name> -->` in its first lines, as `icons.Compose` writes it. Without the mark gtube would install a file that it could never write over or remove again.
  - **The icon is installed with the desktop entry only**, and an update deletes a file of the earlier install that the new one no longer has, when it still has the header (SPEC §21.4 says both now).
  - Tags that the plan does not name, each made in one place with a route test: `LauncherUnsupported` (an application that `deskapps` marked as not supported), `LauncherNowhere` (neither in the menu nor in the bin folder), `LauncherPathInvalid` (a path of gtube or of the application that is not absolute), `LauncherFolderFailed`, `LauncherListFailed`, `LauncherRecordEncodeFailed`, `LauncherRemoveCancelled`, `LauncherRemoveFailed`. `LauncherModeFailed` (the `chmod` of a file that was just written) is in `docs/ERROR-TAGS-UNTESTED.md`: a test cannot make it fail.
  - **A record is not trusted.** `Remove` checks the launcher's name before it joins it to a path, and deletes a file that the record names only when that file is a regular file with this launcher's header: a record that was changed to name the user's own file, a folder or the file of another launcher deletes nothing (a test of each). A broken record removes only its folder.
  - Limits: `List` gives at most 2,000 launchers, and a record of more than 64 KiB is a broken one.

## Step 10.5: The desk
- Date: 2026-11-29
- What was done: `internal/desk`, the sibling of `internal/app` for gtube's menu window. `desk.Open(ctx, Options{Env, Clock, Gtube})` reads the environment once (`deskapps.Resolve`, `storage.Resolve`, the locale) and the launchers, and creates nothing. `Desk` implements `desk.Desktop`: `Scan` (the applications, the user's icon theme and the launchers again; the list that it finds replaces the one before, and a scan that fails leaves it), `Snapshot` (every application with the names of its launchers, the launchers with the marks `application not found` and `made by another gtube`, a broken one with its reason, the bin folder as `~/.local/bin` and whether it is in `PATH`), `Search` (§21.3, with the marks), `Icon`, `InstalledIcon` and `LauncherIcon` (the pictures that the window draws), `Defaults` (a launcher name that no launcher has yet, and the menu name), `Install` (install and update), `Remove` (with the files that it left), `Subscribe` (after every scan, install and remove). `desk.Explain` gives a sentence for each Tag of the launchers (`"<path>" is already there and gtube did not make it. Choose another launcher name.`), followed by the Tag as `app.Explain` writes it; `desk.Sentences` lists them for the guide of step 11.1. `internal/desk/desktest`: `Fake`, with `Sample` (eight applications, four launchers), `Empty`, `Calls`, `Change`, `Emit`, `Fail` and `Block` as `apptest` has them; its `Install`, `Remove` and `Scan` change its snapshot as the desk would. `icons.Picture(ctx, source)` writes an icon for a window: the source over the canvas, read and cleaned as `Compose` does it, without a badge and without a mark.
- Checks: `scripts/checks.sh` passed
- Proofs: none (the step has no proof; the tests scan a desktop that they make under `t.TempDir()`, and install, update and remove there)
- Manual checks: none
- Differences from the plan or the spec:
  - **The sentences are in `internal/desk/explain.go`, not in `internal/app`.** The desk does not import `internal/app` (SPEC §4.1), the TUI never sees an error of a launcher, and the guide test of step 7.1 asks that `docs/GUIDE.md` has every sentence of `app.Sentences()`, which the guide gets for gtube only in step 11.1. That test passes unchanged.
  - **The ID of a program of `PATH` is `program/<name>`** in the snapshots and the commands of the desk (`program/curl`); an application of the menu keeps its desktop file ID. A desktop file ID has no `/`, so a program whose file is called `firefox.desktop` cannot be taken for the application.
  - **`Icon`, `InstalledIcon` and `LauncherIcon` give a `desk.Icon`** (the text of an SVG, or nothing), not bytes of any format: the window has one way to draw an icon, and it never gets a file of the machine as it is (SPEC §21.5 says so now). `InstalledIcon(ctx, name)` is new: the list of the launchers draws the icon as it is installed, read from the desk's own path for that name, not from a path of the record.
  - **`LauncherNameTaken`** (new, SPEC §21.4): `Install` refuses the name of a launcher of another application, or of a broken one. Without it the install would have been an update of the other application's launcher, since the files carry that name. Also new: `DeskAppNotFound` (a command for an application that the last scan did not find) and `LauncherNotFound` (a remove of a launcher that is not there).
  - `Defaults` reads memory only (the window calls it on the UI goroutine), so the name that it gives is free among the launchers; a file of someone else under that name is found by `Install` (`LauncherFileExists`).
  - The pictures of the applications' own icons are kept until the next scan, 32 MiB at most.
  - `Snapshot.Scanned` says whether a scan has ended, so that the window can tell "nothing was looked for yet" from "nothing was found".

## Step 10.6: The menu window
- Date: 2026-11-29
- What was done: `gtube` alone opens the menu window. `gui.Options`, `AppOpts` and `ShellOpts` got `Desk desk.Desktop`; with a desk and without an application the shell shows `Menu` (`internal/gui/menu.go`): the tabs `Apps`, `In the menu (n)` and `Profiles`, the last one with the pages of steps 9.2 and 9.3 as they are without an application. `menu_apps.go`: the search field (the desk is asked as the user types), `Refresh` (`Scan` in `State.GoErr`; `Looking for applications…` while it runs), the filters, `Show hidden applications`, and the list (a `ListView` builder; a row has the icon, the name, the program, and `in the menu` or `not supported`). `menu_installed.go`: the launchers with their icon as it is installed and the marks `application not found` and `made by another gtube`; a broken one says why. `menu_pane.go`: the right side, with the icon as it will be installed (asked again 300 ms of the clock after the last key, or when the focus leaves the fields), the two fields with the desk's defaults, the two marks, what there is to say (a terminal, a letter icon, a bin folder that is not in `PATH`, an application that gets no launcher), and `Install`, or `Update` and `Remove` (after the question `Remove "Firefox (Tube)" from the menu? The application itself stays.`); the green and the red line are under the pane. `appicon.go` draws a picture of the desk with Glutter's `svg` package, in a cache scope of 32 MiB, and a plain sign when there is none or it cannot be drawn; such a failure is logged once for each icon. `cmd/gtube`: without an application it opens the desk with the environment and `os.Executable` (`GtubeExecutableUnknown` when the program cannot say where it is), runs no `sandbox.Check`, and ends with status 0 when the window is closed; an error of the desk before the window is shown in the error window with the desk's sentence.
- Checks: `scripts/checks.sh` passed
- Proofs: `docs/implemented-proof-images/10.6-menu.png` (method W: the Apps tab over the fake desk, Thunderbird selected, the pane with its defaults and `Install`); `10.6-gtube.png` (method G: the real gtube with no arguments, isolated, in the headless compositor, with `scripts/testdata/desktop` as its desktop, after a click on the first application: the list with the SVG icon of `Globe` and the PNG icon of `Notes`, and the pane with Globe's icon and Tube's logo over its lower right corner). Both were looked at; the four new golden images (`menu-apps`, `menu-apps-dark`, `menu-pane`, `menu-installed`) too.
- Manual checks: pending, see docs/MANUAL-CHECKS.md (a launcher for Firefox in the menu of the real desktop)
- Differences from the plan or the spec:
  - **A display test that the plan does not name**: `cmd/gtube/menu_display_test.go` (`tube_display`) runs the real gtube alone in the headless compositor over the fixture desktop, clicks the first application and `Install` with the virtual pointer, and reads the program, the menu entry, the icon and the record that gtube wrote into the folders of the test, and that it wrote nothing else. Its picture after the install was looked at (the row says `in the menu`, the tab `In the menu (1)`, the buttons are `Update` and `Remove`, and the green line says `Installed tube-globe: look for "Globe (Tube)" in the menu.`); it is not kept, since the step names two proofs. "gtube puts an application in the menu" is shown by it, not only by the widget tests over the fake desk.
  - **gtube alone never lists the machine in a test or a proof**: `scripts/gui-proof.sh` gives a gtube without arguments the `bin/` of the `--desktop` fixture as its `PATH` (with an application `PATH` stays, since the application is a program of the machine), and the display tests of gtube alone give it an empty `PATH` or the fixture's. `scripts/testdata/desktop` is the fixture: two applications, their icons (one SVG, one PNG) and three programs that do nothing.
  - The golden of the dark window is `menu-apps-dark.png`, as `profiles-dark.png` is.
  - The bar says `Applications through a VPN` (SPEC §21.6 says so now), and the three tabs are across the window, not over the left side only: the Profiles tab uses the whole window.
  - The Shell shows the menu only while no application is known: a snapshot with an application to run shows the profiles page of step 9.2 whatever desk was given (a test).
  - `State.GoErr` of Glutter is what hands a command over (as in the windows of M9); there is no `internal/gui/work.go`.
  - `desk.IsNameInvalid` is new: the window puts the sentence of a launcher name that is none under the field, and `internal/gui` may not import the launchers of the core to ask for the Tag.
  - A selected row of the two lists has a background, besides the color of its text.

## Step 11.1: The documents, Soft and the release build
- Date: 2026-11-29
- What was done: `README.md` has gtube after Tube: what it is, the two ways to start it, a picture of each window (`docs/gtube-menu.png`: gtube alone over the fixture desktop, after a click on the first application; `docs/gtube-profiles.png`: `gtube ping` with the three profiles of the fixtures; both made by `scripts/gui-proof.sh` and looked at), what it needs, how to install it (`go install`, Soft), and `NOTICE` beside the license. `docs/GUIDE.md` has "gtube: Tube with windows" with the headings *Putting an application in the menu*, *Starting it and selecting the VPN*, *The window while it runs, and the tray*, *Removing it again* and *What gtube writes and where*, the sentences of the errors of the menu under "What the errors mean", and the records in the table of Tube's files. `docs/SECURITY.md` has "gtube": an entry holds no secret and runs only gtube, gtube writes over nothing that it did not make, the files of the desktop are hostile text, an icon keeps no script, each with the tests that show it, and what gtube does not promise. `soft.toml` names gtube as `Tube` and the terminal UI as `Tube (terminal)` (SPEC §21.7). `scripts/build-release.sh` puts `NOTICE` into every archive and `gtube` into the Linux ones. `internal/archtest`: the guide test also asks for every sentence of `desk.Sentences()`; the release test expects the new contents, and that the unpacked `gtube --version` prints `gtube 9.9.9`.
- Checks: `scripts/checks.sh` passed; `scripts/heavy.sh -- go test -tags tube_release -run Release ./internal/archtest` passed (the four archives, built twice with the same sums). Not run, because they need the Mac: `scripts/checks.sh` on macOS, `scripts/mac-root.sh`, `scripts/linux-vm-tests.sh`. Nothing of this step changes code that builds for macOS but the release script, whose macOS archives the release test of this machine builds and lists (`LICENSE`, `NOTICE`, `README.md`, `tube`).
- Proofs: none (the step has no proof; the two pictures of the README are named above)
- Manual checks: pending, see docs/MANUAL-CHECKS.md (gtube installed with Soft; the items of steps 9.6 and 10.6 are still there)
- Differences from the plan or the spec:
  - **`NOTICE` is in the archives of macOS too**, not only in the Linux ones: it names what `tube` is built from as well.
  - `NOTICE` said `docs/SPEC.md D39` for the code that is taken from Jailcat; the decision is D48 since gtube's numbers moved after macOS's (the script that renumbered looked only at `.md`, `.go` and `.sh` files).
  - The pictures of the README are `docs/gtube-menu.png` and `docs/gtube-profiles.png`, new files made for it: a proof of a step is never used again.
  - The tag `v0.11.0` of M10 is on the commit of step 10.6, one before "Start developing 0.12.0", where the earlier milestones have theirs (on the commit that starts the next version). The two commits differ only in `devVersion`. It was published that way and is not moved.
