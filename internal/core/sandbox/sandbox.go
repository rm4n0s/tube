// SPDX-License-Identifier: GPL-2.0-only

// Package sandbox is the namespace in which the application runs (docs/SPEC.md §8): Tube starts
// itself again as the keeper, in a new user, network and mount namespace; the keeper makes the
// TUN device and gives its descriptor to Tube, sets up the network and the names, and starts the
// application. Tube and the keeper talk over a socket pair.
//
// This file is the API, the same on every system. On Linux the namespace is made as above
// (the _linux.go files). On macOS there is no namespace (docs/SPEC.md §19): Tube asks the helper
// for a slot, gets its utun device, and starts the application through the slot's launcher,
// whose group pf sends into the device (the _darwin.go files).
package sandbox

import (
	"os"
	"time"
)

// The Tags of Tube's side of the namespace.
const (
	TagStartCancelled      = "SandboxStartCancelled"
	TagSocketPairFailed    = "SandboxSocketPairFailed"
	TagSocketFailed        = "SandboxSocketFailed"
	TagUserNamespaceDenied = "SandboxUserNamespaceDenied"
	TagKeeperStartFailed   = "SandboxKeeperStartFailed"
	TagTunUnavailable      = "SandboxTunUnavailable"
	TagKeeperFailed        = "SandboxKeeperFailed"
	TagProtocolError       = "SandboxProtocolError"
	TagKeeperExit          = "SandboxKeeperExit"
	TagKeeperSilent        = "SandboxKeeperSilent"
	TagCancelled           = "SandboxCancelled"
	TagConfigureFailed     = "SandboxConfigureFailed"
	TagAppNotFound         = "SandboxAppNotFound"
	TagAppNotExecutable    = "SandboxAppNotExecutable"
	TagRunFailed           = "SandboxRunFailed"
	TagKeeperLost          = "SandboxKeeperLost"
)

// The Tags of macOS (docs/SPEC.md §19). They are declared on every system, so that the
// sentences of the errors are too.
const (
	TagMacHelperNotInstalled = "MacHelperNotInstalled"
	TagMacHelperOtherVersion = "MacHelperOtherVersion"
	TagMacHelperRefused      = "MacHelperRefused"
	TagMacHelperSilent       = "MacHelperSilent"
	TagMacHelperCancelled    = "MacHelperCancelled"
	TagMacHelperProtocol     = "MacHelperProtocol"
	TagMacHelperLost         = "MacHelperLost"
	TagMacNoFreeSlot         = "MacNoFreeSlot"
	TagMacOpenFailed         = "MacOpenFailed"
	TagMacOpenedInvalid      = "MacOpenedInvalid"
	TagMacRulesGone          = "MacRulesGone"
	TagMacProbeNotSeen       = "MacProbeNotSeen"
	TagMacLauncherPipeFailed = "MacLauncherPipeFailed"
	TagMacLauncherTellFailed = "MacLauncherTellFailed"
	TagMacLauncherEnded      = "MacLauncherEnded"
	TagMacLauncherGoFailed   = "MacLauncherGoFailed"
	TagMacRunCancelled       = "MacRunCancelled"
	TagMacSignalFailed       = "MacSignalFailed"
	TagMacNoICMP             = "MacNoICMP"
	TagMacLaunchFailed       = "MacLaunchFailed"
	TagMacSocksStartFailed   = "MacSocksStartFailed"
	TagMacSocksNotReady      = "MacSocksNotReady"
	TagMacTokenFailed        = "MacTokenFailed"
	TagMacUserJSFailed       = "MacUserJSFailed"
)

// Options say how the namespace is started.
type Options struct {
	// Path is the application, as an absolute path; "" for a check (docs/SPEC.md §8.8).
	Path string
	// Argv is the application's argv, argv[0] included.
	Argv []string
	// Env is the environment of the keeper and the application; nil is os.Environ().
	Env []string
	// Dir is the working folder; "" is Tube's.
	Dir string
	// Stdin, Stdout and Stderr are the streams of the keeper and the application; nil is
	// Tube's own.
	Stdin, Stdout, Stderr *os.File
	// Exe is the binary to start as the keeper; "" is /proc/self/exe.
	Exe string
	// StepTimeout is how long the keeper has to answer; 0 is 10 seconds.
	StepTimeout time.Duration
	// KillDelay is the time between SIGTERM and SIGKILL to the application; 0 is 5 seconds.
	KillDelay time.Duration
	// Terminal makes the application the leader of a new session whose controlling terminal
	// is Stdin, which must then be a terminal (the slave side of a pty). Without it the
	// application stays in Tube's session and process group, on Tube's terminal.
	Terminal bool
	// Version is Tube's version, which macOS's helper must have too (docs/SPEC.md §19.11);
	// Linux does not use it.
	Version string
	// TempDir is a folder of Tube's for the keeper's files (a resolv.conf that is mounted
	// over the machine's); "" when there is none, which works only on a machine whose
	// resolv.conf leads into a folder that the keeper covers (docs/SPEC.md §8.4).
	TempDir string
	// OwnProfile is the folder of the profile that Tube keeps for Firefox or Thunderbird
	// (docs/SPEC.md §8.7) when the application runs on it, else "". On macOS its user.js is
	// written at each start (§19.9); Linux does not use it.
	OwnProfile string
}

// Sandbox is a running application and its device. It is declared, with its methods
// (Configure, Run, Signal, Wait, Device and Close), Start and Check, in the file of each system:
// sandbox_linux.go, sandbox_darwin.go. Check says whether this machine allows what Tube needs
// (docs/SPEC.md §8.8, §19.11).
