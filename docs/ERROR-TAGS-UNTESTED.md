# Error Tags without a test

Every error Tag has a test that asserts its route (CLAUDE.md "Definition of done"). The Tags listed here are the only exceptions: failures that a test cannot make happen. `scripts/error-tags.sh --untested` leaves them out, and a test of `internal/archtest` fails when a Tag is listed here although a test asserts it. One line per Tag, as "- `Tag`: reason".

- `HelperAcceptFailed`: `accept` on the helper's listening socket fails only when the listener was closed, which is the end of `Serve` and not an error, or when the process is out of descriptors, which a test cannot cause without breaking the rest of the test process
- `HelperAddress6Failed`: the helper gives `ifconfig` only an address of the inet6 family that `helperwire` checked, on a device that it just made and gave an inet address; the call fails only when the device vanished between the two calls
- `HelperBootoutFailed`: `launchctl bootout` of a label that `launchctl print` just showed loaded fails only when launchd itself fails; a test cannot make that happen without touching the machine's other services
- `HelperBootstrapFailed`: `launchctl bootstrap` of the plist that `Install` just wrote and `plutil` accepts (`TestPlist`) fails only when launchd itself fails; making it fail on purpose needs a broken label, which would make `launchctl bootout` act on the whole system domain
- `HelperDescriptorFailed`: the kernel builds the control message of `SCM_RIGHTS`; with room for more descriptors than one send may carry (254 on macOS, 253 on Linux), it is never cut and always parses
- `HelperDescriptorsCut`: the buffer of `readFull` has room for more descriptors than one send may carry, so the kernel never cuts the control data (`MSG_CTRUNC`); `TestMoreDescriptorsThanOne` sends the most that Linux allows
- `HelperDeviceNameInvalid`: the kernel names every utun device "utun" and a number; `TestValidDevice` tests the check itself
- `HelperDeviceSocketFailed`: `socket(AF_SYSTEM, SOCK_DGRAM, SYSPROTO_CONTROL)` fails only when the process is out of descriptors or memory, which a test cannot cause without breaking the rest of the test process
- `HelperExecutableFailed`: `os.Executable` fails only when the kernel cannot say where the running program is, which does not happen on macOS
- `HelperGroupDeleteFailed`: `dscl . -delete` of a group that `dscl . -list` just showed fails only when Directory Services itself fails
- `HelperGroupFailed`: `dscl . -create` of a group with a name and a group id that are free (the install picks them from `dscl . -list`) fails only when Directory Services itself fails
- `HelperGroupsReadFailed`: `dscl . -list /Groups PrimaryGroupID` fails only when Directory Services itself fails
- `HelperMessageEncodeFailed`: `json.Marshal` of a `Message`, a struct of strings, numbers, byte slices, prefixes and a map of strings, cannot fail
- `HelperNoAnswer`: setting the deadline of a unix socket that was just connected does not fail
- `HelperPFTokenNotGiven`: `pfctl -E` that succeeds always writes the line of its token; a test cannot make it leave it out
- `HelperPeerCredFailed`: `getsockopt(LOCAL_PEERCRED)` on a unix socket that was just accepted does not fail
- `HelperPeerNoGroup`: the kernel always gives the groups of the peer with `LOCAL_PEERCRED`, at least its effective group
- `HelperProcessesFailed`: the `kern.proc.all` sysctl does not fail for a reader with the memory to hold its answer
- `HelperSocketModeFailed`: `chmod` by root of the socket that `listen` just made does not fail
- `KeeperMountPrivateFailed`: the keeper owns its new mount namespace, and making its mounts private there does not fail
- `NetlinkBindFailed`: binding a netlink socket with port id 0 lets the kernel choose a free one, which does not fail
- `NetlinkSocketFailed`: `socket(AF_NETLINK, SOCK_RAW, NETLINK_ROUTE)` fails only when the process is out of file descriptors or memory, which a test cannot cause without breaking the rest of the test process
- `ProfileMetaEncodeFailed`: `json.MarshalIndent` of `meta`, a struct of strings, an int and times, cannot fail
- `ProfileRandomFailed`: `crypto/rand.Read` never returns an error since Go 1.24; it crashes the program instead
- `PtyGrantFailed`: on macOS, granting a master side that was just opened (`TIOCPTYGRANT`) does not fail
- `PtyNonblockFailed`: `fcntl(F_SETFL, O_NONBLOCK)` on a descriptor that was just opened does not fail
- `PtyNumberFailed`: asking a master side that was just opened for its number (`TIOCGPTN`) or, on macOS, its name (`TIOCPTYGNAME`) does not fail
- `PtyOpenFailed`: opening `/dev/ptmx` fails only on a system without pseudo-terminals or out of file descriptors; the path is fixed
- `PtySlaveOpenFailed`: the slave side of a pseudo-terminal that was just unlocked can be opened; only a lack of file descriptors makes it fail
- `PtyUnlockFailed`: unlocking a master side that was just opened (`TIOCSPTLCK`, on macOS `TIOCPTYUNLK`) does not fail
- `SandboxMessageEncodeFailed`: `json.Marshal` of a message, a struct of strings and a map of strings, cannot fail
- `SandboxReceiveFailed`: `recvmsg` on a socket pair fails only when the socket is closed, which has its own Tag (`SandboxSocketClosed`)
- `SandboxSocketFailed`: `net.FileConn` of a socket of AF_UNIX fails only when the process is out of file descriptors
- `SandboxSocketPairFailed`: `socketpair(AF_UNIX, SOCK_SEQPACKET)` fails only when the process is out of file descriptors or memory
