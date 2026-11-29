// SPDX-License-Identifier: GPL-2.0-only

package sandbox

import (
	"bufio"
	"context"
	"crypto/rand"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/core/helperwire"
	"github.com/rm4n0s/tube/internal/core/sanitize"
	"github.com/rm4n0s/tube/internal/core/socks"
	"github.com/rm4n0s/tube/internal/core/vpn"
	"golang.org/x/sys/unix"
)

// The defaults of Options, and the times of docs/SPEC.md §19.8 and §19.10.
const (
	defaultStepTimeout = 10 * time.Second
	defaultKillDelay   = 5 * time.Second
	// probeTimeout is how long Run waits for the launcher's probe.
	probeTimeout = 3 * time.Second
	// brokenGrace is how long Wait waits for a broken message after the application was
	// killed: the helper kills the group before it tells Tube.
	brokenGrace = time.Second
)

// helperSocket is the helper's socket, which the tests replace.
var helperSocket = helperwire.Socket

// maxHelperText is the length of a text of the helper in an error.
const maxHelperText = 300

// The bytes that Tube writes on the launcher's descriptor 3 (§19.8): the slot, the token and
// the nonce, then "go".
const (
	headerLen = 1 + helperwire.TokenSize + NonceSize
	goByte    = 'g'
)

// helperReply is a message of the helper and the descriptor that came with it, or -1.
type helperReply struct {
	m  helperwire.Message
	fd int
}

// replyBuffer is how many answers of the helper wait for their request. One request is in
// flight at a time; the room is for late answers, which are dropped when they are read.
const replyBuffer = 8

// link is a connection to the helper (§19.5). A reader hands its answers to replies, closes
// broken when the helper says that the rules stopped working, and closes gone when the
// connection can no longer be read; readErr says why.
type link struct {
	conn    *net.UnixConn
	timeout time.Duration
	replies chan helperReply

	brokenOnce sync.Once
	broken     chan struct{}
	reason     string

	gone    chan struct{}
	readErr error

	// reqMu lets one request be in flight; seq is the number of the last one.
	reqMu sync.Mutex
	seq   int
}

// dialHelper connects to the helper and starts reading its messages.
func dialHelper(ctx context.Context, timeout time.Duration) (*link, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", helperSocket)
	if err != nil {
		return nil, errors.New(TagMacHelperNotInstalled, "Tube needs its helper on macOS. Install it once with: sudo tube --install-helper",
			"socket", helperSocket, "cause", err.Error())
	}
	l := &link{
		// A connection to a unix socket is a *net.UnixConn.
		conn: c.(*net.UnixConn), timeout: timeout, replies: make(chan helperReply, replyBuffer),
		broken: make(chan struct{}), gone: make(chan struct{}),
	}
	// The reader is handed to its goroutine through errors.Async: the route of the error that
	// ends the reading starts here.
	read := errors.Async(l.read)
	go func() {
		l.readErr = read()
		close(l.gone)
	}()
	return l, nil
}

// read reads every message of the helper until the connection closes: broken closes broken,
// every other one goes to replies. Only an opened message keeps its descriptor.
func (l *link) read() error {
	for {
		m, fd, err := helperwire.Read(l.conn)
		if err != nil {
			return err
		}
		if fd >= 0 && m.Type != helperwire.TypeOpened {
			_ = unix.Close(fd) // only the device is ever wanted
			fd = -1
		}
		if m.Type == helperwire.TypeBroken {
			l.brokenOnce.Do(func() {
				l.reason = sanitize.Display(m.Reason, maxHelperText)
				close(l.broken)
			})
			continue
		}
		select {
		case l.replies <- helperReply{m, fd}:
		default:
			// Nobody can be waiting for this many answers.
			if fd >= 0 {
				_ = unix.Close(fd)
			}
		}
	}
}

// exchange sends the request and waits, for the step's timeout, for its answer: a message of
// the type want, or failed. Only an opened message comes with a descriptor, and it always does.
func (l *link) exchange(ctx context.Context, out helperwire.Message, want string) (helperwire.Message, int, error) {
	l.reqMu.Lock()
	defer l.reqMu.Unlock()
	l.seq++
	out.Seq = l.seq
	if err := helperwire.Write(l.conn, out, -1); err != nil {
		return helperwire.Message{}, -1, err
	}
	timer := time.NewTimer(l.timeout)
	defer timer.Stop()
	for {
		var r helperReply
		select {
		case r = <-l.replies:
		case <-l.gone:
			// An answer sent just before the connection closed is still the answer.
			select {
			case r = <-l.replies:
			default:
				return helperwire.Message{}, -1, l.readErr
			}
		case <-timer.C:
			return helperwire.Message{}, -1, errors.New(TagMacHelperSilent, "the helper did not answer in time", "waiting_for", want, "timeout", l.timeout.String())
		case <-ctx.Done():
			return helperwire.Message{}, -1, errors.NewErr(TagMacHelperCancelled, ctx.Err()).SetMetadata("waiting_for", want)
		}
		if r.m.Seq != out.Seq {
			if r.fd >= 0 {
				_ = unix.Close(r.fd) // a late answer to an earlier request
			}
			continue
		}
		withFD := r.fd >= 0
		if r.m.Type == helperwire.TypeFailed && !withFD || r.m.Type == want && withFD == (want == helperwire.TypeOpened) {
			return r.m, r.fd, nil
		}
		if withFD {
			_ = unix.Close(r.fd)
		}
		return helperwire.Message{}, -1, errors.New(TagMacHelperProtocol, "the helper sent a message that was not expected",
			"type", sanitize.Display(r.m.Type, maxNameInError), "waiting_for", want, "with_descriptor", withFD)
	}
}

// helperMeta is the metadata of an error made of the helper's failed message: its Tag, its
// route, its text, and its own metadata with the prefix helper_.
func helperMeta(m helperwire.Message) []any {
	meta := []any{"helper_tag", m.Tag, "helper_route", m.Route, "text", sanitize.Display(m.Text, maxHelperText)}
	for k, v := range m.Meta {
		meta = append(meta, "helper_"+k, sanitize.Display(v, maxHelperText))
	}
	return meta
}

// hello says Tube's version to the helper (§19.11), which must have the same.
func (l *link) hello(ctx context.Context, version string) error {
	m, _, err := l.exchange(ctx, helperwire.Message{Type: helperwire.TypeHello, Version: version}, helperwire.TypeWelcome)
	if err != nil {
		return err
	}
	switch {
	case m.Type == helperwire.TypeWelcome:
		return nil
	case m.Tag == helperwire.TagOtherVersion:
		theirs := sanitize.Display(m.Meta["helper"], maxNameInError)
		return errors.New(TagMacHelperOtherVersion, "The helper is version "+theirs+"; this Tube is "+version+". Install it again with: sudo tube --install-helper",
			"helper", theirs, "tube", version)
	}
	return errors.New(TagMacHelperRefused, "the helper refused Tube", helperMeta(m)...)
}

// close ends the connection and waits for the reader. The helper ends the run of the
// connection when it closes (§19.10).
func (l *link) close() {
	// What the helper does on close is all that is asked; a send to a helper that is gone
	// changes nothing.
	_ = l.conn.SetWriteDeadline(time.Now().Add(l.timeout))
	_ = helperwire.Write(l.conn, helperwire.Message{Type: helperwire.TypeClose}, -1)
	_ = l.conn.Close()
	<-l.gone
}

// Check connects to the helper, says hello and asks for its status (§19.11): the helper is
// installed, is Tube's version, and has a free slot.
func Check(ctx context.Context, version string) error {
	l, err := dialHelper(ctx, defaultStepTimeout)
	if err != nil {
		return err
	}
	defer l.close()
	if err := l.hello(ctx, version); err != nil {
		return err
	}
	m, _, err := l.exchange(ctx, helperwire.Message{Type: helperwire.TypeStatus}, helperwire.TypeStatus)
	if err != nil {
		return err
	}
	if m.Type != helperwire.TypeStatus || len(m.Uses) >= helperwire.Slots {
		return errors.New(TagMacNoFreeSlot, "every slot of Tube's helper is in use: at most 8 applications run through Tube at once", "uses", len(m.Uses), "text", sanitize.Display(m.Text, maxHelperText))
	}
	return nil
}

// Sandbox is a slot of the helper: its utun device, and the application that its launcher
// started (§19.4, §19.8).
type Sandbox struct {
	opts Options
	link *link
	utun *Utun

	slot     int
	launcher string
	token    []byte

	// cmd is the application, once Run started it; exited is closed when it has been waited
	// for.
	cmd    *exec.Cmd
	exited chan struct{}

	// netMu guards the run's network, which Configure changes, and what Tube says to
	// tube-socks (docs/SPEC.md §19.9): its socket pair ctl and the port it listens on.
	netMu     sync.Mutex
	network   vpn.Network
	dns       []netip.Addr
	socksPort uint16
	ctl       net.Conn
	socks     *process

	closeOnce sync.Once
}

// process is a program of the run that a launcher started: tube-socks, or the application.
// exited is closed when it has been waited for.
type process struct {
	cmd    *exec.Cmd
	exited chan struct{}
}

// kill kills the process and waits for it.
func (p *process) kill() {
	// The wait says when it ended; a kill of a process that just ended fails.
	_ = p.cmd.Process.Kill()
	<-p.exited
}

// Start opens a slot of the helper and takes its device. The slot's group has no network until
// Configure.
func Start(ctx context.Context, opts Options) (*Sandbox, error) {
	if err := ctx.Err(); err != nil {
		return nil, errors.NewErr(TagStartCancelled, err)
	}
	if opts.StepTimeout <= 0 {
		opts.StepTimeout = defaultStepTimeout
	}
	if opts.KillDelay <= 0 {
		opts.KillDelay = defaultKillDelay
	}
	l, err := dialHelper(ctx, opts.StepTimeout)
	if err != nil {
		return nil, err
	}
	s := &Sandbox{opts: opts, link: l}
	if err := s.open(ctx); err != nil {
		l.close()
		return nil, err
	}
	return s, nil
}

// open says hello, opens a slot and takes its device.
func (s *Sandbox) open(ctx context.Context) error {
	if err := s.link.hello(ctx, s.opts.Version); err != nil {
		return err
	}
	m, fd, err := s.link.exchange(ctx, helperwire.Message{Type: helperwire.TypeOpen}, helperwire.TypeOpened)
	if err != nil {
		return err
	}
	if m.Type == helperwire.TypeFailed {
		return errors.New(TagMacOpenFailed, "the helper cannot open a slot: "+sanitize.Display(m.Text, maxHelperText), helperMeta(m)...)
	}
	if m.Slot < 1 || m.Slot > helperwire.Slots || len(m.Token) != helperwire.TokenSize || !filepath.IsAbs(m.Launcher) || m.GID == 0 {
		_ = unix.Close(fd) // the device of a slot that cannot be used
		return errors.New(TagMacOpenedInvalid, "the helper opened a slot that Tube cannot use",
			"slot", m.Slot, "gid", m.GID, "launcher", sanitize.Display(m.Launcher, maxNameInError), "token_len", len(m.Token))
	}
	u, err := newUtun(fd, sanitize.Display(m.Device, maxNameInError), clock.System())
	if err != nil {
		return err
	}
	s.utun, s.slot, s.launcher, s.token = u, m.Slot, m.Launcher, m.Token
	return nil
}

// Configure gives the slot the tunnel's addresses and MTU (§19.5): the helper sets them on the
// device and makes the rules that send the group's TCP and UDP into it. The DNS servers (the
// profile's, else the VPN's) are tube-socks', which gets them too once it runs (§19.9); there
// are no warnings.
func (s *Sandbox) Configure(ctx context.Context, n vpn.Network, dns []netip.Addr) (warnings []string, err error) {
	s.netMu.Lock()
	defer s.netMu.Unlock()
	s.network, s.dns = n, dns
	if err := s.configure(ctx); err != nil {
		return nil, err
	}
	if s.ctl != nil {
		return nil, s.tellSocks(networkMessage(n, dns))
	}
	return nil, nil
}

// configure sends the network as the helper gets it, with tube-socks' port once it listens,
// and gives the device its addresses. netMu is held.
func (s *Sandbox) configure(ctx context.Context) error {
	addrs := s.network.Addrs
	nw := helperwire.Network{Addrs: addrs, MTU: s.network.MTU}
	m, _, err := s.link.exchange(ctx, helperwire.Message{Type: helperwire.TypeConfigure, Network: &nw, SocksPort: s.socksPort}, helperwire.TypeConfigured)
	if err != nil {
		return err
	}
	if m.Type == helperwire.TypeFailed {
		return errors.New(TagConfigureFailed, "the helper cannot set the network of the run", helperMeta(m)...)
	}
	s.utun.setAddrs(addrs)
	return nil
}

// dnsPort is the port of a DNS server.
const dnsPort = 53

// networkMessage is what tube-socks gets of the network: the DNS servers of docs/SPEC.md §8.4
// (the profile's, else the VPN's), the search domains, and whether the tunnel has IPv6.
func networkMessage(n vpn.Network, dns []netip.Addr) socks.Message {
	if len(dns) == 0 {
		dns = n.DNSServers
	}
	m := socks.Message{Type: socks.TypeNetwork, Search: n.SearchDomains}
	for _, a := range dns {
		m.DNS = append(m.DNS, netip.AddrPortFrom(a, dnsPort))
	}
	for _, p := range n.Addrs {
		if p.Addr().Is6() && !p.Addr().Is4In6() {
			m.IPv6 = true
		}
	}
	return m
}

// tellSocks writes a message to tube-socks. netMu is held.
func (s *Sandbox) tellSocks(m socks.Message) error {
	// A failed deadline shows as a failed write.
	_ = s.ctl.SetWriteDeadline(time.Now().Add(s.opts.StepTimeout))
	return socks.WriteMessage(s.ctl, m)
}

// Run starts tube-socks and then the application, each through the slot's launcher (§19.8,
// §19.9), and returns when the launcher has exec'd the application: after its probe came
// through the device. It must run while the device is read (the pump), after Configure.
func (s *Sandbox) Run(ctx context.Context) error {
	shown := sanitize.Display(s.opts.Path, maxNameInError)
	st, err := os.Stat(s.opts.Path)
	if err != nil {
		return errors.New(TagAppNotFound, "the application was not found", "path", shown)
	}
	if st.IsDir() || unix.Access(s.opts.Path, unix.X_OK) != nil {
		return errors.New(TagAppNotExecutable, "the application cannot be executed", "path", shown)
	}
	if err := s.startSocks(ctx); err != nil {
		return err
	}
	// The token of the slot let tube-socks' launcher in; the application's needs a new one.
	token, err := s.newToken(ctx)
	if err != nil {
		return err
	}
	if s.opts.OwnProfile != "" {
		if err := writeUserJS(s.opts.OwnProfile, s.socksPort); err != nil {
			return err
		}
	}
	p, err := s.launch(ctx, s.launcherCommand(), token, "the application")
	if err != nil {
		return err
	}
	s.cmd, s.exited = p.cmd, p.exited
	return nil
}

// startSocks starts tube-socks (§19.9) and waits for its port, sends configure again with the
// port, so that the rules let the group reach it, gives it the network and lets it take
// connections.
func (s *Sandbox) startSocks(ctx context.Context) error {
	cmd, ctl, err := s.socksCommand()
	if err != nil {
		return errors.NewErr(TagMacSocksStartFailed, err)
	}
	theirs := cmd.ExtraFiles[0]
	p, err := s.launch(ctx, cmd, s.token, socks.Argv0)
	// tube-socks has its copy, or never will.
	_ = theirs.Close()
	if err != nil {
		_ = ctl.Close()
		return err
	}
	s.netMu.Lock()
	defer s.netMu.Unlock()
	s.socks, s.ctl = p, ctl
	port, reason := s.socksPortOf(bufio.NewReader(ctl))
	if reason != "" {
		return errors.New(TagMacSocksNotReady, "tube-socks, the proxy of the run's names, did not start", "reason", reason)
	}
	s.socksPort = port
	if err := s.configure(ctx); err != nil {
		return err
	}
	if err := s.tellSocks(networkMessage(s.network, s.dns)); err != nil {
		return err
	}
	return s.tellSocks(socks.Message{Type: socks.TypeAccept})
}

// socksCommand is the command that starts tube-socks through the slot's launcher: tube again
// with socks.Argv0 as argv[0], its end of the socket pair as its descriptor socks.ControlFD
// (launch puts the pipe of descriptor 3 in front), in a process group of its own, with no
// standard streams. It gets the application's environment, of which it reads nothing. The
// other end of the pair is Tube's.
func (s *Sandbox) socksCommand() (*exec.Cmd, net.Conn, error) {
	exe := s.opts.Exe
	if exe == "" {
		var err error
		if exe, err = os.Executable(); err != nil {
			return nil, nil, err
		}
	}
	// No descriptor of the pair may reach another program that starts meanwhile.
	syscall.ForkLock.RLock()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err == nil {
		unix.CloseOnExec(fds[0])
		unix.CloseOnExec(fds[1])
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return nil, nil, err
	}
	ours := os.NewFile(uintptr(fds[0]), "tube-socks-control")
	ctl, err := net.FileConn(ours)
	// FileConn has its own descriptor.
	_ = ours.Close()
	theirs := os.NewFile(uintptr(fds[1]), "tube-socks-control")
	if err != nil {
		_ = theirs.Close()
		return nil, nil, err
	}
	cmd := exec.Command(s.launcher)
	cmd.Args = []string{s.launcher, exe, socks.Argv0}
	cmd.Env = s.opts.Env
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Dir = "/"
	cmd.ExtraFiles = []*os.File{theirs}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd, ctl, nil
}

// socksPortOf reads tube-socks' first message: the port, or why there is none.
func (s *Sandbox) socksPortOf(r *bufio.Reader) (uint16, string) {
	// A failed deadline shows as a read that does not end; the helper's step timeout is the
	// same, and tube-socks' end ends the read.
	_ = s.ctl.SetReadDeadline(time.Now().Add(s.opts.StepTimeout))
	defer func() { _ = s.ctl.SetReadDeadline(time.Time{}) }()
	m, err := socks.ReadMessage(r)
	switch {
	case err != nil:
		return 0, "it said nothing: " + err.Error()
	case m.Type == socks.TypeFailed:
		return 0, "it cannot listen on 127.0.0.1: " + sanitize.Display(m.Text, maxHelperText)
	case m.Type != socks.TypePort || m.Port == 0:
		return 0, "it said " + m.Type + " without a port"
	}
	return m.Port, ""
}

// newToken asks the helper for a new token of the slot, which lets one more launcher in.
func (s *Sandbox) newToken(ctx context.Context) ([]byte, error) {
	m, _, err := s.link.exchange(ctx, helperwire.Message{Type: helperwire.TypeToken}, helperwire.TypeToken)
	if err != nil {
		return nil, err
	}
	if m.Type != helperwire.TypeToken || len(m.Token) != helperwire.TokenSize {
		return nil, errors.New(TagMacTokenFailed, "the helper gave no token for the application", helperMeta(m)...)
	}
	return m.Token, nil
}

// writeUserJS writes the user.js of Tube's own profile of Firefox or Thunderbird (§19.9), in
// place of the one before, through a temporary file of the folder.
func writeUserJS(dir string, port uint16) error {
	path := filepath.Join(dir, socks.UserJSName)
	if err := replaceFile(dir, path, []byte(socks.UserJS(port))); err != nil {
		return errors.NewErr(TagMacUserJSFailed, err).SetMetadata("path", sanitize.Display(path, maxNameInError))
	}
	return nil
}

// replaceFile writes data into a new file of dir, readable only by the user, and renames it to
// path.
func replaceFile(dir, path string, data []byte) error {
	f, err := os.CreateTemp(dir, ".user.js-*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		// What was left of the temporary file is of no use.
		_ = os.Remove(f.Name())
	}
	return err
}

// withProxy is the environment env with ALL_PROXY and all_proxy for tube-socks (§19.9), in
// place of any that it had.
func withProxy(env []string, port uint16) []string {
	proxy := "socks5h://127.0.0.1:" + strconv.Itoa(int(port))
	out := make([]string, 0, len(env)+2)
	for _, e := range env {
		if !strings.HasPrefix(e, "ALL_PROXY=") && !strings.HasPrefix(e, "all_proxy=") {
			out = append(out, e)
		}
	}
	return append(out, "ALL_PROXY="+proxy, "all_proxy="+proxy)
}

// launch starts cmd, a launcher whose program is what, and returns when the launcher has
// exec'd it: after its probe came through the device (§19.8). The pipe from Tube is the
// launcher's descriptor 3, in front of cmd's other ExtraFiles.
func (s *Sandbox) launch(ctx context.Context, cmd *exec.Cmd, token []byte, what string) (*process, error) {
	var nonce [NonceSize]byte
	// crypto/rand's Read never fails, and always fills the buffer.
	_, _ = rand.Read(nonce[:])
	r, w, err := os.Pipe()
	if err != nil {
		return nil, errors.NewErr(TagMacLauncherPipeFailed, err)
	}
	// The pipe's ends are closed when they are no longer needed: the launcher has its copy of
	// the reader, and the writer ends with "go" or with the launcher.
	defer func() { _ = w.Close() }()
	cmd.ExtraFiles = append([]*os.File{r}, cmd.ExtraFiles...)
	seen := s.utun.expect(nonce)
	defer s.utun.stopExpecting()
	err = cmd.Start()
	_ = r.Close()
	if err != nil {
		return nil, errors.NewErr(TagMacLaunchFailed, err).SetMetadata("launcher", s.launcher, "program", what)
	}
	p := &process{cmd: cmd, exited: make(chan struct{})}
	go func() {
		// How it ended is in cmd.ProcessState, which Wait reads.
		_ = cmd.Wait()
		close(p.exited)
	}()
	header := make([]byte, 0, headerLen)
	header = append(header, byte(s.slot))
	header = append(header, token...)
	header = append(header, nonce[:]...)
	if _, err := w.Write(header); err != nil {
		p.kill()
		return nil, errors.NewErr(TagMacLauncherTellFailed, err).SetMetadata("program", what)
	}
	timer := time.NewTimer(probeTimeout)
	defer timer.Stop()
	reason := "no probe within " + probeTimeout.String()
	select {
	case <-seen:
		if _, err := w.Write([]byte{goByte}); err != nil {
			p.kill()
			return nil, errors.NewErr(TagMacLauncherGoFailed, err).SetMetadata("program", what)
		}
		return p, nil
	case <-p.exited:
		st := exitStatusOf(cmd.ProcessState)
		if !s.killedByHelper(st) {
			return nil, errors.New(TagMacLauncherEnded, "the launcher of "+what+" ended before it started it", "status", st.Status(), "program", what)
		}
		// The helper's watchdog found the rules gone and killed the launcher (§19.10).
		reason = s.link.reason
	case <-s.link.broken:
		p.kill()
		reason = s.link.reason
	case <-timer.C:
		p.kill()
	case <-ctx.Done():
		p.kill()
		return nil, errors.NewErr(TagMacRunCancelled, ctx.Err()).SetMetadata("program", what)
	}
	return nil, errors.New(TagMacProbeNotSeen, what+" was not started: the rules of pf that send it into the VPN are not working (another pf.conf without Tube's anchor?)",
		"reason", reason, "slot", s.slot, "program", what)
}

// killedByHelper says whether a process of the run that ended with st was killed by the helper
// because the rules stopped working: by SIGKILL, and broken came within brokenGrace (the helper
// kills the group before it says why, §19.10).
func (s *Sandbox) killedByHelper(st ExitStatus) bool {
	if st.Signal != syscall.SIGKILL {
		return false
	}
	timer := time.NewTimer(brokenGrace)
	defer timer.Stop()
	select {
	case <-s.link.broken:
		return true
	case <-timer.C:
		return false
	}
}

// launcherCommand is the command that starts the launcher with the application's path and argv
// as its arguments, and ALL_PROXY for tube-socks in its environment (§19.9).
func (s *Sandbox) launcherCommand() *exec.Cmd {
	cmd := exec.Command(s.launcher)
	cmd.Args = append([]string{s.launcher, s.opts.Path}, s.opts.Argv...)
	env := s.opts.Env
	if env == nil {
		env = os.Environ()
	}
	cmd.Env = withProxy(env, s.socksPort)
	cmd.Dir = s.opts.Dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if s.opts.Stdin != nil {
		cmd.Stdin = s.opts.Stdin
	}
	if s.opts.Stdout != nil {
		cmd.Stdout = s.opts.Stdout
	}
	if s.opts.Stderr != nil {
		cmd.Stderr = s.opts.Stderr
	}
	if s.opts.Terminal {
		// The leader of a new session, whose controlling terminal is its standard input.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	}
	return cmd
}

// kill kills the application and waits for it.
func (s *Sandbox) kill() {
	(&process{cmd: s.cmd, exited: s.exited}).kill()
}

// exitStatusOf is how a process ended.
func exitStatusOf(ps *os.ProcessState) ExitStatus {
	if ps == nil {
		return ExitStatus{Code: StatusTubeFailed}
	}
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return ExitStatus{Signal: ws.Signal()}
	}
	return ExitStatus{Code: ps.ExitCode()}
}

// Signal sends the signal to the application. After it has ended it does nothing.
func (s *Sandbox) Signal(sig syscall.Signal) error {
	if s.cmd == nil {
		return nil
	}
	select {
	case <-s.exited:
		return nil
	default:
	}
	if err := s.cmd.Process.Signal(sig); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return errors.NewErr(TagMacSignalFailed, err).SetMetadata("signal", int(sig))
	}
	return nil
}

// Wait waits until the application has ended and says how it ended. It fails when the helper
// says that the rules stopped working (it kills the application then, §19.10), and when the
// connection to the helper ends first.
func (s *Sandbox) Wait() (ExitStatus, error) {
	select {
	case <-s.exited:
		if st := exitStatusOf(s.cmd.ProcessState); !s.killedByHelper(st) {
			return st, nil
		}
	case <-s.link.broken:
	case <-s.link.gone:
		return ExitStatus{}, errors.New(TagMacHelperLost, "Tube's helper ended, and with it the application's run")
	}
	return ExitStatus{}, errors.New(TagMacRulesGone, "the rules of pf that keep the application in the VPN stopped working, and the helper killed it",
		"reason", s.link.reason)
}

// Device is the utun device: one IP packet for each Read and each Write.
func (s *Sandbox) Device() *Utun { return s.utun }

// Close ends the run: it ends the application (SIGTERM, and SIGKILL after the kill delay) and
// tube-socks (the end of its socket pair, and SIGKILL after the kill delay), closes the
// connection to the helper, which then drops the group's packets and stops what is left of it
// (§19.10), and closes the device. A second call does nothing.
func (s *Sandbox) Close() error {
	s.closeOnce.Do(func() {
		if s.cmd != nil {
			select {
			case <-s.exited:
			default:
				// A signal to a process that just ended fails; the wait says when it ended.
				_ = s.cmd.Process.Signal(syscall.SIGTERM)
				timer := time.NewTimer(s.opts.KillDelay)
				select {
				case <-s.exited:
				case <-timer.C:
					s.kill()
				}
				timer.Stop()
			}
		}
		s.stopSocks()
		s.link.close()
		// Its descriptor is the only thing left to give back; nobody reads it any more.
		_ = s.utun.close()
	})
	return nil
}

// stopSocks ends tube-socks: it ends when its socket pair closes, else it is killed after the
// kill delay.
func (s *Sandbox) stopSocks() {
	s.netMu.Lock()
	defer s.netMu.Unlock()
	if s.ctl != nil {
		// Nothing more is said to tube-socks.
		_ = s.ctl.Close()
	}
	if s.socks == nil {
		return
	}
	timer := time.NewTimer(s.opts.KillDelay)
	defer timer.Stop()
	select {
	case <-s.socks.exited:
	case <-timer.C:
		s.socks.kill()
	}
}

// NamesNote is the line of docs/SPEC.md §19.9 about the names of programs that do not use the
// proxy, or "" for Firefox and Thunderbird on Tube's own profile, which use it.
func NamesNote(ownProfile bool) string {
	if ownProfile {
		return ""
	}
	return "on macOS the names of programs that do not use the proxy are looked up outside the VPN (§19.9)"
}
