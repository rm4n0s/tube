// SPDX-License-Identifier: GPL-2.0-only

//go:build darwin

package helper

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/core/helperwire"
	"github.com/rm4n0s/tube/internal/core/logging"
	"golang.org/x/sys/unix"
)

// The Tags of installing, removing and asking the helper.
const (
	TagNeedsRoot        = "HelperInstallNeedsRoot"
	TagPfConfReadFailed = "HelperPfConfReadFailed"
	TagPfConfNoAnchor   = "HelperPfConfNoAnchor"
	TagBusy             = "HelperBusy"
	TagNotInstalled     = "HelperNotInstalled"
	TagExecutableFailed = "HelperExecutableFailed"
	TagDirFailed        = "HelperDirFailed"
	TagCopyFailed       = "HelperCopyFailed"
	TagGroupsReadFailed = "HelperGroupsReadFailed"
	TagGroupFailed      = "HelperGroupFailed"
	TagGroupDelete      = "HelperGroupDeleteFailed"
	TagNoFreeGID        = "HelperNoFreeGroupID"
	TagLauncherFailed   = "HelperLauncherFailed"
	TagConfigWriteFail  = "HelperConfigWriteFailed"
	TagPlistWriteFailed = "HelperPlistWriteFailed"
	TagBootstrapFailed  = "HelperBootstrapFailed"
	TagBootoutFailed    = "HelperBootoutFailed"
	TagNoAnswer         = "HelperNoAnswer"
	TagRemoveFailed     = "HelperRemoveFailed"
	TagAnswerUnexpected = "HelperAnswerUnexpected"
	TagRefused          = "HelperRefused"
	TagConfigReadFailed = "HelperConfigReadFailed"
	TagConfigParse      = "HelperConfigParseFailed"
	TagConfigInvalid    = "HelperConfigInvalid"
	TagRunUsage         = "HelperRunUsage"
)

// Paths are where the helper is installed (§19.3). The root tests install a helper of their own
// (§19.13) with other Paths.
type Paths struct {
	// Label is launchd's name of the helper.
	Label string
	// Dir holds the copy of the binary that runs as the helper, and the launchers.
	Dir string
	// ConfigFile is helper.json.
	ConfigFile string
	// Plist is the LaunchDaemon's file.
	Plist string
	// Socket is the helper's socket.
	Socket string
	// Log is the helper's log.
	Log string
	// GroupPrefix is the start of the slots' groups: "_tube" and the slot's number.
	GroupPrefix string
	// AnchorPrefix is the start of the slots' anchors.
	AnchorPrefix string
	// Slots is how many slots there are.
	Slots int
	// FirstGID is the lowest group id that a slot's group may get.
	FirstGID uint32
	// PfConf is pf's configuration, which must let the anchors in.
	PfConf string
}

// DefaultPaths are the Paths of the helper that `sudo tube --install-helper` installs. Its socket
// is helperwire.Socket, which is the test helper's in a build of the root tests.
func DefaultPaths() Paths {
	return Paths{
		Label:        "io.github.rm4n0s.tube.helper",
		Dir:          "/Library/PrivilegedHelperTools/io.github.rm4n0s.tube",
		ConfigFile:   "/Library/Application Support/io.github.rm4n0s.tube/helper.json",
		Plist:        "/Library/LaunchDaemons/io.github.rm4n0s.tube.helper.plist",
		Socket:       helperwire.Socket,
		Log:          "/Library/Logs/io.github.rm4n0s.tube/helper.log",
		GroupPrefix:  "_tube",
		AnchorPrefix: "com.apple/tube.",
		Slots:        helperwire.Slots,
		FirstGID:     470,
		PfConf:       "/etc/pf.conf",
	}
}

// Config is helper.json: what the helper reads when launchd starts it.
type Config struct {
	// Version is the version of Tube that installed it.
	Version string `json:"version"`
	// Socket is where it listens.
	Socket string `json:"socket"`
	// Log is its log.
	Log string `json:"log"`
	// AnchorPrefix is the start of the slots' anchors.
	AnchorPrefix string `json:"anchor_prefix"`
	// Slots are the slots.
	Slots []SlotConfig `json:"slots"`
}

// helperName is the helper's argv[0]: the binary started under this name is the helper.
const helperName = "tube-helper"

// IsHelper says whether this process was started as the helper.
func IsHelper(args []string) bool {
	return len(args) > 0 && filepath.Base(args[0]) == helperName
}

// waitHello is how long Install waits for the helper that it started to answer.
const waitHello = 10 * time.Second

// needRoot fails unless the process runs as root.
func needRoot(command string) error {
	if os.Geteuid() != 0 {
		return errors.New(TagNeedsRoot, "this needs root; run: sudo tube "+command, "command", command)
	}
	return nil
}

// checkPfConf fails unless pf's configuration lets the anchors in (§19.3, step 1).
func checkPfConf(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return errors.NewErr(TagPfConfReadFailed, err).SetMetadata("path", path)
	}
	for _, l := range strings.Split(string(data), "\n") {
		if strings.Join(strings.Fields(l), " ") == `anchor "com.apple/*"` {
			return nil
		}
	}
	return errors.New(TagPfConfNoAnchor, path+` has no line anchor "com.apple/*", which the helper's rules need; Tube does not change it`, "path", path)
}

// Install installs the helper as §19.3 says, saying each step with say, and returns once it
// answers hello with version. A helper that is installed already is replaced, unless it has
// runs.
func Install(ctx context.Context, p Paths, version string, say func(string)) error {
	if err := needRoot("--install-helper"); err != nil {
		return err
	}
	if err := checkPfConf(p.PfConf); err != nil {
		return err
	}
	if err := checkNotBusy(ctx, p.Socket); err != nil {
		return err
	}
	if err := bootout(ctx, p.Label); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return errors.NewErr(TagExecutableFailed, err)
	}
	binary := filepath.Join(p.Dir, "tube")
	say("copying " + self + " to " + binary)
	if err := makeDir(p.Dir); err != nil {
		return err
	}
	if err := copyFile(self, binary, 0, 0, 0o755); err != nil {
		return err
	}
	slots, err := makeGroups(ctx, p, say)
	if err != nil {
		return err
	}
	for i := range slots {
		say("making the launcher " + slots[i].Launcher + " (setgid " + slots[i].Group + ")")
		if err := makeLauncher(binary, slots[i].Launcher, slots[i].GID); err != nil {
			return err
		}
	}
	cfg := Config{Version: version, Socket: p.Socket, Log: p.Log, AnchorPrefix: p.AnchorPrefix, Slots: slots}
	say("writing " + p.ConfigFile)
	if err := makeDir(filepath.Dir(p.ConfigFile)); err != nil {
		return err
	}
	if err := writeConfig(p.ConfigFile, cfg); err != nil {
		return err
	}
	if err := makeDir(filepath.Dir(p.Log)); err != nil {
		return err
	}
	say("writing " + p.Plist + " and starting the helper")
	if err := writeFile(p.Plist, plist(p.Label, binary, p.ConfigFile)); err != nil {
		return errors.NewErr(TagPlistWriteFailed, err).SetMetadata("path", p.Plist)
	}
	if out, err := run(exec.CommandContext(ctx, "/bin/launchctl", "bootstrap", "system", p.Plist), ""); err != nil {
		return errors.NewErr(TagBootstrapFailed, err).SetMetadata("plist", p.Plist, "output", out)
	}
	deadline := time.Now().Add(waitHello)
	for {
		err := Hello(ctx, p.Socket, version)
		if err == nil {
			say("the helper is installed, version " + version)
			return nil
		}
		if !time.Now().Before(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// checkNotBusy fails when the helper answers and has runs: it is not installed again or
// removed under them. A helper that does not answer has none.
func checkNotBusy(ctx context.Context, socket string) error {
	st, err := Status(ctx, socket)
	if err != nil || len(st.Uses) == 0 {
		return nil
	}
	uses := st.Uses
	var runs []string
	for _, u := range uses {
		runs = append(runs, "slot "+strconv.Itoa(u.Slot)+" of uid "+strconv.FormatUint(uint64(u.UID), 10))
	}
	return errors.New(TagBusy, "the helper has runs ("+strings.Join(runs, ", ")+"); end them first", "runs", len(uses))
}

// makeDir makes a folder of root with mode 0755.
func makeDir(dir string) error {
	err := os.MkdirAll(dir, 0o755)
	if err == nil {
		err = os.Chown(dir, 0, 0)
	}
	if err == nil {
		err = os.Chmod(dir, 0o755)
	}
	if err != nil {
		return errors.NewErr(TagDirFailed, err).SetMetadata("path", dir)
	}
	return nil
}

// copyFile copies src to dst through a file beside it, with the owner and the mode.
func copyFile(src, dst string, uid, gid int, mode os.FileMode) error {
	if err := copyOS(src, dst, uid, gid, mode); err != nil {
		return errors.NewErr(TagCopyFailed, err).SetMetadata("from", src, "path", dst)
	}
	return nil
}

// copyOS is copyFile, returning the operating system's errors as they are.
func copyOS(src, dst string, uid, gid int, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	// Only read: closing it loses nothing.
	defer func() { _ = in.Close() }()
	tmp := dst + ".new"
	if err := os.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chown(tmp, uid, gid)
	}
	if err == nil {
		// After chown, which clears the setgid bit.
		err = os.Chmod(tmp, mode)
	}
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		_ = os.Remove(tmp) // the copy failed already; what is left of it is not wanted
	}
	return err
}

// makeLauncher makes a slot's launcher (§19.3, step 3): an APFS clone of the binary, or a copy
// where cloning does not work, of root and the slot's group, mode 2555.
func makeLauncher(binary, launcher string, gid uint32) error {
	err := os.Remove(launcher)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if err == nil && unix.Clonefile(binary, launcher, unix.CLONE_NOFOLLOW) != nil {
		// Not APFS: a copy, through a file beside it.
		err = copyOS(binary, launcher, 0, int(gid), 0o555|os.ModeSetgid)
	} else if err == nil {
		err = os.Chown(launcher, 0, int(gid))
		if err == nil {
			// After chown, which clears the setgid bit.
			err = os.Chmod(launcher, 0o555|os.ModeSetgid)
		}
	}
	if err != nil {
		return errors.NewErr(TagLauncherFailed, err).SetMetadata("path", launcher)
	}
	return nil
}

// writeConfig writes helper.json.
func writeConfig(path string, cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err == nil {
		err = writeFile(path, append(data, '\n'))
	}
	if err != nil {
		return errors.NewErr(TagConfigWriteFail, err).SetMetadata("path", path)
	}
	return nil
}

// writeFile writes a file of root with mode 0644, atomically.
func writeFile(path string, data []byte) error {
	tmp := path + ".new"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// plist is the LaunchDaemon (§19.3, step 5): launchd starts the binary as tube-helper with its
// configuration, at load and again whenever it ends.
func plist(label, binary, config string) []byte {
	esc := func(s string) string {
		var b bytes.Buffer
		// A bytes.Buffer takes every write.
		_ = xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + esc(label) + `</string>
	<key>Program</key>
	<string>` + esc(binary) + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + helperName + `</string>
		<string>--config</string>
		<string>` + esc(config) + `</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
</dict>
</plist>
`)
}

// groupIDs reads the machine's groups and their ids.
func groupIDs(ctx context.Context) (map[string]uint32, error) {
	out, err := run(exec.CommandContext(ctx, "/usr/bin/dscl", ".", "-list", "/Groups", "PrimaryGroupID"), "")
	if err != nil {
		return nil, errors.NewErr(TagGroupsReadFailed, err).SetMetadata("output", out)
	}
	groups := map[string]uint32{}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 {
			continue
		}
		if id, err := strconv.ParseUint(f[1], 10, 32); err == nil {
			groups[f[0]] = uint32(id)
		}
	}
	return groups, nil
}

// makeGroups makes the slots' groups (§19.3, step 3), keeping those that exist, with the
// lowest free ids from FirstGID up, and returns the slots.
func makeGroups(ctx context.Context, p Paths, say func(string)) ([]SlotConfig, error) {
	groups, err := groupIDs(ctx)
	if err != nil {
		return nil, err
	}
	used := map[uint32]bool{}
	for _, id := range groups {
		used[id] = true
	}
	next := p.FirstGID
	var slots []SlotConfig
	for n := 1; n <= p.Slots; n++ {
		name := p.GroupPrefix + strconv.Itoa(n)
		s := SlotConfig{N: n, Group: name, Launcher: filepath.Join(p.Dir, "launch-"+strconv.Itoa(n))}
		if id, ok := groups[name]; ok {
			s.GID = id
			slots = append(slots, s)
			continue
		}
		for used[next] {
			next++
		}
		if next >= 500 {
			// 500 and up are the ids of people's accounts and groups.
			return nil, errors.New(TagNoFreeGID, "no free group id under 500 for the helper's groups", "first", p.FirstGID)
		}
		s.GID, used[next] = next, true
		say("making the group " + name + " (" + strconv.FormatUint(uint64(next), 10) + ")")
		record := "/Groups/" + name
		for _, args := range [][]string{
			{".", "-create", record},
			{".", "-create", record, "PrimaryGroupID", strconv.FormatUint(uint64(next), 10)},
			{".", "-create", record, "RealName", "Tube slot " + strconv.Itoa(n)},
			{".", "-create", record, "Password", "*"},
		} {
			if out, err := run(exec.CommandContext(ctx, "/usr/bin/dscl", args...), ""); err != nil {
				return nil, errors.NewErr(TagGroupFailed, err).SetMetadata("group", name, "output", out)
			}
		}
		slots = append(slots, s)
	}
	return slots, nil
}

// loaded says whether launchd has the helper.
func loaded(ctx context.Context, label string) bool {
	_, err := run(exec.CommandContext(ctx, "/bin/launchctl", "print", "system/"+label), "")
	return err == nil
}

// bootout stops the helper and takes it out of launchd, when launchd has it. launchctl waits
// for it to end: it ends every run first (§19.10).
func bootout(ctx context.Context, label string) error {
	if !loaded(ctx, label) {
		return nil
	}
	if out, err := run(exec.CommandContext(ctx, "/bin/launchctl", "bootout", "system/"+label), ""); err != nil && loaded(ctx, label) {
		return errors.NewErr(TagBootoutFailed, err).SetMetadata("label", label, "output", out)
	}
	return nil
}

// Uninstall removes the helper (§19.3): it stops it, removes the rules of pf that are left in
// its anchors, its files and folders, and its groups.
func Uninstall(ctx context.Context, p Paths, say func(string)) error {
	if err := needRoot("--uninstall-helper"); err != nil {
		return err
	}
	if err := checkNotBusy(ctx, p.Socket); err != nil {
		return err
	}
	say("stopping the helper")
	if err := bootout(ctx, p.Label); err != nil {
		return err
	}
	var m RealMachine
	for n := 1; n <= p.Slots; n++ {
		// An anchor that has no rules is not an error.
		if err := m.FlushRules(ctx, p.AnchorPrefix+strconv.Itoa(n)); err != nil {
			say("the rules of slot " + strconv.Itoa(n) + " could not be removed: " + err.Error())
		}
	}
	say("removing the files")
	// RemoveAll removes a file too, and a path that is gone already is not an error.
	for _, path := range []string{p.Plist, p.ConfigFile, p.Socket, p.Dir, filepath.Dir(p.ConfigFile)} {
		if err := os.RemoveAll(path); err != nil {
			return errors.NewErr(TagRemoveFailed, err).SetMetadata("path", path)
		}
	}
	groups, err := groupIDs(ctx)
	if err != nil {
		return err
	}
	for n := 1; n <= p.Slots; n++ {
		name := p.GroupPrefix + strconv.Itoa(n)
		if _, ok := groups[name]; !ok {
			continue
		}
		say("removing the group " + name)
		if out, err := run(exec.CommandContext(ctx, "/usr/bin/dscl", ".", "-delete", "/Groups/"+name), ""); err != nil {
			return errors.NewErr(TagGroupDelete, err).SetMetadata("group", name, "output", out)
		}
	}
	say("the helper is removed; its log stays in " + p.Log)
	return nil
}

// dial connects to the helper's socket.
func dial(ctx context.Context, socket string) (*net.UnixConn, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, errors.NewErr(TagNotInstalled, err).SetMetadata("socket", socket)
	}
	uc := c.(*net.UnixConn)
	if err := uc.SetDeadline(time.Now().Add(messageDeadline)); err != nil {
		_ = uc.Close()
		return nil, errors.NewErr(TagNoAnswer, err)
	}
	return uc, nil
}

// askHelper sends m to the helper and reads its answer, which must be of the type want; a failed
// answer is the helper's error.
func askHelper(ctx context.Context, socket string, m helperwire.Message, want string) (helperwire.Message, error) {
	c, err := dial(ctx, socket)
	if err != nil {
		return helperwire.Message{}, err
	}
	// The answer was read, or the asking failed already.
	defer func() { _ = c.Close() }()
	if err := helperwire.Write(c, m, -1); err != nil {
		return helperwire.Message{}, err
	}
	reply, fd, err := helperwire.Read(c)
	if fd >= 0 {
		// The answers that are asked here carry none.
		_ = unix.Close(fd)
	}
	if err != nil {
		return helperwire.Message{}, err
	}
	if reply.Type == want {
		return reply, nil
	}
	if reply.Type == helperwire.TypeFailed {
		// The helper's Tag is told, not taken: Tube's Tags are made where it finds the failure.
		return reply, errors.New(TagRefused, "the helper refused: "+reply.Text, "tag", reply.Tag, "route", reply.Route)
	}
	return reply, errors.New(TagAnswerUnexpected, "the helper answered unexpectedly", "type", reply.Type)
}

// Status asks the helper for its version and the slots in use (§19.3, `tube --helper-status`).
func Status(ctx context.Context, socket string) (helperwire.Message, error) {
	return askHelper(ctx, socket, helperwire.Message{Type: helperwire.TypeStatus}, helperwire.TypeStatus)
}

// Hello says hello to the helper with version (§19.11).
func Hello(ctx context.Context, socket, version string) error {
	_, err := askHelper(ctx, socket, helperwire.Message{Type: helperwire.TypeHello, Version: version}, helperwire.TypeWelcome)
	return err
}

// readConfig reads helper.json and checks it.
func readConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, errors.NewErr(TagConfigReadFailed, err).SetMetadata("path", path)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, errors.NewErr(TagConfigParse, err).SetMetadata("path", path)
	}
	var why string
	switch {
	case !filepath.IsAbs(cfg.Socket) || !filepath.IsAbs(cfg.Log):
		why = "the socket and the log need absolute paths"
	case !strings.HasPrefix(cfg.AnchorPrefix, "com.apple/") || strings.ContainsAny(cfg.AnchorPrefix, " \t\n\"*"):
		why = "the anchors must be under com.apple/"
	case len(cfg.Slots) == 0 || len(cfg.Slots) > helperwire.Slots:
		why = "1 to " + strconv.Itoa(helperwire.Slots) + " slots"
	}
	for i, s := range cfg.Slots {
		if why != "" {
			break
		}
		switch {
		case s.N != i+1:
			why = "the slots are numbered from 1"
		case s.GID == 0 || slices.ContainsFunc(cfg.Slots[:i], func(o SlotConfig) bool { return o.GID == s.GID }):
			why = "each slot has a group id of its own"
		case !filepath.IsAbs(s.Launcher):
			why = "a launcher needs an absolute path"
		}
	}
	if why != "" {
		return Config{}, errors.New(TagConfigInvalid, "helper.json is not valid: "+why, "path", path)
	}
	return cfg, nil
}

// Run is the helper, started by launchd as `tube-helper --config <helper.json>`, until SIGTERM;
// version is the binary's. It returns the exit status.
func Run(ctx context.Context, args []string, version string, stderr io.Writer) int {
	err := runHelper(ctx, args, version)
	if err != nil {
		// launchd keeps what a daemon writes on standard error nowhere; the log has it too.
		_, _ = io.WriteString(stderr, "tube-helper: "+err.Error()+"\n")
		return 1
	}
	return 0
}

// runHelper is Run, returning its error.
func runHelper(ctx context.Context, args []string, version string) error {
	if len(args) != 2 || args[0] != "--config" {
		return errors.New(TagRunUsage, "usage: tube-helper --config <helper.json>")
	}
	cfg, err := readConfig(args[1])
	if err != nil {
		return err
	}
	log, closer, err := logging.OpenWithMode(ctx, cfg.Log, slog.LevelInfo, 0o644)
	if err != nil {
		return err
	}
	// The helper ends; a log that cannot be closed has nowhere to be told.
	defer func() { _ = closer.Close() }()
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	log.Info("the helper starts", "version", version, "installed by", cfg.Version, "slots", len(cfg.Slots))
	ln, err := listen(cfg.Socket)
	if err != nil {
		log.Error("listening", "err", err)
		return err
	}
	s := New(Options{Machine: RealMachine{}, Clock: clock.System(), Log: log, Version: version, Slots: cfg.Slots, AnchorPrefix: cfg.AnchorPrefix})
	s.Start(ctx)
	err = s.Serve(ctx, ln)
	if err != nil {
		log.Error("serving", "err", err)
	}
	log.Info("the helper stops")
	return err
}
