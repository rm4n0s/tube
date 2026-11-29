// SPDX-License-Identifier: GPL-2.0-only

//go:build darwin

package helper

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/helperwire"
	"golang.org/x/sys/unix"
)

// sent is a signal that the fake machine was asked to send.
type sent struct {
	pid int
	sig unix.Signal
}

// fakeMachine is the machine of the tests: devices are socket pairs, pf is a map of anchors,
// the processes of a group are a list that a signal shortens.
type fakeMachine struct {
	t  *testing.T
	mu sync.Mutex
	// devices are the far ends of the devices, by name.
	devices map[string]int
	next    int
	// addrs are the devices' networks; olds are the old networks that SetAddresses was given.
	addrs map[string]helperwire.Network
	olds  []*helperwire.Network
	// loaded are the anchors' rules; written, when set for an anchor, is what pf writes back
	// in place of what was loaded (a test that changed the rules).
	loaded  map[string]string
	written map[string]string
	flushed []string
	pfOn    bool
	tokens  int
	held    map[string]bool
	given   []string
	procs   map[uint32][]int
	// stubborn processes do not end on SIGTERM.
	stubborn map[int]bool
	signals  []sent
	// failLoad makes LoadRules fail.
	failLoad bool
}

// newFake is a fake machine with pf off and no process.
func newFake(t *testing.T) *fakeMachine {
	f := &fakeMachine{t: t, devices: map[string]int{}, next: 10, addrs: map[string]helperwire.Network{},
		loaded: map[string]string{}, written: map[string]string{}, held: map[string]bool{},
		procs: map[uint32][]int{}, stubborn: map[int]bool{}}
	t.Cleanup(func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, fd := range f.devices {
			_ = unix.Close(fd)
		}
	})
	return f
}

func (f *fakeMachine) OpenDevice() (int, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		f.t.Fatal(err)
	}
	name := "utun" + strconv.Itoa(f.next)
	f.next++
	f.devices[name] = fds[1]
	return fds[0], name, nil
}

func (f *fakeMachine) SetAddresses(_ context.Context, device string, old *helperwire.Network, n helperwire.Network) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.addrs[device] = n
	f.olds = append(f.olds, old)
	return nil
}

func (f *fakeMachine) LoadRules(_ context.Context, anchor, rules string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failLoad {
		return errors.New("FakeLoadFailed", "pfctl refused the rules", "anchor", anchor)
	}
	f.loaded[anchor] = rules
	delete(f.written, anchor)
	return nil
}

// writtenBack is rules as pfctl writes them back (§19.6): a line for each protocol, "all" for
// "from any to any", "group = G".
func writtenBack(rules string) string {
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(rules), "\n") {
		if l == "" {
			continue
		}
		l = strings.ReplaceAll(l, "from any to any", "all")
		l = strings.ReplaceAll(l, "group !=", "group_not")
		l = strings.ReplaceAll(l, " group ", " group = ")
		l = strings.ReplaceAll(l, "group_not", "group !=")
		if strings.Contains(l, "{ tcp udp }") {
			out = append(out, strings.Replace(l, "{ tcp udp }", "tcp", 1), strings.Replace(l, "{ tcp udp }", "udp", 1))
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

func (f *fakeMachine) Rules(_ context.Context, anchor string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if w, ok := f.written[anchor]; ok {
		return w, nil
	}
	return writtenBack(f.loaded[anchor]), nil
}

func (f *fakeMachine) FlushRules(_ context.Context, anchor string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.loaded, anchor)
	f.flushed = append(f.flushed, anchor)
	return nil
}

func (f *fakeMachine) TakePF(context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokens++
	t := strconv.Itoa(f.tokens)
	f.held[t] = true
	f.pfOn = true
	return t, nil
}

func (f *fakeMachine) GivePF(_ context.Context, token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.held, token)
	f.given = append(f.given, token)
	if len(f.held) == 0 {
		f.pfOn = false
	}
	return nil
}

func (f *fakeMachine) PFEnabled(context.Context) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pfOn, nil
}

func (f *fakeMachine) Processes(gid uint32) ([]int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int(nil), f.procs[gid]...), nil
}

func (f *fakeMachine) Kill(pid int, sig unix.Signal) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.signals = append(f.signals, sent{pid, sig})
	if sig == unix.SIGTERM && f.stubborn[pid] {
		return nil
	}
	for gid, pids := range f.procs {
		for i, p := range pids {
			if p == pid {
				f.procs[gid] = append(pids[:i:i], pids[i+1:]...)
				break
			}
		}
	}
	return nil
}

// setProcs gives the group processes.
func (f *fakeMachine) setProcs(gid uint32, pids ...int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.procs[gid] = pids
}

// state returns a copy of what the tests look at.
func (f *fakeMachine) state() (loaded map[string]string, signals []sent, held int, given []string, pfOn bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	loaded = map[string]string{}
	for k, v := range f.loaded {
		loaded[k] = v
	}
	return loaded, append([]sent(nil), f.signals...), len(f.held), append([]string(nil), f.given...), f.pfOn
}

// device is the far end of a device.
func (f *fakeMachine) device(name string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.devices[name]
}
