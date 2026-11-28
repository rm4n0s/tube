// SPDX-License-Identifier: GPL-2.0-only

//go:build darwin && tube_mac_proof

// Command proof shows, on a Mac, what SPEC §19.6 to §19.8 need from macOS
// and the experiment of 2026-11-29 did not show (step 8.1 of
// docs/IMPLEMENTATION.md). Run it once as root:
//
//	sudo ./proof -report docs/implemented-proof-images/8.1-mac.txt
//
// It makes a group, a utun device, a pf anchor and a setgid copy of
// itself, checks what the design needs, writes what it saw in the report,
// and undoes everything it made, also when it fails or is interrupted.
// No other code uses it; it never talks to a server on the internet (the
// addresses it sends to are documentation addresses, answered by the
// program itself from the device).
package main

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	groupName   = "_tubeproof"
	anchor      = "com.apple/tube.proof"
	helperTools = "/Library/PrivilegedHelperTools"
	proofDir    = helperTools + "/io.github.rm4n0s.tube.proof"
	launchPath  = proofDir + "/launch"
	addr4       = "10.66.0.2"
	addr6       = "fd66::2"
	udpDest     = "203.0.113.5:9999"
	udpDest6    = "[2001:db8::5]:9999"
	tcpDest     = "198.51.100.7:80"
	netDest     = "10.66.0.3:9999"
	probeDest   = "192.0.2.1:9"
)

func main() {
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		os.Exit(role(os.Args[1], os.Args[2:]))
	}
	report := flag.String("report", "8.1-mac.txt", "the file the report is written to")
	flag.Parse()
	if os.Geteuid() != 0 {
		fmt.Println("proof: run it with sudo")
		os.Exit(1)
	}
	p, err := newProof(*report)
	if err != nil {
		fmt.Println("proof:", err)
		os.Exit(1)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		s := <-sig
		p.logf("\ninterrupted by %v", s)
		p.cleanup()
		os.Exit(1)
	}()
	p.run()
	p.cleanup()
	p.logf("\n%d checks passed, %d failed", p.passed, p.failed)
	if err := p.out.Close(); err != nil {
		fmt.Println("proof: closing the report:", err)
	}
	if p.failed > 0 {
		os.Exit(1)
	}
}

// ---------------------------------------------------------------- the root side

type packet struct {
	family int // 4 or 6
	proto  byte
	src    net.IP
	dst    net.IP
	sport  uint16
	dport  uint16
	flags  byte
	data   []byte
}

func (k packet) flow() string {
	return fmt.Sprintf("%d %s %d %s %d", k.proto, k.src, k.sport, k.dst, k.dport)
}

func (k packet) String() string {
	name := map[byte]string{6: "TCP", 17: "UDP", 58: "ICMPv6", 1: "ICMP"}[k.proto]
	if name == "" {
		name = "proto " + strconv.Itoa(int(k.proto))
	}
	s := fmt.Sprintf("IPv%d %s %s -> %s", k.family, name,
		net.JoinHostPort(k.src.String(), strconv.Itoa(int(k.sport))),
		net.JoinHostPort(k.dst.String(), strconv.Itoa(int(k.dport))))
	if k.proto == 6 {
		s += fmt.Sprintf(" flags %#x", k.flags)
	}
	if k.proto == 17 && len(k.data) > 0 {
		s += fmt.Sprintf(" data %q", k.data)
	}
	return s
}

type proof struct {
	out        *os.File
	reportPath string
	uid, gid   int // the user's, from SUDO_UID and SUDO_GID
	self       string

	g      int // the group's id
	device string
	fd     int
	token  string
	ipv6   bool

	madeGroup, madeTools, madeDir bool

	mu   sync.Mutex
	seen []packet

	servers []*exec.Cmd
	old     map[string]bool // the TCP and UDP flows of earlier checks
	once    sync.Once

	passed, failed int
}

func newProof(report string) (*proof, error) {
	uid, err1 := strconv.Atoi(os.Getenv("SUDO_UID"))
	gid, err2 := strconv.Atoi(os.Getenv("SUDO_GID"))
	if err1 != nil || err2 != nil || uid == 0 {
		return nil, failure("SUDO_UID and SUDO_GID must name the user (run it with sudo from the user's account)")
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(report)
	if err != nil {
		return nil, err
	}
	out, err := os.Create(abs)
	if err != nil {
		return nil, err
	}
	if err := os.Chown(abs, uid, gid); err != nil {
		fmt.Println("proof: giving the report to the user:", err)
	}
	return &proof{out: out, reportPath: abs, uid: uid, gid: gid, self: self, fd: -1, old: map[string]bool{}}, nil
}

func (p *proof) logf(format string, a ...any) {
	s := fmt.Sprintf(format, a...)
	fmt.Println(s)
	if _, err := fmt.Fprintln(p.out, s); err != nil {
		fmt.Println("proof: writing the report:", err)
	}
}

func (p *proof) check(name string, ok bool, detail string) {
	mark := "PASS"
	if ok {
		p.passed++
	} else {
		mark = "FAIL"
		p.failed++
	}
	p.logf("  [%s] %s", mark, name)
	if detail != "" {
		for _, l := range strings.Split(strings.TrimRight(detail, "\n"), "\n") {
			p.logf("         %s", l)
		}
	}
}

func (p *proof) run() {
	p.logf("Step 8.1: the proofs on the Mac")
	p.logf("date: %s", time.Now().Format(time.RFC3339))
	p.logf("macOS: %s (%s)", strings.TrimSpace(capture("sw_vers", "-productVersion")), strings.TrimSpace(capture("uname", "-m")))
	p.logf("user: uid %d gid %d", p.uid, p.gid)

	p.logf("\n== Setting up")
	if !p.makeGroup() || !p.makeDevice() || !p.takePF() || !p.makeLaunch() {
		p.logf("setting up failed; nothing more was tried")
		return
	}
	go p.pump()

	p.logf("\n== 0. The rules of a slot that is not configured (§19.6, the first form)")
	if !p.load(p.idleRules()) {
		return
	}
	p.client("UDP of the group while the slot is not configured", true, false, false, "udp", udpDest)

	p.logf("\n== 1. The rules of a configured run (§19.6), with the device's address %s %s", addr4, addr4)
	if !p.load(p.runRules()) {
		return
	}
	p.client("UDP of the group goes into the device and is answered", true, true, true, "udp", udpDest)
	p.client("TCP of the group goes into the device and connects", true, true, true, "tcp", tcpDest)
	p.client("UDP without the group does not go into the device", false, false, false, "udp", udpDest)
	p.client("TCP without the group does not go into the device", false, false, false, "tcp", tcpDest)
	p.client("a child of a child of the group (sh -c) keeps the group", true, true, true, "/bin/sh", "-c", shellQuote(p.self)+" udp "+udpDest)

	p.logf("\n== 2 and 3. The setgid launcher, setregid, and the probe (§19.8)")
	p.launcher()

	p.logf("\n== 4. The loopback (§19.6): which rules keep the group's loopback to itself")
	p.loopback()
	if !p.load(p.runRules()) {
		return
	}

	p.logf("\n== 5. The tunnel's network without the group (§19.7, `inet A A`)")
	p.client("UDP without the group to "+netDest+" does not go into the device", false, false, false, "udp", netDest)
	p.client("UDP of the group to "+netDest+" goes into the device", true, true, true, "udp", netDest)

	p.logf("\n== 6. IPv6 (%s/128 on the device, the inet6 line)", addr6)
	p.tryIPv6()

	p.logf("\n== 7. The rules of a run that is over (§19.10), loaded over the run's")
	if p.load(p.idleRules()) {
		p.client("UDP of the group after the run is over", true, false, false, "udp", udpDest)
		p.client("UDP without the group after the run is over", false, false, false, "udp", udpDest)
	}

	p.logf("\n== What the watchdog of §19.10 reads")
	p.check("pfctl -s info says pf is enabled while the token is held",
		strings.Contains(capture("pfctl", "-s", "info"), "Status: Enabled"),
		firstLine(capture("pfctl", "-s", "info")))
	rules := pfRules()
	p.check("pfctl -a "+anchor+" -s rules shows the loaded rules", strings.Contains(rules, "group"), rules)
}

func (p *proof) makeGroup() bool {
	if run("dscl", ".", "-read", "/Groups/"+groupName) == nil {
		p.logf("a group %s was left by an earlier run; removing it", groupName)
		if err := run("dscl", ".", "-delete", "/Groups/"+groupName); err != nil {
			p.check("removing the old group", false, err.Error())
			return false
		}
	}
	used := map[int]bool{}
	for _, l := range strings.Split(capture("dscl", ".", "-list", "/Groups", "PrimaryGroupID"), "\n") {
		f := strings.Fields(l)
		if len(f) == 2 {
			if n, err := strconv.Atoi(f[1]); err == nil {
				used[n] = true
			}
		}
	}
	p.g = 470
	for used[p.g] {
		p.g++
	}
	steps := [][]string{
		{"-create", "/Groups/" + groupName},
		{"-create", "/Groups/" + groupName, "PrimaryGroupID", strconv.Itoa(p.g)},
		{"-create", "/Groups/" + groupName, "RealName", "Tube proof (step 8.1)"},
		{"-create", "/Groups/" + groupName, "Password", "*"},
	}
	for i, s := range steps {
		if err := run("dscl", append([]string{"."}, s...)...); err != nil {
			p.check("making the group "+groupName, false, err.Error())
			return false
		}
		if i == 0 {
			p.madeGroup = true
		}
	}
	p.logf("made the group %s, gid %d", groupName, p.g)
	return true
}

func (p *proof) makeDevice() bool {
	fd, name, err := openUtun()
	if err != nil {
		p.check("making a utun device", false, err.Error())
		return false
	}
	p.fd, p.device = fd, name
	if err := run("ifconfig", name, "inet", addr4, addr4, "mtu", "1400", "up"); err != nil {
		p.check("ifconfig "+name+" inet "+addr4+" "+addr4, false, err.Error())
		return false
	}
	p.logf("made %s: ifconfig %s inet %s %s mtu 1400 up", name, name, addr4, addr4)
	p.logf("  %s", strings.ReplaceAll(strings.TrimSpace(capture("ifconfig", name)), "\n", "\n  "))
	var routes []string
	for _, l := range strings.Split(capture("netstat", "-rn"), "\n") {
		if strings.HasSuffix(strings.TrimSpace(l), name) || strings.Contains(l, " "+name+" ") {
			routes = append(routes, strings.Join(strings.Fields(l), " "))
		}
	}
	only := true
	for _, r := range routes {
		f := strings.Fields(r)
		if len(f) > 0 && f[0] != addr4 && !strings.HasPrefix(f[0], "fe80") && !strings.HasPrefix(f[0], "ff0") && f[0] != addr6 {
			only = false
		}
	}
	p.check("the device has no route but to its own address", only, "routes through "+name+":\n"+strings.Join(routes, "\n"))
	return true
}

func (p *proof) takePF() bool {
	o, _ := exec.Command("pfctl", "-E").CombinedOutput()
	m := regexp.MustCompile(`Token : (\d+)`).FindSubmatch(o)
	if m == nil {
		p.check("pfctl -E gives a token", false, string(o))
		return false
	}
	p.token = string(m[1])
	p.logf("pfctl -E: token %s", p.token)
	return true
}

func (p *proof) makeLaunch() bool {
	if _, err := os.Stat(helperTools); os.IsNotExist(err) {
		if err := os.Mkdir(helperTools, 0o755); err != nil {
			p.check("making "+helperTools, false, err.Error())
			return false
		}
		p.madeTools = true
		p.logf("made %s (it did not exist)", helperTools)
	}
	if err := os.RemoveAll(proofDir); err != nil {
		p.check("removing an old "+proofDir, false, err.Error())
		return false
	}
	if err := os.Mkdir(proofDir, 0o755); err != nil {
		p.check("making "+proofDir, false, err.Error())
		return false
	}
	p.madeDir = true
	how := "an APFS clone (clonefile)"
	if err := unix.Clonefile(p.self, launchPath, unix.CLONE_NOFOLLOW); err != nil {
		how = "a plain copy (clonefile: " + err.Error() + ")"
		if err := copyFile(p.self, launchPath); err != nil {
			p.check("copying the program to "+launchPath, false, err.Error())
			return false
		}
	}
	if err := os.Chown(launchPath, 0, p.g); err != nil {
		p.check("chown root:"+groupName+" "+launchPath, false, err.Error())
		return false
	}
	if err := os.Chmod(launchPath, 0o555|os.ModeSetgid); err != nil {
		p.check("chmod 2555 "+launchPath, false, err.Error())
		return false
	}
	st, err := os.Stat(launchPath)
	ok := err == nil && st.Mode()&os.ModeSetgid != 0
	detail := how
	if err == nil {
		detail += "\n" + strings.TrimSpace(capture("ls", "-l", launchPath))
	}
	p.check("the launcher is root:"+groupName+", mode 2555", ok, detail)
	return ok
}

func (p *proof) idleRules() string {
	return fmt.Sprintf("block drop out quick proto { tcp udp } from any to any group %d\n", p.g)
}

func (p *proof) runRules() string {
	g, d := p.g, p.device
	r := fmt.Sprintf("pass out quick on %s all\n", d)
	r += fmt.Sprintf("pass out quick on lo0 proto { tcp udp } from any to any group %d tag TUBE_%d keep state\n", g, g)
	r += fmt.Sprintf("block drop in quick on lo0 proto { tcp udp } from any to any group != %d tagged TUBE_%d\n", g, g)
	r += fmt.Sprintf("pass out quick on ! %s route-to (%s %s) inet proto { tcp udp } from any to any group %d keep state\n", d, d, addr4, g)
	if p.ipv6 {
		r += fmt.Sprintf("pass out quick on ! %s route-to (%s %s) inet6 proto { tcp udp } from any to any group %d keep state\n", d, d, addr6, g)
	}
	r += fmt.Sprintf("block drop out quick proto { tcp udp } from any to any group %d\n", g)
	return r
}

// load loads the anchor whole from standard input, as the helper will.
func (p *proof) load(rules string) bool {
	cmd := exec.Command("pfctl", "-a", anchor, "-f", "-")
	cmd.Stdin = strings.NewReader(rules)
	o, err := cmd.CombinedOutput()
	p.logf("pfctl -a %s -f - with:\n  %s", anchor, strings.ReplaceAll(strings.TrimSpace(rules), "\n", "\n  "))
	if err != nil {
		p.check("loading the rules", false, err.Error()+"\n"+string(o))
		return false
	}
	time.Sleep(100 * time.Millisecond)
	return true
}

// client runs this program (or args[0] when it is a path) as the user,
// with or without the group, and checks whether it reached its address and
// whether its packets went into the device.
func (p *proof) client(title string, grouped, wantOK, wantDevice bool, args ...string) {
	if !strings.HasPrefix(args[0], "/") {
		args = append([]string{p.self}, args...)
	}
	gid := p.gid
	if grouped {
		gid = p.g
	}
	o, got, err := p.runAs(gid, args...)
	reached := err == nil
	detail := fmt.Sprintf("group %d: %s", gid, oneLine(o, err))
	detail += fmt.Sprintf("\npackets in %s: %d", p.device, len(got))
	for i, k := range got {
		if i < 4 {
			detail += "\n  " + k.String()
		}
	}
	p.check(title, reached == wantOK && (len(got) > 0) == wantDevice, detail)
}

func (p *proof) runAs(gid int, args ...string) (string, []packet, error) {
	p.mu.Lock()
	p.seen = nil
	p.mu.Unlock()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(p.uid), Gid: uint32(gid), Groups: []uint32{uint32(p.gid)}}}
	cmd.Dir = "/"
	o, err := cmd.CombinedOutput()
	time.Sleep(300 * time.Millisecond)
	p.mu.Lock()
	all := append([]packet(nil), p.seen...)
	p.mu.Unlock()
	// A packet of a flow of an earlier check (the retransmitted FIN of a
	// TCP connection that the device never closed) is not this check's.
	var got []packet
	for _, k := range all {
		if !p.old[k.flow()] {
			got = append(got, k)
		}
	}
	for _, k := range got {
		p.old[k.flow()] = true
	}
	return string(o), got, err
}

func (p *proof) launcher() {
	nonce := make([]byte, 16)
	if _, err := io.ReadFull(randReader(), nonce); err != nil {
		p.check("making a nonce", false, err.Error())
		return
	}
	hn := hex.EncodeToString(nonce)
	o, got, err := p.runAs(p.gid, launchPath, "launch", strconv.Itoa(p.gid), hn)
	p.logf("  the launcher, started as uid %d gid %d (its output):", p.uid, p.gid)
	for _, l := range strings.Split(strings.TrimSpace(o), "\n") {
		p.logf("    %s", l)
	}
	if err != nil {
		p.logf("    exit: %v", err)
	}
	lines := map[string]string{}
	for _, l := range strings.Split(o, "\n") {
		if k, v, ok := strings.Cut(l, ": "); ok {
			lines[k] = v
		}
	}
	p.check("the copy starts with the group as its effective group, the user's as its real one",
		lines["start"] == fmt.Sprintf("rgid %d egid %d", p.gid, p.g), "start: "+lines["start"])
	p.check("setregid(G, G) makes the group its real and effective group",
		lines["setregid"] == fmt.Sprintf("ok, rgid %d egid %d", p.g, p.g), "setregid: "+lines["setregid"])
	p.check("setegid(SUDO_GID) fails after it", strings.HasPrefix(lines["setegid"], "refused"), "setegid: "+lines["setegid"])
	p.check("setgid(SUDO_GID) fails after it", strings.HasPrefix(lines["setgid"], "refused"), "setgid: "+lines["setgid"])
	p.check("setregid(SUDO_GID, SUDO_GID) fails after it", strings.HasPrefix(lines["setregid back"], "refused"), "setregid back: "+lines["setregid back"])
	p.check("a program it starts (id) has the group as real and effective group",
		lines["child"] == fmt.Sprintf("%d %d", p.g, p.g), "child: "+lines["child"])
	p.check("its UDP goes through the device and is answered", strings.HasPrefix(lines["udp"], "answer"), "udp: "+lines["udp"])
	p.check("its TCP goes through the device and connects", strings.HasPrefix(lines["tcp"], "connected"), "tcp: "+lines["tcp"])

	var probe *packet
	for i := range got {
		k := got[i]
		if k.proto == 17 && k.dst.Equal(net.ParseIP("192.0.2.1")) && k.dport == 9 {
			probe = &got[i]
			break
		}
	}
	detail := "no packet to 192.0.2.1:9 in the device"
	ok := false
	if probe != nil {
		detail = probe.String()
		local := localAddress()
		ok = string(probe.data) == "tube-probe "+hn && (local == nil || probe.src.Equal(local))
		detail += fmt.Sprintf("\nthe machine's own address (route to 192.0.2.1): %v", local)
	}
	p.check("the probe (UDP to "+probeDest+" with the nonce) is seen in the device, with the machine's source address", ok, detail)
	detail = fmt.Sprintf("all packets in %s during the launcher:", p.device)
	for _, k := range got {
		detail += "\n  " + k.String()
	}
	p.logf("         %s", strings.ReplaceAll(detail, "\n", "\n         "))
}

// lbCase is one connection on 127.0.0.1 of the loopback matrix.
type lbCase struct {
	name    string
	grouped bool
	role    string // "tcp" or "udpsilent"
	to      string // "S", "G2" or "U"
}

var lbCases = []lbCase{
	{"TCP group -> S (tube-socks: a server of the group)", true, "tcp", "S"},
	{"TCP group -> G2 (another server of the group)", true, "tcp", "G2"},
	{"TCP group -> U (a server of the user)", true, "tcp", "U"},
	{"TCP user  -> S", false, "tcp", "S"},
	{"TCP user  -> G2", false, "tcp", "G2"},
	{"TCP user  -> U", false, "tcp", "U"},
	{"UDP group -> S", true, "udpsilent", "S"},
	{"UDP group -> U", true, "udpsilent", "U"},
	{"UDP user  -> S", false, "udpsilent", "S"},
	{"UDP user  -> G2", false, "udpsilent", "G2"},
}

// lbVariant is one set of loopback rules. want is what the design needs
// (true: the connection is made); a diagnostic variant is reported and
// not counted.
type lbVariant struct {
	title      string
	why        string
	rules      string
	want       map[string]bool
	diagnostic bool
}

func (p *proof) loopback() {
	addr := map[string]string{}
	for _, s := range []struct {
		name string
		gid  int
	}{{"S", p.g}, {"G2", p.g}, {"U", p.gid}} {
		a, err := p.serve(s.gid)
		if err != nil {
			p.check("starting the server "+s.name+" on 127.0.0.1", false, err.Error())
			return
		}
		addr[s.name] = a
	}
	port := func(n string) string { _, pt, _ := net.SplitHostPort(addr[n]); return pt }
	p.logf("  servers on 127.0.0.1 (TCP and UDP on each port): S %s and G2 %s of the group, U %s of the user", port("S"), port("G2"), port("U"))
	g, d := p.g, p.device
	tail := fmt.Sprintf("pass out quick on ! %s route-to (%s %s) inet proto { tcp udp } from any to any group %d keep state\n", d, d, addr4, g) +
		fmt.Sprintf("block drop out quick proto { tcp udp } from any to any group %d\n", g)
	isolated := map[string]bool{ // the group's loopback to itself, as on Linux
		"TCP group -> S": true, "TCP group -> G2": true, "TCP group -> U": false,
		"TCP user  -> S": false, "TCP user  -> G2": false, "TCP user  -> U": true,
		"UDP group -> S": true, "UDP group -> U": false, "UDP user  -> S": false, "UDP user  -> G2": false,
	}
	onlySocks := map[string]bool{ // the fallback: the group reaches tube-socks only
		"TCP group -> S": true, "TCP group -> G2": false, "TCP group -> U": false,
		"TCP user  -> S": false, "TCP user  -> G2": false, "TCP user  -> U": true,
		"UDP group -> S": true, "UDP group -> U": false, "UDP user  -> S": false, "UDP user  -> G2": false,
	}
	variants := []lbVariant{
		{
			title: "A. The rules of §19.6 as written (tag, keep state on lo0)",
			why:   "the first run: does it keep the group's loopback to itself?",
			rules: fmt.Sprintf("pass out quick on lo0 proto { tcp udp } from any to any group %d tag TUBE_%d keep state\n", g, g) +
				fmt.Sprintf("block drop in quick on lo0 proto { tcp udp } from any to any group != %d tagged TUBE_%d\n", g, g) + tail,
			want: isolated, diagnostic: true,
		},
		{
			title: "B. The same with no state on lo0",
			why:   "does the tag stay on a packet from out of lo0 to in, when no state is kept?",
			rules: fmt.Sprintf("pass out quick on lo0 proto { tcp udp } from any to any group %d tag TUBE_%d no state\n", g, g) +
				fmt.Sprintf("block drop in quick on lo0 proto { tcp udp } from any to any group != %d tagged TUBE_%d\n", g, g) + tail,
			want: isolated, diagnostic: true,
		},
		{
			title: "C. Inbound group, by port (no other rule)",
			why:   "does `group` on an inbound packet of lo0 name the receiving socket's group? (want: U refused for all, S and G2 open for all)",
			rules: fmt.Sprintf("block drop in quick on lo0 proto { tcp udp } from any to 127.0.0.1 port { %s %s %s } group != %d\n", port("S"), port("G2"), port("U"), g),
			want: map[string]bool{
				"TCP group -> S": true, "TCP group -> G2": true, "TCP group -> U": false,
				"TCP user  -> S": true, "TCP user  -> G2": true, "TCP user  -> U": false,
				"UDP group -> S": true, "UDP group -> U": false, "UDP user  -> S": true, "UDP user  -> G2": true,
			},
			diagnostic: true,
		},
		{
			title: "D. The group reaches tube-socks only, outbound rules only (the fallback of §19.6)",
			why:   "only outbound matching, which the experiment showed; no tag, no state on lo0",
			rules: fmt.Sprintf("block drop out quick on lo0 proto { tcp udp } from any to 127.0.0.1 port %s group != %d\n", port("S"), g) +
				fmt.Sprintf("pass out quick on lo0 proto { tcp udp } from any to 127.0.0.1 port %s group %d no state\n", port("S"), g) +
				fmt.Sprintf("pass out quick on lo0 proto { tcp udp } from 127.0.0.1 port %s to any group %d no state\n", port("S"), g) +
				fmt.Sprintf("block drop out quick on lo0 proto { tcp udp } from any to any group %d\n", g) + tail,
			want: onlySocks,
		},
	}
	for _, v := range variants {
		p.logf("\n  -- %s", v.title)
		p.logf("     (%s)", v.why)
		if !p.load(v.rules) {
			continue
		}
		hoped := true
		for _, c := range lbCases {
			key := c.name[:len("TCP group -> ")] + c.to // the keys of want
			gid := p.gid
			if c.grouped {
				gid = p.g
			}
			o, got, err := p.runAs(gid, p.self, c.role, addr[c.to])
			made := err == nil
			want := v.want[key]
			mark := "as wanted"
			if made != want {
				mark = "NOT as wanted"
				hoped = false
			}
			res := "blocked"
			if made {
				res = "made"
			}
			detail := fmt.Sprintf("%s: %s", res, oneLine(o, err))
			if len(got) > 0 {
				detail += fmt.Sprintf(" (and %d packets in the device)", len(got))
			}
			if v.diagnostic {
				p.logf("     %-52s %-13s %s", c.name, mark, detail)
			} else {
				p.check(fmt.Sprintf("%s: %s", c.name, map[bool]string{true: "made", false: "blocked"}[want]), made == want && len(got) == 0, detail)
			}
		}
		if v.diagnostic {
			p.logf("     => %s", map[bool]string{true: "all as wanted", false: "not all as wanted"}[hoped])
		}
	}
}

// serve starts a TCP server as the user with the group id gid on
// 127.0.0.1 and returns its address.
func (p *proof) serve(gid int) (string, error) {
	cmd := exec.Command(p.self, "serve")
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(p.uid), Gid: uint32(gid), Groups: []uint32{uint32(p.gid)}}, Setpgid: true}
	cmd.Dir = "/"
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	p.servers = append(p.servers, cmd)
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(strings.TrimSpace(line), "ready "), nil
}

func (p *proof) tryIPv6() {
	r := capture("route", "-n", "get", "-inet6", "default")
	if !strings.Contains(r, "interface:") {
		p.logf("  the Mac has no IPv6 default route; IPv6 could not be shown")
		p.logf("  route -n get -inet6 default: %s", strings.TrimSpace(r))
		return
	}
	if err := run("ifconfig", p.device, "inet6", addr6, "prefixlen", "128", "alias"); err != nil {
		p.check("ifconfig "+p.device+" inet6 "+addr6+"/128", false, err.Error())
		return
	}
	p.ipv6 = true
	if !p.load(p.runRules()) {
		return
	}
	p.client("UDP of the group over IPv6 goes into the device and is answered", true, true, true, "udp", udpDest6)
	p.client("UDP without the group over IPv6 does not go into the device", false, false, false, "udp", udpDest6)
}

func (p *proof) pump() {
	buf := make([]byte, 65536)
	for {
		n, err := unix.Read(p.fd, buf)
		if err != nil {
			return
		}
		if n < 5 {
			continue
		}
		raw := append([]byte(nil), buf[4:n]...)
		k, ok := parse(raw)
		if !ok {
			p.record(packet{family: int(raw[0] >> 4)})
			continue
		}
		p.record(k)
		var reply []byte
		switch {
		case k.proto == 17 && k.dport != 9:
			reply = buildUDP(k.dst, k.src, k.dport, k.sport, []byte("from the tunnel"))
		case k.proto == 6 && k.flags&0x02 != 0 && k.flags&0x10 == 0 && k.dport == 80:
			reply = buildTCP(k.dst, k.src, k.dport, k.sport, 1000, binary.BigEndian.Uint32(raw[ihl(raw)+4:])+1, 0x12)
		case k.proto == 6 && k.flags&0x01 != 0 && k.family == 4:
			// A FIN: the device answers with a reset, so that the
			// connection ends and is not sent again.
			reply = buildTCP(k.dst, k.src, k.dport, k.sport, binary.BigEndian.Uint32(raw[ihl(raw)+8:]), 0, 0x04)
		}
		if reply != nil {
			fam := []byte{0, 0, 0, 2}
			if k.family == 6 {
				fam = []byte{0, 0, 0, 30}
			}
			if _, err := unix.Write(p.fd, append(fam, reply...)); err != nil {
				p.record(packet{family: k.family, data: []byte("write: " + err.Error())})
			}
		}
	}
}

func (p *proof) record(k packet) {
	p.mu.Lock()
	p.seen = append(p.seen, k)
	p.mu.Unlock()
}

func (p *proof) cleanup() {
	p.once.Do(func() {
		p.logf("\n== Cleaning up")
		for _, s := range p.servers {
			if s.Process != nil {
				if err := syscall.Kill(-s.Process.Pid, syscall.SIGKILL); err != nil {
					p.logf("killing a server: %v", err)
				}
				if err := s.Wait(); err != nil && !strings.Contains(err.Error(), "killed") {
					p.logf("a server: %v", err)
				}
			}
		}
		if p.token != "" {
			if err := run("pfctl", "-a", anchor, "-F", "all"); err != nil {
				p.logf("flushing the anchor: %v", err)
			}
			if err := run("pfctl", "-X", p.token); err != nil {
				p.logf("giving back the token: %v", err)
			}
		}
		if p.fd >= 0 {
			if err := unix.Close(p.fd); err != nil {
				p.logf("closing the device: %v", err)
			}
		}
		if p.madeDir {
			if err := os.RemoveAll(proofDir); err != nil {
				p.logf("removing %s: %v", proofDir, err)
			}
		}
		if p.madeTools {
			if err := os.Remove(helperTools); err != nil {
				p.logf("removing %s: %v", helperTools, err)
			}
		}
		if p.madeGroup {
			if err := run("dscl", ".", "-delete", "/Groups/"+groupName); err != nil {
				p.logf("removing the group: %v", err)
			}
		}
		time.Sleep(200 * time.Millisecond)
		p.check("the group is gone", run("dscl", ".", "-read", "/Groups/"+groupName) != nil, "")
		_, err := os.Stat(proofDir)
		p.check(proofDir+" is gone", os.IsNotExist(err), "")
		if p.madeTools {
			_, err := os.Stat(helperTools)
			p.check(helperTools+" (made by this run) is gone", os.IsNotExist(err), "")
		}
		rules := pfRules()
		p.check("the anchor is empty", rules == "", rules)
		if p.device != "" {
			p.check(p.device+" is gone", run("ifconfig", p.device) != nil, "")
		}
		p.logf("the pf token was given back: %v", p.token != "")
	})
}

// ---------------------------------------------------------------- the user's side

func role(name string, a []string) int {
	switch name {
	case "udp", "udpsilent":
		return udpClient(a[0], name == "udp")
	case "tcp":
		return tcpClient(a[0])
	case "serve":
		return serve()
	case "launch":
		return launch(a)
	}
	fmt.Println("proof: unknown role", name)
	return 2
}

func udpClient(addr string, verbose bool) int {
	msg, ok := tryUDP(addr, verbose)
	fmt.Println(msg)
	if !ok {
		return 1
	}
	return 0
}

func tryUDP(addr string, verbose bool) (string, bool) {
	c, err := net.Dial("udp", addr)
	if err != nil {
		return "dial: " + err.Error(), false
	}
	defer closeQuietly(c)
	if _, err := c.Write([]byte("hello")); err != nil {
		return "write: " + err.Error(), false
	}
	if err := c.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		return "deadline: " + err.Error(), false
	}
	b := make([]byte, 100)
	n, err := c.Read(b)
	if err != nil {
		return fmt.Sprintf("no answer (%v), local address %s, egid %d", err, c.LocalAddr(), os.Getegid()), false
	}
	if !verbose {
		return fmt.Sprintf("answer %q", b[:n]), true
	}
	return fmt.Sprintf("answer %q, local address %s, egid %d", b[:n], c.LocalAddr(), os.Getegid()), true
}

func tcpClient(addr string) int {
	msg, ok := tryTCP(addr)
	fmt.Println(msg)
	if !ok {
		return 1
	}
	return 0
}

func tryTCP(addr string) (string, bool) {
	c, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return "connect: " + err.Error(), false
	}
	defer closeQuietly(c)
	msg := ""
	if err := c.SetReadDeadline(time.Now().Add(time.Second)); err == nil {
		b := make([]byte, 100)
		if n, err := c.Read(b); err == nil {
			msg = fmt.Sprintf(", read %q", strings.TrimSpace(string(b[:n])))
		}
	}
	return fmt.Sprintf("connected from %s, egid %d%s", c.LocalAddr(), os.Getegid(), msg), true
}

// serve listens on 127.0.0.1 for TCP, and also for UDP on the same port,
// says where on standard output, and greets every connection.
func serve() int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println("listen:", err)
		return 1
	}
	u, err := net.ListenPacket("udp", l.Addr().String())
	if err == nil {
		go func() {
			b := make([]byte, 100)
			for {
				_, from, err := u.ReadFrom(b)
				if err != nil {
					return
				}
				if _, err := u.WriteTo([]byte("udp hello"), from); err != nil {
					return
				}
			}
		}()
	}
	fmt.Printf("ready %s\n", l.Addr())
	for {
		c, err := l.Accept()
		if err != nil {
			return 1
		}
		if _, err := fmt.Fprintf(c, "hello from egid %d\n", os.Getegid()); err != nil {
			fmt.Fprintln(os.Stderr, "write:", err)
		}
		closeQuietly(c)
	}
}

// launch is what §19.8's launcher does, without the helper: run from the
// setgid copy as the user.
func launch(a []string) int {
	if len(a) != 2 {
		fmt.Println("usage: launch <the user's gid> <nonce>")
		return 2
	}
	userGID, err := strconv.Atoi(a[0])
	if err != nil {
		fmt.Println("bad gid:", err)
		return 2
	}
	g := os.Getegid()
	fmt.Printf("start: rgid %d egid %d\n", os.Getgid(), g)
	if g == os.Getgid() {
		fmt.Println("setregid: not tried, the effective group is the real one")
		return 1
	}
	if err := unix.Setregid(g, g); err != nil {
		fmt.Printf("setregid: %v\n", err)
		return 1
	}
	fmt.Printf("setregid: ok, rgid %d egid %d\n", os.Getgid(), os.Getegid())
	refused := func(name string, err error) {
		if err != nil {
			fmt.Printf("%s: refused (%v), egid %d\n", name, err, os.Getegid())
		} else {
			fmt.Printf("%s: allowed, rgid %d egid %d\n", name, os.Getgid(), os.Getegid())
		}
	}
	refused("setegid", unix.Setegid(userGID))
	refused("setgid", unix.Setgid(userGID))
	refused("setregid back", unix.Setregid(userGID, userGID))
	o1, err1 := exec.Command("/usr/bin/id", "-g").Output()
	o2, err2 := exec.Command("/usr/bin/id", "-rg").Output()
	if err1 != nil || err2 != nil {
		fmt.Printf("child: %v %v\n", err1, err2)
	} else {
		fmt.Printf("child: %s %s\n", strings.TrimSpace(string(o1)), strings.TrimSpace(string(o2)))
	}
	if c, err := net.Dial("udp", probeDest); err != nil {
		fmt.Println("probe: dial:", err)
	} else {
		if _, err := c.Write([]byte("tube-probe " + a[1])); err != nil {
			fmt.Println("probe: write:", err)
		} else {
			fmt.Printf("probe: sent from %s\n", c.LocalAddr())
		}
		closeQuietly(c)
	}
	msg, _ := tryUDP(udpDest, true)
	fmt.Printf("udp: %s\n", msg)
	msg, _ = tryTCP(tcpDest)
	fmt.Printf("tcp: %s\n", msg)
	return 0
}

// ---------------------------------------------------------------- helpers

func openUtun() (int, string, error) {
	fd, err := unix.Socket(unix.AF_SYSTEM, unix.SOCK_DGRAM, sysprotoControl)
	if err != nil {
		return -1, "", err
	}
	info := &unix.CtlInfo{}
	copy(info.Name[:], "com.apple.net.utun_control")
	if err := unix.IoctlCtlInfo(fd, info); err != nil {
		closeFD(fd)
		return -1, "", err
	}
	if err := unix.Connect(fd, &unix.SockaddrCtl{ID: info.Id, Unit: 0}); err != nil {
		closeFD(fd)
		return -1, "", err
	}
	name, err := unix.GetsockoptString(fd, sysprotoControl, 2) // UTUN_OPT_IFNAME
	if err != nil {
		closeFD(fd)
		return -1, "", err
	}
	return fd, name, nil
}

func ihl(b []byte) int { return int(b[0]&15) * 4 }

func parse(b []byte) (packet, bool) {
	var k packet
	var l4 []byte
	switch b[0] >> 4 {
	case 4:
		if len(b) < 20 || len(b) < ihl(b) {
			return k, false
		}
		k.family, k.proto = 4, b[9]
		k.src, k.dst = net.IP(append([]byte(nil), b[12:16]...)), net.IP(append([]byte(nil), b[16:20]...))
		l4 = b[ihl(b):]
	case 6:
		if len(b) < 40 {
			return k, false
		}
		k.family, k.proto = 6, b[6]
		k.src, k.dst = net.IP(append([]byte(nil), b[8:24]...)), net.IP(append([]byte(nil), b[24:40]...))
		l4 = b[40:]
	default:
		return k, false
	}
	if (k.proto == 6 || k.proto == 17) && len(l4) >= 8 {
		k.sport, k.dport = binary.BigEndian.Uint16(l4), binary.BigEndian.Uint16(l4[2:])
		if k.proto == 6 && len(l4) >= 14 {
			k.flags = l4[13]
		}
		if k.proto == 17 {
			k.data = append([]byte(nil), l4[8:]...)
		}
	}
	return k, true
}

func csum(b []byte, init uint32) uint16 {
	s := init
	for i := 0; i+1 < len(b); i += 2 {
		s += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	if len(b)%2 == 1 {
		s += uint32(b[len(b)-1]) << 8
	}
	for s>>16 != 0 {
		s = s&0xffff + s>>16
	}
	return ^uint16(s)
}

func pseudo(src, dst net.IP, proto byte, n int) uint32 {
	var s uint32
	a, b := src.To4(), dst.To4()
	if a == nil {
		a, b = src.To16(), dst.To16()
	}
	for _, ip := range [][]byte{a, b} {
		for i := 0; i < len(ip); i += 2 {
			s += uint32(binary.BigEndian.Uint16(ip[i:]))
		}
	}
	return s + uint32(proto) + uint32(n)
}

func header(src, dst net.IP, proto byte, payload []byte) []byte {
	if src.To4() != nil {
		h := make([]byte, 20)
		h[0], h[8], h[9] = 0x45, 64, proto
		binary.BigEndian.PutUint16(h[2:], uint16(20+len(payload)))
		copy(h[12:], src.To4())
		copy(h[16:], dst.To4())
		binary.BigEndian.PutUint16(h[10:], csum(h, 0))
		return append(h, payload...)
	}
	h := make([]byte, 40)
	h[0] = 0x60
	binary.BigEndian.PutUint16(h[4:], uint16(len(payload)))
	h[6], h[7] = proto, 64
	copy(h[8:], src.To16())
	copy(h[24:], dst.To16())
	return append(h, payload...)
}

func buildUDP(src, dst net.IP, sp, dp uint16, data []byte) []byte {
	u := make([]byte, 8+len(data))
	binary.BigEndian.PutUint16(u, sp)
	binary.BigEndian.PutUint16(u[2:], dp)
	binary.BigEndian.PutUint16(u[4:], uint16(len(u)))
	copy(u[8:], data)
	binary.BigEndian.PutUint16(u[6:], csum(u, pseudo(src, dst, 17, len(u))))
	return header(src, dst, 17, u)
}

func buildTCP(src, dst net.IP, sp, dp uint16, seq, ack uint32, flags byte) []byte {
	t := make([]byte, 20)
	binary.BigEndian.PutUint16(t, sp)
	binary.BigEndian.PutUint16(t[2:], dp)
	binary.BigEndian.PutUint32(t[4:], seq)
	binary.BigEndian.PutUint32(t[8:], ack)
	t[12], t[13] = 5<<4, flags
	binary.BigEndian.PutUint16(t[14:], 65535)
	binary.BigEndian.PutUint16(t[16:], csum(t, pseudo(src, dst, 6, len(t))))
	return header(src, dst, 6, t)
}

// localAddress is the source address the machine picks for 192.0.2.1.
func localAddress() net.IP {
	m := regexp.MustCompile(`interface: (\S+)`).FindStringSubmatch(capture("route", "-n", "get", "192.0.2.1"))
	if m == nil {
		return nil
	}
	ifc, err := net.InterfaceByName(m[1])
	if err != nil {
		return nil
	}
	addrs, err := ifc.Addrs()
	if err != nil {
		return nil
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
			return n.IP.To4()
		}
	}
	return nil
}

func randReader() io.Reader {
	f, err := os.Open("/dev/urandom")
	if err != nil {
		return strings.NewReader("")
	}
	return f
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o555)
}

// failure is the error of this program: it reports, it does not route.
type failure string

func (f failure) Error() string { return string(f) }

func run(name string, a ...string) error {
	o, err := exec.Command(name, a...).CombinedOutput()
	if err != nil {
		return failure(fmt.Sprintf("%s %s: %v: %s", name, strings.Join(a, " "), err, strings.TrimSpace(string(o))))
	}
	return nil
}

// pfRules is what the anchor holds, without pfctl's lines about ALTQ.
func pfRules() string {
	var keep []string
	for _, l := range strings.Split(capture("pfctl", "-a", anchor, "-s", "rules"), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.Contains(l, "ALTQ") {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "\n")
}

func capture(name string, a ...string) string {
	o, err := exec.Command(name, a...).CombinedOutput()
	if err != nil {
		return string(o) + "(" + err.Error() + ")"
	}
	return string(o)
}

func oneLine(o string, err error) string {
	s := strings.TrimSpace(strings.ReplaceAll(strings.TrimSpace(o), "\n", " | "))
	if err != nil {
		s += " (" + err.Error() + ")"
	}
	return s
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return l
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func closeQuietly(c io.Closer) {
	if err := c.Close(); err != nil {
		fmt.Fprintln(os.Stderr, "close:", err)
	}
}

func closeFD(fd int) {
	if err := unix.Close(fd); err != nil {
		fmt.Fprintln(os.Stderr, "close:", err)
	}
}

// sysprotoControl is SYSPROTO_CONTROL of <sys/kern_control.h>.
const sysprotoControl = 2
