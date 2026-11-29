// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

// Package wlpointer is a pointer for the tests and the proofs of gtube that run the real
// program in a headless compositor (scripts/headless.sh): the compositor has no input device
// there, so its seat has no pointer and nothing can be clicked. wlpointer is a small Wayland
// client that asks the compositor for a virtual pointer (the protocol
// wlr-virtual-pointer-unstable-v1, which sway has) and moves and clicks it, as the mouse of a
// user would: the window gets the real events of a pointer.
//
// It is only ever pointed at the compositor of a test: never at the desktop of the user.
package wlpointer

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"path/filepath"
	"time"

	"github.com/rm4n0s/errors"
)

// The Tags of the errors of this package.
const (
	// TagNoDisplay is an environment that names no Wayland compositor.
	TagNoDisplay = "PointerNoDisplay"
	// TagNoRuntimeDir is an environment that names a compositor, and not the folder of its socket.
	TagNoRuntimeDir = "PointerNoRuntimeDir"
	// TagConnectFailed is a compositor whose socket cannot be opened.
	TagConnectFailed = "PointerConnectFailed"
	// TagWriteFailed is a request that could not be sent.
	TagWriteFailed = "PointerWriteFailed"
	// TagReadFailed is an answer of the compositor that could not be read.
	TagReadFailed = "PointerReadFailed"
	// TagCutShort is an answer of the compositor that ended in the middle of a message.
	TagCutShort = "PointerMessageCutShort"
	// TagMessageInvalid is an answer of the compositor that is not a Wayland message.
	TagMessageInvalid = "PointerMessageInvalid"
	// TagUnsupported is a compositor without virtual pointers.
	TagUnsupported = "PointerUnsupported"
	// TagRefused is a compositor that answered a request with a protocol error.
	TagRefused = "PointerRefused"
	// TagCloseFailed is a connection that could not be closed.
	TagCloseFailed = "PointerCloseFailed"
)

const (
	// managerInterface is the global that makes virtual pointers.
	managerInterface = "zwlr_virtual_pointer_manager_v1"
	// buttonLeft is the left button of a mouse (BTN_LEFT of linux/input-event-codes.h).
	buttonLeft = 0x110
	// maxMessage is the largest message of the Wayland wire protocol.
	maxMessage = 4096
	// maxText is how much of a text of the compositor an error keeps.
	maxText = 200
	// settle is the time that the window is given to see the new pointer of its seat before the
	// pointer moves, and to handle a click before the next one.
	settle = 300 * time.Millisecond
	// between is the time between the two clicks of a double click.
	between = 100 * time.Millisecond
)

// The objects of the connection that have a fixed ID, and the opcodes that are used.
const (
	displayID  = 1
	registryID = 2

	displaySync        = 0
	displayGetRegistry = 1
	displayError       = 0
	registryBind       = 0
	registryGlobal     = 0
	managerCreate      = 0
	pointerMotionAbs   = 1
	pointerButton      = 2
	pointerFrame       = 4
)

// SocketPath is the path of the socket of the Wayland compositor that the environment names:
// WAYLAND_DISPLAY, in XDG_RUNTIME_DIR unless it is a path itself.
func SocketPath(env func(string) (string, bool)) (string, error) {
	display, _ := env("WAYLAND_DISPLAY")
	if display == "" {
		return "", errors.New(TagNoDisplay, "WAYLAND_DISPLAY is not set: there is no compositor to give a pointer to")
	}
	if filepath.IsAbs(display) {
		return display, nil
	}
	runtime, _ := env("XDG_RUNTIME_DIR")
	if runtime == "" {
		return "", errors.New(TagNoRuntimeDir, "XDG_RUNTIME_DIR is not set: the socket of the compositor cannot be found", "display", display)
	}
	return filepath.Join(runtime, display), nil
}

// Pointer is a virtual pointer of a compositor. It is not safe for concurrent use.
type Pointer struct {
	conn net.Conn
	// width and height are the size of the output, in pixels: the places are places of it.
	width, height uint32
	// pointer is the ID of the virtual pointer; next is the next free ID.
	pointer, next uint32
	// sleep waits: time.Sleep, or the one of a test.
	sleep func(time.Duration)
}

// Open connects to the compositor at the socket and gives its seat a virtual pointer over an
// output of the size given. ctx bounds the whole use of the pointer: when it ends, the calls
// fail. Close removes the pointer.
func Open(ctx context.Context, socket string, width, height int) (*Pointer, error) {
	return open(ctx, socket, width, height, time.Sleep)
}

// open is Open with the function that waits.
func open(ctx context.Context, socket string, width, height int, sleep func(time.Duration)) (*Pointer, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, errors.NewErr(TagConnectFailed, err).SetMetadata("socket", socket)
	}
	if deadline, ok := ctx.Deadline(); ok {
		// A deadline in the past only makes the next call fail, which reports it.
		_ = conn.SetDeadline(deadline)
	}
	p := &Pointer{conn: conn, width: uint32(width), height: uint32(height), next: registryID + 1, sleep: sleep}
	if err := p.create(); err != nil {
		// The error of the setup is the one to report.
		_ = conn.Close()
		return nil, err
	}
	// The window sees that its seat has a pointer now, and takes it.
	p.sleep(settle)
	return p, nil
}

// create finds the manager of virtual pointers and makes one.
func (p *Pointer) create() error {
	if err := p.send(displayID, displayGetRegistry, u32(registryID)); err != nil {
		return err
	}
	var name, version uint32
	err := p.roundtrip(func(object, opcode uint32, body []byte) {
		if object != registryID || opcode != registryGlobal {
			return
		}
		// global(name uint, interface string, version uint)
		if n, iface, rest, ok := globalOf(body); ok && iface == managerInterface && len(rest) >= 4 {
			name, version = n, binary.LittleEndian.Uint32(rest)
		}
	})
	if err != nil {
		return err
	}
	if version == 0 {
		return errors.New(TagUnsupported, "the compositor has no virtual pointers ("+managerInterface+")")
	}
	manager := p.newID()
	// bind(name uint, interface string, version uint, id new_id)
	if err := p.send(registryID, registryBind, u32(name), str(managerInterface), u32(1), u32(manager)); err != nil {
		return err
	}
	p.pointer = p.newID()
	// create_virtual_pointer(seat object, id new_id): no seat is the default one.
	if err := p.send(manager, managerCreate, u32(0), u32(p.pointer)); err != nil {
		return err
	}
	return p.roundtrip(nil)
}

// Click moves the pointer to a place of the output and clicks the left button there.
func (p *Pointer) Click(x, y int) error {
	if err := p.press(x, y); err != nil {
		return err
	}
	p.sleep(settle)
	return nil
}

// DoubleClick moves the pointer to a place of the output and clicks the left button twice.
func (p *Pointer) DoubleClick(x, y int) error {
	if err := p.press(x, y); err != nil {
		return err
	}
	p.sleep(between)
	return p.Click(x, y)
}

// press moves the pointer and presses and releases the left button.
func (p *Pointer) press(x, y int) error {
	now := u32(uint32(time.Now().UnixMilli()))
	requests := []struct {
		opcode uint32
		args   [][]byte
	}{
		// motion_absolute(time, x, y, x_extent, y_extent): the place, of the size of the output.
		{pointerMotionAbs, [][]byte{now, u32(uint32(x)), u32(uint32(y)), u32(p.width), u32(p.height)}},
		{pointerFrame, nil},
		// button(time, button, state): 1 is pressed, 0 released.
		{pointerButton, [][]byte{now, u32(buttonLeft), u32(1)}},
		{pointerFrame, nil},
		{pointerButton, [][]byte{now, u32(buttonLeft), u32(0)}},
		{pointerFrame, nil},
	}
	for _, r := range requests {
		if err := p.send(p.pointer, r.opcode, r.args...); err != nil {
			return err
		}
	}
	// The compositor has handled the click when it answers.
	return p.roundtrip(nil)
}

// Close removes the pointer from the compositor.
func (p *Pointer) Close() error {
	if err := p.conn.Close(); err != nil {
		return errors.NewErr(TagCloseFailed, err)
	}
	return nil
}

// newID takes the next free ID of the connection.
func (p *Pointer) newID() uint32 {
	id := p.next
	p.next++
	return id
}

// u32 is an unsigned integer, or an object or a new ID, on the wire.
func u32(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }

// str is a string on the wire: its length with the final zero, and the bytes padded to four.
func str(s string) []byte {
	out := u32(uint32(len(s) + 1))
	out = append(out, s...)
	out = append(out, 0)
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	return out
}

// send sends one request to an object.
func (p *Pointer) send(object, opcode uint32, args ...[]byte) error {
	size := 8
	for _, a := range args {
		size += len(a)
	}
	msg := make([]byte, 0, size)
	msg = binary.LittleEndian.AppendUint32(msg, object)
	msg = binary.LittleEndian.AppendUint32(msg, uint32(size)<<16|opcode)
	for _, a := range args {
		msg = append(msg, a...)
	}
	if _, err := p.conn.Write(msg); err != nil {
		return errors.NewErr(TagWriteFailed, err).SetMetadata("object", object, "opcode", opcode)
	}
	return nil
}

// roundtrip asks the compositor to answer when it has handled everything so far, and reads its
// events until that answer; each is given to on, when there is one. A protocol error of the
// compositor is returned.
func (p *Pointer) roundtrip(on func(object, opcode uint32, body []byte)) error {
	callback := p.newID()
	if err := p.send(displayID, displaySync, u32(callback)); err != nil {
		return err
	}
	header := make([]byte, 8)
	for {
		if _, err := io.ReadFull(p.conn, header); err != nil {
			return errors.NewErr(TagReadFailed, err)
		}
		object := binary.LittleEndian.Uint32(header)
		word := binary.LittleEndian.Uint32(header[4:])
		size, opcode := int(word>>16), word&0xFFFF
		if size < 8 || size > maxMessage || size%4 != 0 {
			return errors.New(TagMessageInvalid, "the compositor sent a message of a size that the protocol does not have", "size", size)
		}
		body := make([]byte, size-8)
		if _, err := io.ReadFull(p.conn, body); err != nil {
			return errors.NewErr(TagCutShort, err).SetMetadata("size", size)
		}
		switch {
		case object == displayID && opcode == displayError:
			// error(object_id object, code uint, message string)
			var code uint32
			text := ""
			if len(body) >= 8 {
				code = binary.LittleEndian.Uint32(body[4:])
				text, _, _ = stringOf(body[8:])
			}
			return errors.New(TagRefused, "the compositor refused a request", "code", code, "message", bounded(text))
		case object == callback:
			return nil
		case on != nil:
			on(object, opcode, body)
		}
	}
}

// globalOf reads the name and the interface of a global, and what follows them.
func globalOf(body []byte) (name uint32, iface string, rest []byte, ok bool) {
	if len(body) < 4 {
		return 0, "", nil, false
	}
	iface, rest, ok = stringOf(body[4:])
	return binary.LittleEndian.Uint32(body), iface, rest, ok
}

// stringOf reads a string of the wire and returns what follows it.
func stringOf(b []byte) (s string, rest []byte, ok bool) {
	if len(b) < 4 {
		return "", nil, false
	}
	n := int(binary.LittleEndian.Uint32(b))
	padded := (n + 3) &^ 3
	if n < 1 || padded > len(b)-4 {
		return "", nil, false
	}
	return string(b[4 : 4+n-1]), b[4+padded:], true
}

// bounded keeps the printable ASCII of a text of the compositor, and not more than maxText of
// it: it goes into an error.
func bounded(s string) string {
	out := make([]byte, 0, min(len(s), maxText))
	for i := 0; i < len(s) && len(out) < maxText; i++ {
		if c := s[i]; c >= 0x20 && c < 0x7F {
			out = append(out, c)
		}
	}
	return string(out)
}
