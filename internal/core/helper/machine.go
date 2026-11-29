// SPDX-License-Identifier: GPL-2.0-only

//go:build darwin

package helper

import (
	"bytes"
	"context"
	"net/netip"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/helperwire"
	"golang.org/x/sys/unix"
)

// Machine is what the helper does to the machine (docs/SPEC.md §19.6, §19.7, §19.10): the
// devices, the rules of pf and the processes of a group. The helper runs on RealMachine; its
// tests give it a fake.
type Machine interface {
	// OpenDevice makes a utun device and returns a descriptor of it and its name.
	OpenDevice() (fd int, name string, err error)
	// SetAddresses gives the device the tunnel's addresses, with itself as the other end, and
	// its MTU; old is what an earlier call gave it, or nil.
	SetAddresses(ctx context.Context, device string, old *helperwire.Network, n helperwire.Network) error
	// LoadRules replaces the rules of the anchor with rules, at once.
	LoadRules(ctx context.Context, anchor, rules string) error
	// Rules returns the rules of the anchor as pf writes them back, one per line, without the
	// lines about ALTQ.
	Rules(ctx context.Context, anchor string) (string, error)
	// FlushRules removes every rule of the anchor.
	FlushRules(ctx context.Context, anchor string) error
	// TakePF turns pf on, for the helper, and returns the token that gives it back.
	TakePF(ctx context.Context) (token string, err error)
	// GivePF gives the token back: pf goes back to what it was for everything else.
	GivePF(ctx context.Context, token string) error
	// PFEnabled says whether pf is on.
	PFEnabled(ctx context.Context) (bool, error)
	// Processes returns the processes whose effective, real or saved group is gid.
	Processes(gid uint32) ([]int, error)
	// Kill sends the signal to the process; a process that is gone already is not an error.
	Kill(pid int, sig unix.Signal) error
}

// The Tags of RealMachine's errors.
const (
	TagDeviceFailed       = "HelperDeviceFailed"
	TagDeviceSocketFailed = "HelperDeviceSocketFailed"
	TagAddressFailed      = "HelperAddressFailed"
	TagRulesLoadFailed    = "HelperRulesLoadFailed"
	TagRulesReadFailed    = "HelperRulesReadFailed"
	TagRulesFlushFailed   = "HelperRulesFlushFailed"
	TagPFTakeFailed       = "HelperPFTakeFailed"
	TagPFGiveFailed       = "HelperPFGiveFailed"
	TagPFStatusFailed     = "HelperPFStatusFailed"
	TagProcessesFailed    = "HelperProcessesFailed"
	TagKillFailed         = "HelperKillFailed"
	TagPFTokenNotGiven    = "HelperPFTokenNotGiven"
	TagDeviceNameInvalid  = "HelperDeviceNameInvalid"
	TagDeviceNotUtun      = "HelperDeviceNotUtun"
	TagAddressDelete      = "HelperAddressDeleteFailed"
	TagAddress6Failed     = "HelperAddress6Failed"
)

// The utun control of <sys/kern_control.h> and <net/if_utun.h>.
const (
	sysprotoControl = 2
	utunOptIfname   = 2
	utunControl     = "com.apple.net.utun_control"
)

// pathEnv is the whole environment of a program that the helper runs (§19.3).
const pathEnv = "PATH=/usr/bin:/bin:/usr/sbin:/sbin"

// tokenLine is the line of `pfctl -E` with the token.
var tokenLine = regexp.MustCompile(`Token : (\d+)`)

// RealMachine is the Machine of macOS: utun devices, /sbin/ifconfig and /sbin/pfctl.
type RealMachine struct{}

// run runs a program that the helper may run (§19.3), with input on its standard input,
// and returns what it wrote. The programs are named by their paths, as literals, at each call
// (archtest rule 5).
func run(cmd *exec.Cmd, input string) (string, error) {
	cmd.Env = []string{pathEnv}
	cmd.Stdin = strings.NewReader(input)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return strings.TrimSpace(out.String()), err
}

// OpenDevice makes a utun device with the unit that the kernel picks (§19.7). The descriptor is
// close-on-exec.
func (RealMachine) OpenDevice() (int, string, error) {
	fd, err := unix.Socket(unix.AF_SYSTEM, unix.SOCK_DGRAM, sysprotoControl)
	if err != nil {
		return -1, "", errors.NewErr(TagDeviceSocketFailed, err)
	}
	// macOS has no SOCK_CLOEXEC; nothing that the helper runs may get the device.
	unix.CloseOnExec(fd)
	info := &unix.CtlInfo{}
	copy(info.Name[:], utunControl)
	err = unix.IoctlCtlInfo(fd, info)
	if err == nil {
		err = unix.Connect(fd, &unix.SockaddrCtl{ID: info.Id, Unit: 0})
	}
	var name string
	if err == nil {
		name, err = unix.GetsockoptString(fd, sysprotoControl, utunOptIfname)
	}
	if err != nil {
		// The device was not made; its descriptor is not wanted.
		_ = unix.Close(fd)
		return -1, "", errors.NewErr(TagDeviceFailed, err)
	}
	if !validDevice(name) {
		_ = unix.Close(fd)
		return -1, "", errors.New(TagDeviceNameInvalid, "the kernel named the device unexpectedly", "name", name)
	}
	return fd, name, nil
}

// validDevice says whether name is a utun device's name: "utun" and a number.
func validDevice(name string) bool {
	n, ok := strings.CutPrefix(name, "utun")
	if !ok || n == "" || len(n) > 5 {
		return false
	}
	_, err := strconv.ParseUint(n, 10, 16)
	return err == nil && (n == "0" || n[0] != '0')
}

// SetAddresses runs ifconfig: the IPv4 address A as "inet A A", the IPv6 address B as "inet6
// B prefixlen 128", the MTU, and up (§19.7). The addresses of old that n does not have are
// removed first.
func (RealMachine) SetAddresses(ctx context.Context, device string, old *helperwire.Network, n helperwire.Network) error {
	if !validDevice(device) {
		return errors.New(TagDeviceNotUtun, "not a utun device", "name", device)
	}
	if old != nil {
		for _, p := range old.Addrs {
			if contains(n.Addrs, p.Addr()) {
				continue
			}
			family := "inet"
			if p.Addr().Is6() {
				family = "inet6"
			}
			if out, err := run(exec.CommandContext(ctx, "/sbin/ifconfig", device, family, p.Addr().String(), "delete"), ""); err != nil {
				return errors.NewErr(TagAddressDelete, err).SetMetadata("device", device, "address", p.Addr().String(), "output", out)
			}
		}
	}
	args := []string{device}
	if a := n.Addr4(); a.IsValid() {
		args = append(args, "inet", a.String(), a.String())
	}
	args = append(args, "mtu", strconv.Itoa(n.MTU), "up")
	if out, err := run(exec.CommandContext(ctx, "/sbin/ifconfig", args...), ""); err != nil {
		return errors.NewErr(TagAddressFailed, err).SetMetadata("device", device, "output", out)
	}
	if b := n.Addr6(); b.IsValid() {
		if out, err := run(exec.CommandContext(ctx, "/sbin/ifconfig", device, "inet6", b.String(), "prefixlen", "128"), ""); err != nil {
			return errors.NewErr(TagAddress6Failed, err).SetMetadata("device", device, "address", b.String(), "output", out)
		}
	}
	return nil
}

// contains says whether one of the prefixes has the address.
func contains(ps []netip.Prefix, a netip.Addr) bool {
	for _, p := range ps {
		if p.Addr() == a {
			return true
		}
	}
	return false
}

// LoadRules loads the anchor whole from standard input (§19.6).
func (RealMachine) LoadRules(ctx context.Context, anchor, rules string) error {
	if out, err := run(exec.CommandContext(ctx, "/sbin/pfctl", "-a", anchor, "-f", "-"), rules); err != nil {
		return errors.NewErr(TagRulesLoadFailed, err).SetMetadata("anchor", anchor, "output", out)
	}
	return nil
}

// Rules runs pfctl -s rules on the anchor.
func (RealMachine) Rules(ctx context.Context, anchor string) (string, error) {
	cmd := exec.CommandContext(ctx, "/sbin/pfctl", "-a", anchor, "-s", "rules")
	cmd.Env = []string{pathEnv}
	// Only standard output: pfctl writes its notes (ALTQ) on standard error.
	out, err := cmd.Output()
	if err != nil {
		return "", errors.NewErr(TagRulesReadFailed, err).SetMetadata("anchor", anchor)
	}
	var keep []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.Contains(l, "ALTQ") {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "\n"), nil
}

// FlushRules runs pfctl -F all on the anchor.
func (RealMachine) FlushRules(ctx context.Context, anchor string) error {
	if out, err := run(exec.CommandContext(ctx, "/sbin/pfctl", "-a", anchor, "-F", "all"), ""); err != nil {
		return errors.NewErr(TagRulesFlushFailed, err).SetMetadata("anchor", anchor, "output", out)
	}
	return nil
}

// TakePF runs pfctl -E and reads the token.
func (RealMachine) TakePF(ctx context.Context) (string, error) {
	out, err := run(exec.CommandContext(ctx, "/sbin/pfctl", "-E"), "")
	if err != nil {
		return "", errors.NewErr(TagPFTakeFailed, err).SetMetadata("output", out)
	}
	m := tokenLine.FindStringSubmatch(out)
	if m == nil {
		return "", errors.New(TagPFTokenNotGiven, "pfctl -E gave no token", "output", out)
	}
	return m[1], nil
}

// GivePF runs pfctl -X with the token.
func (RealMachine) GivePF(ctx context.Context, token string) error {
	if out, err := run(exec.CommandContext(ctx, "/sbin/pfctl", "-X", token), ""); err != nil {
		return errors.NewErr(TagPFGiveFailed, err).SetMetadata("token", token, "output", out)
	}
	return nil
}

// PFEnabled reads pfctl -s info.
func (RealMachine) PFEnabled(ctx context.Context) (bool, error) {
	cmd := exec.CommandContext(ctx, "/sbin/pfctl", "-s", "info")
	cmd.Env = []string{pathEnv}
	out, err := cmd.Output()
	if err != nil {
		return false, errors.NewErr(TagPFStatusFailed, err)
	}
	for _, l := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "Status: Enabled") {
			return true, nil
		}
	}
	return false, nil
}

// Processes reads kern.proc.all (§19.4).
func (RealMachine) Processes(gid uint32) ([]int, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, errors.NewErr(TagProcessesFailed, err)
	}
	var pids []int
	for i := range procs {
		p := &procs[i]
		if p.Proc.P_pid <= 0 {
			continue
		}
		e := &p.Eproc
		if (e.Ucred.Ngroups > 0 && e.Ucred.Groups[0] == gid) || e.Pcred.P_rgid == gid || e.Pcred.P_svgid == gid {
			pids = append(pids, int(p.Proc.P_pid))
		}
	}
	return pids, nil
}

// Kill sends the signal.
func (RealMachine) Kill(pid int, sig unix.Signal) error {
	if err := unix.Kill(pid, sig); err != nil && !errors.Is(err, unix.ESRCH) {
		return errors.NewErr(TagKillFailed, err).SetMetadata("pid", pid, "signal", sig.String())
	}
	return nil
}
