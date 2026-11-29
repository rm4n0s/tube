// SPDX-License-Identifier: GPL-2.0-only

//go:build darwin

// Package helper is Tube's helper on macOS (docs/SPEC.md §19): the program that runs as root,
// started by launchd as `tube-helper`, that makes the utun devices and the rules of pf of the
// runs of every user of the machine, and the install and removal of it. Only cmd/tube imports
// it, and it builds only on macOS (archtest rule 12).
package helper

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/core/helperwire"
	"golang.org/x/sys/unix"
)

// The Tags of the helper's refusals, which Tube gets in a failed message. The two that Tube
// tells apart are helperwire's: TagOtherVersion and TagNoFreeSlot.
const (
	TagHelloFirst    = "HelperHelloFirst"
	TagAlreadyOpen   = "HelperAlreadyOpen"
	TagNotOpen       = "HelperNotOpen"
	TagAdmitRefused  = "HelperAdmitRefused"
	TagUnexpected    = "HelperUnexpected"
	TagRandomFailed  = "HelperRandomFailed"
	TagPeerCredFails = "HelperPeerCredFailed"
	TagPeerNoGroup   = "HelperPeerNoGroup"
	TagListenFailed  = "HelperListenFailed"
	TagAcceptFailed  = "HelperAcceptFailed"
	TagNoNetwork     = "HelperConfigureNoNetwork"
	TagSocketMode    = "HelperSocketModeFailed"
	TagSocketRemove  = "HelperSocketRemoveFailed"
)

// The limits and times of §19.4, §19.5 and §19.10.
const (
	// messageDeadline is how long a message may take to be read, before a slot is open, and to
	// be written.
	messageDeadline = 10 * time.Second
	// maxConns is how many connections the helper serves at once.
	maxConns = 32
	// killAfter is how long the processes of a run that is over have between SIGTERM and
	// SIGKILL.
	killAfter = 5 * time.Second
	// tickEvery is how often the helper looks at the processes and at pf.
	tickEvery = time.Second
	// maxTokens is how many unused tokens a slot keeps; a newer one pushes out the oldest.
	maxTokens = 8
)

// SlotConfig is one slot as the install made it (§19.3, §19.4).
type SlotConfig struct {
	// N is the slot's number, 1 to helperwire.Slots.
	N int `json:"n"`
	// Group is the name of its group, `_tube<n>`.
	Group string `json:"group"`
	// GID is its group id.
	GID uint32 `json:"gid"`
	// Launcher is the path of its launcher.
	Launcher string `json:"launcher"`
}

// Cred is who is at the other end of a connection: the user and the effective group
// (LOCAL_PEERCRED).
type Cred struct {
	UID uint32
	GID uint32
}

// Options are what a Server needs.
type Options struct {
	// Machine is what the helper does to the machine.
	Machine Machine
	// Clock is the helper's clock.
	Clock clock.Clock
	// Log is where the helper writes what it does; never a secret (it is told none).
	Log *slog.Logger
	// Version is the helper's version, which Tube's must be (§19.5).
	Version string
	// Slots are the slots, as the install made them.
	Slots []SlotConfig
	// AnchorPrefix is the start of the slots' anchors: "com.apple/tube." and the slot's number.
	AnchorPrefix string
	// Rand gives the tokens; nil is crypto/rand.
	Rand io.Reader
}

// slotState is where a slot is in its life.
type slotState int

const (
	// slotFree is a slot that no run has, and no process of its group.
	slotFree slotState = iota
	// slotOpen is a slot of a run, whose rules drop the group until it is configured.
	slotOpen
	// slotEnded is a slot whose run is over, waiting for the processes of its group to end.
	slotEnded
)

// slot is one slot's state. The Server's mutex guards it.
type slot struct {
	SlotConfig
	anchor string
	state  slotState
	// uid is the user of its run.
	uid uint32
	// owner is the connection of its run, while it is open.
	owner *conn
	// fd and device are the helper's own descriptor of the device and its name, while it is
	// open.
	fd     int
	device string
	// network is the tunnel's, once configured.
	network *helperwire.Network
	// rules are the rules that the anchor should have.
	rules string
	// tokens are the tokens of the run that were not used yet.
	tokens [][helperwire.TokenSize]byte
	// endedAt is when the run ended; killed says that SIGKILL was sent after it.
	endedAt time.Time
	killed  bool
	// broken says that the watchdog found the rules gone and told the run.
	broken bool
}

// conn is one connection to the helper.
type conn struct {
	c    *net.UnixConn
	cred Cred
	// wmu makes the writes of the connection's goroutine and the watchdog's one at a time.
	wmu   sync.Mutex
	hello bool
	slot  *slot
}

// Server is the helper: its slots, and the connections of Tube and of the launchers.
type Server struct {
	opts  Options
	mu    sync.Mutex
	slots []*slot
	// pfToken is the token of pf, held while a slot is not free.
	pfToken string
	conns   chan struct{}
}

// New makes the helper's server. Start must be called before it serves.
func New(opts Options) *Server {
	if opts.Rand == nil {
		opts.Rand = rand.Reader
	}
	s := &Server{opts: opts, conns: make(chan struct{}, maxConns)}
	for _, c := range opts.Slots {
		s.slots = append(s.slots, &slot{SlotConfig: c, anchor: opts.AnchorPrefix + strconv.Itoa(c.N), fd: -1})
	}
	return s
}

// Start is what the helper does when launchd starts it, perhaps again (§19.10): every slot's
// anchor gets the rules of a run that is over, and the processes that a slot's group still has
// are stopped, as those of a run that ended.
func (s *Server) Start(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.opts.Clock.Now()
	for _, sl := range s.slots {
		s.loadOver(ctx, sl)
		pids, err := s.opts.Machine.Processes(sl.GID)
		if err != nil {
			s.opts.Log.Error("listing the processes of a group", "slot", sl.N, "err", err)
			continue
		}
		if len(pids) > 0 {
			s.opts.Log.Info("a group has processes of an earlier helper; stopping them", "slot", sl.N, "processes", len(pids))
			s.takePF(ctx)
			sl.state, sl.endedAt, sl.killed = slotEnded, now, false
			s.kill(sl, pids, unix.SIGTERM)
		}
	}
}

// Serve accepts connections on ln until ctx is done, then ends every run (Stop).
func (s *Server) Serve(ctx context.Context, ln *net.UnixListener) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		s.watch(ctx)
	}()
	go func() {
		<-ctx.Done()
		// Closing the listener ends the Accept below; its error does not matter then.
		_ = ln.Close()
	}()
	var err error
	for {
		c, aerr := ln.AcceptUnix()
		if aerr != nil {
			if ctx.Err() == nil {
				err = errors.NewErr(TagAcceptFailed, aerr)
			}
			break
		}
		select {
		case s.conns <- struct{}{}:
		default:
			s.opts.Log.Warn("too many connections; one refused")
			_ = c.Close()
			continue
		}
		cred, cerr := peerCred(c)
		if cerr != nil {
			s.opts.Log.Error("reading who connected", "err", cerr)
			_ = c.Close()
			<-s.conns
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-s.conns }()
			s.serveConn(ctx, c, cred)
		}()
	}
	cancel()
	wg.Wait()
	s.Stop(context.WithoutCancel(ctx))
	return err
}

// listen makes the helper's socket at path, in place of one that an earlier helper left, and
// lets every user connect to it (§19.5): who connected is read from the connection, not trusted
// from the message.
func listen(path string) (*net.UnixListener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, errors.NewErr(TagSocketRemove, err).SetMetadata("path", path)
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, errors.NewErr(TagListenFailed, err).SetMetadata("path", path)
	}
	if err := os.Chmod(path, 0o666); err != nil {
		// The socket is not wanted without its mode.
		_ = ln.Close()
		return nil, errors.NewErr(TagSocketMode, err).SetMetadata("path", path)
	}
	return ln, nil
}

// peerCred is who is at the other end of c.
func peerCred(c *net.UnixConn) (Cred, error) {
	var x *unix.Xucred
	raw, err := c.SyscallConn()
	if err == nil {
		var xerr error
		err = raw.Control(func(fd uintptr) {
			x, xerr = unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
		})
		if err == nil {
			err = xerr
		}
	}
	if err != nil {
		return Cred{}, errors.NewErr(TagPeerCredFails, err)
	}
	if x.Ngroups < 1 {
		return Cred{}, errors.New(TagPeerNoGroup, "the peer has no group", "uid", x.Uid)
	}
	return Cred{UID: x.Uid, GID: x.Groups[0]}, nil
}

// serveConn serves one connection until it closes or ctx is done. A run that it opened ends
// with it.
func (s *Server) serveConn(ctx context.Context, nc *net.UnixConn, cred Cred) {
	c := &conn{c: nc, cred: cred}
	stop := context.AfterFunc(ctx, func() {
		// The helper is stopping; the read below ends.
		_ = nc.Close()
	})
	defer func() {
		stop()
		s.closed(ctx, c)
		// Its run is over; what the close says does not matter.
		_ = nc.Close()
	}()
	for {
		var deadline time.Time
		if c.slot == nil {
			deadline = time.Now().Add(messageDeadline)
		}
		if err := nc.SetReadDeadline(deadline); err != nil {
			return
		}
		m, fd, err := helperwire.Read(nc)
		if fd >= 0 {
			// Nobody sends the helper a descriptor.
			_ = unix.Close(fd)
		}
		if err != nil {
			if errors.Is(err, &errors.Error{Tag: helperwire.TagSocketClosed}) {
				return
			}
			s.opts.Log.Info("a connection ended", "uid", cred.UID, "err", err)
			return
		}
		if m.Type == helperwire.TypeClose {
			return
		}
		reply, replyFD, err := s.message(ctx, c, m)
		if err != nil {
			reply = failed(m.Seq, err)
			replyFD = -1
		}
		if !c.write(reply, replyFD) {
			return
		}
	}
}

// write sends m on the connection, with its deadline.
func (c *conn) write(m helperwire.Message, fd int) bool {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if err := c.c.SetWriteDeadline(time.Now().Add(messageDeadline)); err != nil {
		return false
	}
	return helperwire.Write(c.c, m, fd) == nil
}

// failed is the message of an error.
func failed(seq int, err error) helperwire.Message {
	m := helperwire.Message{Type: helperwire.TypeFailed, Seq: seq, Text: err.Error()}
	if e, ok := errors.FromError(err); ok {
		m.Tag, m.Route, m.Text = e.Tag, e.Route(), e.Message
		if len(e.Metadata) > 0 {
			m.Meta = map[string]string{}
			for k, v := range e.Metadata {
				m.Meta[k] = metaString(v)
			}
		}
	}
	return m
}

// metaString is a value of an error's metadata as text.
func metaString(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case int:
		return strconv.Itoa(v)
	case uint32:
		return strconv.FormatUint(uint64(v), 10)
	case error:
		return v.Error()
	default:
		return ""
	}
}

// message answers one message of a connection.
func (s *Server) message(ctx context.Context, c *conn, m helperwire.Message) (helperwire.Message, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch m.Type {
	case helperwire.TypeHello:
		if m.Version != s.opts.Version {
			return helperwire.Message{}, -1, errors.New(helperwire.TagOtherVersion, "the helper is another version than Tube", "helper", s.opts.Version, "tube", m.Version)
		}
		c.hello = true
		return helperwire.Message{Type: helperwire.TypeWelcome, Seq: m.Seq, Version: s.opts.Version}, -1, nil
	case helperwire.TypeStatus:
		return helperwire.Message{Type: helperwire.TypeStatus, Seq: m.Seq, Version: s.opts.Version, Uses: s.uses()}, -1, nil
	case helperwire.TypeAdmit:
		if err := s.admit(c, m); err != nil {
			return helperwire.Message{}, -1, err
		}
		return helperwire.Message{Type: helperwire.TypeAdmitted, Seq: m.Seq}, -1, nil
	case helperwire.TypeOpen, helperwire.TypeConfigure, helperwire.TypeToken:
	default:
		return helperwire.Message{}, -1, errors.New(TagUnexpected, "the helper does not take this message", "type", m.Type)
	}
	if !c.hello {
		return helperwire.Message{}, -1, errors.New(TagHelloFirst, "hello comes first", "type", m.Type)
	}
	if m.Type == helperwire.TypeOpen {
		return s.open(ctx, c, m)
	}
	sl := c.slot
	if sl == nil {
		return helperwire.Message{}, -1, errors.New(TagNotOpen, "no slot is open on this connection", "type", m.Type)
	}
	if m.Type == helperwire.TypeToken {
		t, err := s.newToken(sl)
		if err != nil {
			return helperwire.Message{}, -1, err
		}
		return helperwire.Message{Type: helperwire.TypeToken, Seq: m.Seq, Token: t}, -1, nil
	}
	if err := s.configure(ctx, sl, m); err != nil {
		return helperwire.Message{}, -1, err
	}
	return helperwire.Message{Type: helperwire.TypeConfigured, Seq: m.Seq}, -1, nil
}

// uses are the slots that are not free.
func (s *Server) uses() []helperwire.SlotUse {
	var u []helperwire.SlotUse
	for _, sl := range s.slots {
		if sl.state != slotFree {
			u = append(u, helperwire.SlotUse{Slot: sl.N, UID: sl.uid, Ended: sl.state == slotEnded})
		}
	}
	return u
}

// open gives the connection a free slot (§19.4, §19.5): its device, the rules that drop its
// group until it is configured, and a token.
func (s *Server) open(ctx context.Context, c *conn, m helperwire.Message) (helperwire.Message, int, error) {
	if c.slot != nil {
		return helperwire.Message{}, -1, errors.New(TagAlreadyOpen, "this connection has a slot already", "slot", c.slot.N)
	}
	var sl *slot
	for _, x := range s.slots {
		if x.state == slotFree {
			sl = x
			break
		}
	}
	if sl == nil {
		return helperwire.Message{}, -1, errors.New(helperwire.TagNoFreeSlot, "every slot of the helper is in use", "slots", len(s.slots))
	}
	rules, err := helperwire.RulesOver(helperwire.Slot{N: sl.N, GID: sl.GID})
	if err != nil {
		return helperwire.Message{}, -1, err
	}
	if err := s.opts.Machine.LoadRules(ctx, sl.anchor, rules); err != nil {
		return helperwire.Message{}, -1, err
	}
	fd, device, err := s.opts.Machine.OpenDevice()
	if err != nil {
		return helperwire.Message{}, -1, err
	}
	*sl = slot{SlotConfig: sl.SlotConfig, anchor: sl.anchor, state: slotOpen, uid: c.cred.UID, owner: c, fd: fd, device: device, rules: rules}
	c.slot = sl
	s.takePF(ctx)
	t, err := s.newToken(sl)
	if err != nil {
		s.endRun(ctx, sl)
		c.slot = nil
		return helperwire.Message{}, -1, err
	}
	s.opts.Log.Info("a run opened a slot", "slot", sl.N, "uid", sl.uid, "device", device)
	return helperwire.Message{Type: helperwire.TypeOpened, Seq: m.Seq, Slot: sl.N, GID: sl.GID, Launcher: sl.Launcher, Device: device, Token: t}, fd, nil
}

// newToken gives the slot a new token for one start.
func (s *Server) newToken(sl *slot) ([]byte, error) {
	var t [helperwire.TokenSize]byte
	if _, err := io.ReadFull(s.opts.Rand, t[:]); err != nil {
		return nil, errors.NewErr(TagRandomFailed, err)
	}
	if len(sl.tokens) == maxTokens {
		sl.tokens = sl.tokens[1:]
	}
	sl.tokens = append(sl.tokens, t)
	return t[:], nil
}

// configure gives the slot's device the tunnel's addresses and the slot the rules of a
// connected run (§19.5, §19.6, §19.7). The values are checked before anything is done.
func (s *Server) configure(ctx context.Context, sl *slot, m helperwire.Message) error {
	if m.Network == nil {
		return errors.New(TagNoNetwork, "configure has no network")
	}
	n := *m.Network
	if err := helperwire.CheckNetwork(n); err != nil {
		return err
	}
	rules, err := helperwire.Rules(helperwire.Slot{N: sl.N, GID: sl.GID}, n, sl.device, m.SocksPort)
	if err != nil {
		return err
	}
	if err := s.opts.Machine.SetAddresses(ctx, sl.device, sl.network, n); err != nil {
		return err
	}
	sl.network = &n
	if err := s.opts.Machine.LoadRules(ctx, sl.anchor, rules); err != nil {
		return err
	}
	sl.rules = rules
	s.opts.Log.Info("a run was configured", "slot", sl.N, "socks", m.SocksPort > 0)
	return nil
}

// admit lets a launcher into its slot (§19.4, §19.5): the peer is the slot's user, its
// effective group is the slot's, and the token is one of the slot's that was not used. A token
// is used once.
func (s *Server) admit(c *conn, m helperwire.Message) error {
	var sl *slot
	for _, x := range s.slots {
		if x.N == m.Slot {
			sl = x
		}
	}
	var why string
	switch {
	case sl == nil:
		why = "no such slot"
	case sl.state != slotOpen:
		why = "the slot has no run"
	case c.cred.UID != sl.uid:
		why = "another user"
	case c.cred.GID != sl.GID:
		why = "another group"
	case len(m.Token) != helperwire.TokenSize:
		why = "not a token"
	}
	if why == "" {
		why = "not a token of the slot"
		for i, t := range sl.tokens {
			if subtle.ConstantTimeCompare(t[:], m.Token) == 1 {
				sl.tokens = append(sl.tokens[:i:i], sl.tokens[i+1:]...)
				why = ""
				break
			}
		}
	}
	if why != "" {
		s.opts.Log.Warn("a launcher was refused", "slot", m.Slot, "uid", c.cred.UID, "gid", c.cred.GID, "why", why)
		return errors.New(TagAdmitRefused, "the launcher is not let into the slot", "slot", m.Slot, "why", why)
	}
	s.opts.Log.Info("a launcher was let in", "slot", sl.N, "uid", c.cred.UID)
	return nil
}

// closed is the end of a connection: the run that it opened is over.
func (s *Server) closed(ctx context.Context, c *conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.slot != nil && c.slot.owner == c {
		s.endRun(ctx, c.slot)
	}
	c.slot = nil
}

// endRun ends a slot's run (§19.10): the rules that drop its group first, then the helper's
// descriptor of the device, then SIGTERM to the processes of its group. The slot is free when
// none is left (tick).
func (s *Server) endRun(ctx context.Context, sl *slot) {
	s.loadOver(ctx, sl)
	if sl.fd >= 0 {
		if err := unix.Close(sl.fd); err != nil {
			s.opts.Log.Error("closing a device", "slot", sl.N, "err", err)
		}
	}
	sl.fd, sl.device, sl.network, sl.owner, sl.tokens = -1, "", nil, nil, nil
	sl.state, sl.endedAt, sl.killed, sl.broken = slotEnded, s.opts.Clock.Now(), false, false
	s.opts.Log.Info("a run ended", "slot", sl.N, "uid", sl.uid)
	pids, err := s.opts.Machine.Processes(sl.GID)
	if err != nil {
		s.opts.Log.Error("listing the processes of a group", "slot", sl.N, "err", err)
		return
	}
	s.kill(sl, pids, unix.SIGTERM)
}

// loadOver loads the rules of a run that is over into the slot's anchor.
func (s *Server) loadOver(ctx context.Context, sl *slot) {
	rules, err := helperwire.RulesOver(helperwire.Slot{N: sl.N, GID: sl.GID})
	if err == nil {
		err = s.opts.Machine.LoadRules(ctx, sl.anchor, rules)
	}
	if err != nil {
		s.opts.Log.Error("loading the rules of a run that is over", "slot", sl.N, "err", err)
		return
	}
	sl.rules = rules
}

// kill sends the signal to the processes.
func (s *Server) kill(sl *slot, pids []int, sig unix.Signal) {
	for _, pid := range pids {
		if err := s.opts.Machine.Kill(pid, sig); err != nil {
			s.opts.Log.Error("signalling a process of a group", "slot", sl.N, "err", err)
		}
	}
}

// takePF takes a token of pf when the helper has none.
func (s *Server) takePF(ctx context.Context) {
	if s.pfToken != "" {
		return
	}
	t, err := s.opts.Machine.TakePF(ctx)
	if err != nil {
		s.opts.Log.Error("taking a token of pf", "err", err)
		return
	}
	s.pfToken = t
	s.opts.Log.Info("took a token of pf", "token", t)
}

// givePF gives the token of pf back when every slot is free.
func (s *Server) givePF(ctx context.Context) {
	if s.pfToken == "" {
		return
	}
	for _, sl := range s.slots {
		if sl.state != slotFree {
			return
		}
	}
	if err := s.opts.Machine.GivePF(ctx, s.pfToken); err != nil {
		s.opts.Log.Error("giving back the token of pf", "err", err)
		return
	}
	s.opts.Log.Info("gave back the token of pf", "token", s.pfToken)
	s.pfToken = ""
}

// watch runs tick every second until ctx is done.
func (s *Server) watch(ctx context.Context) {
	t := s.opts.Clock.NewTicker(tickEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C():
			s.tick(ctx)
		}
	}
}

// tick is the helper's look, every second, at its slots (§19.4, §19.10): a run that is over
// whose group has no process left frees its slot, and its processes get SIGKILL five seconds
// after SIGTERM; a slot whose rules went away, or pf being off, kills its group's processes
// at once, loads the rules again and tells the run.
func (s *Server) tick(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.opts.Clock.Now()
	var enabled, checked bool
	for _, sl := range s.slots {
		if sl.state == slotFree {
			continue
		}
		pids, err := s.opts.Machine.Processes(sl.GID)
		if err != nil {
			s.opts.Log.Error("listing the processes of a group", "slot", sl.N, "err", err)
			continue
		}
		if sl.state == slotEnded {
			if len(pids) == 0 {
				sl.state, sl.uid = slotFree, 0
				s.opts.Log.Info("a slot is free", "slot", sl.N)
				continue
			}
			if !sl.killed && now.Sub(sl.endedAt) >= killAfter {
				sl.killed = true
				s.kill(sl, pids, unix.SIGKILL)
			}
		}
		if !checked {
			checked = true
			enabled, err = s.opts.Machine.PFEnabled(ctx)
			if err != nil {
				s.opts.Log.Error("reading the status of pf", "err", err)
				enabled = true
			}
		}
		reason := ""
		if !enabled {
			reason = "pf was turned off"
		} else if have, err := s.opts.Machine.Rules(ctx, sl.anchor); err != nil {
			s.opts.Log.Error("reading the rules of a slot", "slot", sl.N, "err", err)
		} else if !sameRules(have, sl.rules, sl.GID) {
			reason = "the rules of the slot were changed"
		}
		if reason == "" {
			continue
		}
		s.opts.Log.Error("the rules stopped working; the group's processes are killed", "slot", sl.N, "why", reason)
		s.kill(sl, pids, unix.SIGKILL)
		if !enabled {
			// A token of pf that someone else took away: a new one turns pf on again.
			s.pfToken = ""
			s.takePF(ctx)
			enabled = true
		}
		if err := s.opts.Machine.LoadRules(ctx, sl.anchor, sl.rules); err != nil {
			s.opts.Log.Error("loading the rules again", "slot", sl.N, "err", err)
		}
		if sl.state == slotOpen && !sl.broken {
			sl.broken = true
			go sl.owner.write(helperwire.Message{Type: helperwire.TypeBroken, Reason: reason}, -1)
		}
	}
	s.givePF(ctx)
}

// sameRules says whether the rules that pf writes back are the rules that were loaded (§19.6):
// as many, a line of the loaded ones with "{ tcp udp }" being two, and the last the drop of
// the group's UDP.
func sameRules(have, loaded string, gid uint32) bool {
	want := 0
	for _, l := range strings.Split(loaded, "\n") {
		switch {
		case strings.TrimSpace(l) == "":
		case strings.Contains(l, "{ tcp udp }"):
			want += 2
		default:
			want++
		}
	}
	lines := strings.Split(strings.TrimSpace(have), "\n")
	if strings.TrimSpace(have) == "" {
		lines = nil
	}
	if len(lines) != want || want == 0 {
		return false
	}
	last := strings.Join(strings.Fields(lines[len(lines)-1]), " ")
	return last == "block drop out quick proto udp all group = "+strconv.FormatUint(uint64(gid), 10)
}

// Stop ends every run as §19.10 says, waits up to killAfter for their processes and then kills
// them, removes the slots' rules and gives back the token of pf (§19.3: the helper stopping).
func (s *Server) Stop(ctx context.Context) {
	s.mu.Lock()
	for _, sl := range s.slots {
		if sl.state == slotOpen {
			s.endRun(ctx, sl)
		}
	}
	s.mu.Unlock()
	// The processes get killAfter of real time, whatever the clock of the tests says.
	deadline := time.Now().Add(killAfter)
	for {
		s.mu.Lock()
		left := false
		for _, sl := range s.slots {
			if sl.state == slotEnded {
				pids, err := s.opts.Machine.Processes(sl.GID)
				if err == nil && len(pids) == 0 {
					sl.state = slotFree
					continue
				}
				left = true
				if !time.Now().Before(deadline) {
					s.kill(sl, pids, unix.SIGKILL)
					sl.state = slotFree
				}
			}
		}
		s.mu.Unlock()
		if !left || !time.Now().Before(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sl := range s.slots {
		// A group that still has a process after SIGKILL keeps the rules that drop it.
		if pids, err := s.opts.Machine.Processes(sl.GID); err != nil || len(pids) > 0 {
			s.opts.Log.Error("a group still has processes; its rules stay", "slot", sl.N, "err", err)
			continue
		}
		sl.state = slotFree
		if err := s.opts.Machine.FlushRules(ctx, sl.anchor); err != nil {
			s.opts.Log.Error("removing the rules of a slot", "slot", sl.N, "err", err)
		}
	}
	s.givePF(ctx)
}
