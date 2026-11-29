// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package wlpointer

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
)

// compositor is a compositor of the test: it listens on a socket in a folder of the test and
// answers the requests of one client as a Wayland compositor does, as far as a virtual pointer
// needs it. It starts no program.
type compositor struct {
	socket string
	// The ways in which it is broken: it has no virtual pointers, it refuses the pointer, it
	// answers with something that is no message, it hangs up after the registry is asked for.
	// or it hangs up in the middle of a message.
	withoutManager, refuses, garbage, hangsUp, cutsShort bool

	mu sync.Mutex
	// requests are the requests so far, but the sync ones: "object.opcode(arguments)".
	requests []string
	// conn is the connection of the client, once it came.
	conn net.Conn
	done chan struct{}
}

// request is one request, as the test compares it.
func request(object, opcode uint32, body []byte) string {
	words := make([]string, 0, len(body)/4)
	for i := 0; i+4 <= len(body); i += 4 {
		words = append(words, itoa(binary.LittleEndian.Uint32(body[i:])))
	}
	return itoa(object) + "." + itoa(opcode) + "(" + strings.Join(words, ",") + ")"
}

// itoa writes a number in decimal.
func itoa(v uint32) string {
	if v == 0 {
		return "0"
	}
	var b []byte
	for ; v > 0; v /= 10 {
		b = append([]byte{byte('0' + v%10)}, b...)
	}
	return string(b)
}

// start listens, and serves the first client until it hangs up.
func start(t *testing.T, c *compositor) *compositor {
	t.Helper()
	c.socket = filepath.Join(t.TempDir(), "wayland-test")
	c.done = make(chan struct{})
	l, err := net.Listen("unix", c.socket)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(c.done)
		conn, err := l.Accept()
		if err != nil {
			return
		}
		c.mu.Lock()
		c.conn = conn
		c.mu.Unlock()
		c.serve(conn)
		// The client hung up, or the compositor did.
		_ = conn.Close()
	}()
	t.Cleanup(func() {
		// A test that failed leaves a listener without a client, or a client that did not hang
		// up: both end here, and the compositor with them.
		_ = l.Close()
		c.mu.Lock()
		conn := c.conn
		c.mu.Unlock()
		if conn != nil {
			_ = conn.Close()
		}
		<-c.done
	})
	return c
}

// event is an event of an object on the wire.
func event(object, opcode uint32, args ...[]byte) []byte {
	size := 8
	for _, a := range args {
		size += len(a)
	}
	msg := append(u32(object), u32(uint32(size)<<16|opcode)...)
	for _, a := range args {
		msg = append(msg, a...)
	}
	return msg
}

// serve answers the requests of a client.
func (c *compositor) serve(conn net.Conn) {
	header := make([]byte, 8)
	for {
		if _, err := io.ReadFull(conn, header); err != nil {
			return
		}
		object := binary.LittleEndian.Uint32(header)
		word := binary.LittleEndian.Uint32(header[4:])
		body := make([]byte, int(word>>16)-8)
		if _, err := io.ReadFull(conn, body); err != nil {
			return
		}
		opcode := word & 0xFFFF
		var out []byte
		switch {
		case object == displayID && opcode == displayGetRegistry:
			if c.hangsUp {
				return
			}
			if c.cutsShort {
				// The header of a message of sixteen bytes, and four of its eight other bytes.
				_, _ = conn.Write(append(u32(registryID), append(u32(16<<16), 1, 2, 3, 4)...))
				return
			}
			if c.garbage {
				// A message of four bytes: smaller than its own header.
				out = append(u32(registryID), u32(4<<16)...)
				break
			}
			out = event(registryID, registryGlobal, u32(1), str("wl_seat"), u32(9))
			if !c.withoutManager {
				out = append(out, event(registryID, registryGlobal, u32(7), str(managerInterface), u32(2))...)
			}
			// A global that is cut short is passed over.
			out = append(out, event(registryID, registryGlobal, u32(8))...)
		case object == displayID && opcode == displaySync:
			// done(callback_data uint), and an event of another object before it, which is ignored.
			out = append(event(displayID, 1, body), event(binary.LittleEndian.Uint32(body), 0, u32(0))...)
		default:
			c.mu.Lock()
			c.requests = append(c.requests, request(object, opcode, body))
			c.mu.Unlock()
			if c.refuses && opcode == managerCreate && object != registryID {
				// error(object_id, code, message), with what an error must not keep whole.
				out = event(displayID, displayError, u32(object), u32(3), str("no \x1b[31mpointer\x00 for you "+strings.Repeat("x", 500)))
			}
		}
		if _, err := conn.Write(out); err != nil {
			return
		}
	}
}

// sent are the requests that the compositor got so far.
func (c *compositor) sent() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.requests...)
}

// wantRoute checks the route of an error.
func wantRoute(t *testing.T, err error, route string) {
	t.Helper()
	appErr, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T: %v", err, err)
	}
	if !appErr.HasRoute(route) {
		t.Errorf("the route is %s, want %s in it", appErr.Route(), route)
	}
}

// words are the words of a string of the wire, as request writes them.
func words(b []byte) string {
	return strings.TrimSuffix(strings.TrimPrefix(request(0, 0, b), "0.0("), ")")
}

func TestThePointerMovesAndClicks(t *testing.T) {
	c := start(t, &compositor{})
	var slept []time.Duration
	p, err := open(context.Background(), c.socket, 1000, 700, func(d time.Duration) { slept = append(slept, d) })
	if err != nil {
		t.Fatal(err)
	}
	// The registry is the object 2 and the answer to its listing the object 3: the manager is
	// the object 4, bound to the global 7 at version 1, and the pointer is 5, on the default seat.
	want := []string{
		"2.0(7," + words(str(managerInterface)) + ",1,4)",
		"4.0(0,5)",
	}
	if got := c.sent(); !reflect.DeepEqual(got, want) {
		t.Fatalf("opening sent %q, want %q", got, want)
	}
	if !reflect.DeepEqual(slept, []time.Duration{settle}) {
		t.Errorf("opening waited %v, want the time for the window to take the pointer", slept)
	}

	tests := []struct {
		name string
		do   func() error
		// clicks is how many times the button goes down and up.
		clicks    int
		wantSlept []time.Duration
	}{
		{"a click", func() error { return p.Click(300, 90) }, 1, []time.Duration{settle}},
		{"a double click", func() error { return p.DoubleClick(300, 90) }, 2, []time.Duration{between, settle}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := len(c.sent())
			slept = nil
			if err := tt.do(); err != nil {
				t.Fatal(err)
			}
			got := c.sent()[before:]
			if len(got) != 6*tt.clicks {
				t.Fatalf("%d requests, want %d: %q", len(got), 6*tt.clicks, got)
			}
			for i := 0; i < len(got); i += 6 {
				// The time of the events is the first word of a motion and of a button.
				stamp := strings.SplitN(strings.TrimPrefix(got[i], "5.1("), ",", 2)[0]
				want := []string{
					"5.1(" + stamp + ",300,90,1000,700)", "5.4()",
					"5.2(" + stamp + ",272,1)", "5.4()",
					"5.2(" + stamp + ",272,0)", "5.4()",
				}
				if !reflect.DeepEqual(got[i:i+6], want) {
					t.Errorf("the click sent %q, want %q", got[i:i+6], want)
				}
			}
			if !reflect.DeepEqual(slept, tt.wantSlept) {
				t.Errorf("it waited %v, want %v", slept, tt.wantSlept)
			}
		})
	}

	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	// A pointer that was removed clicks nothing.
	wantRoute(t, p.Click(1, 1), "Pointer.Click->Pointer.press->Pointer.send.PointerWriteFailed")
	wantRoute(t, p.DoubleClick(1, 1), "Pointer.DoubleClick->Pointer.press->Pointer.send.PointerWriteFailed")
	wantRoute(t, p.Close(), "Pointer.Close.PointerCloseFailed")
}

func TestOpenFails(t *testing.T) {
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name       string
		ctx        context.Context
		compositor *compositor
		wantRoute  string
	}{
		{"no compositor at the socket", context.Background(), nil, "Open->open.PointerConnectFailed"},
		{"a context that has ended", gone, &compositor{}, "Open->open.PointerConnectFailed"},
		{"a compositor without virtual pointers", context.Background(), &compositor{withoutManager: true}, "Open->open->Pointer.create.PointerUnsupported"},
		{"a compositor that refuses the pointer", context.Background(), &compositor{refuses: true}, "Open->open->Pointer.create->Pointer.roundtrip.PointerRefused"},
		{"an answer that is no message", context.Background(), &compositor{garbage: true}, "Open->open->Pointer.create->Pointer.roundtrip.PointerMessageInvalid"},
		{"a compositor that hangs up", context.Background(), &compositor{hangsUp: true}, "Open->open->Pointer.create->Pointer.roundtrip.PointerReadFailed"},
		{"a compositor that hangs up in the middle of a message", context.Background(), &compositor{cutsShort: true}, "Open->open->Pointer.create->Pointer.roundtrip.PointerMessageCutShort"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			socket := filepath.Join(t.TempDir(), "nothing")
			if tt.compositor != nil {
				socket = start(t, tt.compositor).socket
			}
			p, err := Open(tt.ctx, socket, 1000, 700)
			if err == nil {
				// The pointer of a test that did not fail as it should.
				_ = p.Close()
			}
			wantRoute(t, err, tt.wantRoute)
			appErr, _ := errors.FromError(err)
			if appErr.Tag != TagRefused {
				return
			}
			// What the compositor said is in the error without its control characters, and bounded.
			message, _ := appErr.Metadata["message"].(string)
			if !strings.HasPrefix(message, "no [31mpointer for you xxx") || len(message) != maxText {
				t.Errorf("the message of the compositor is kept as %q (%d bytes)", message, len(message))
			}
			if appErr.Metadata["code"] != uint32(3) {
				t.Errorf("the code is %v", appErr.Metadata["code"])
			}
		})
	}
}

func TestADeadlineEndsTheWait(t *testing.T) {
	// A compositor that never answers: the deadline of the context ends the read.
	l, err := net.Listen("unix", filepath.Join(t.TempDir(), "silent"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		// The test is over either way.
		_ = l.Close()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err = Open(ctx, l.Addr().String(), 10, 10)
	wantRoute(t, err, "Open->open->Pointer.create->Pointer.roundtrip.PointerReadFailed")
	if took := time.Since(started); took > 5*time.Second {
		t.Errorf("the wait took %v", took)
	}
}

func TestSocketPath(t *testing.T) {
	tests := []struct {
		name      string
		env       map[string]string
		want      string
		wantRoute string
	}{
		{"a name in the runtime folder", map[string]string{"WAYLAND_DISPLAY": "wayland-1", "XDG_RUNTIME_DIR": "/run/user/1000"}, "/run/user/1000/wayland-1", ""},
		{"a path", map[string]string{"WAYLAND_DISPLAY": "/tmp/x/wayland-1", "XDG_RUNTIME_DIR": "/run/user/1000"}, "/tmp/x/wayland-1", ""},
		{"a path, without a runtime folder", map[string]string{"WAYLAND_DISPLAY": "/tmp/x/wayland-1"}, "/tmp/x/wayland-1", ""},
		{"no display", map[string]string{"XDG_RUNTIME_DIR": "/run/user/1000"}, "", "SocketPath.PointerNoDisplay"},
		{"an empty display", map[string]string{"WAYLAND_DISPLAY": ""}, "", "SocketPath.PointerNoDisplay"},
		{"a name without a runtime folder", map[string]string{"WAYLAND_DISPLAY": "wayland-1"}, "", "SocketPath.PointerNoRuntimeDir"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SocketPath(func(name string) (string, bool) {
				v, ok := tt.env[name]
				return v, ok
			})
			if tt.wantRoute != "" {
				wantRoute(t, err, tt.wantRoute)
				return
			}
			if err != nil || got != tt.want {
				t.Errorf("SocketPath = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestStringsOfTheWire(t *testing.T) {
	tests := []struct {
		name     string
		in       []byte
		want     string
		wantRest int
		wantOK   bool
	}{
		{"a string and what follows", append(str("wl_seat"), 1, 2, 3, 4), "wl_seat", 4, true},
		{"a string of four bytes with its zero", str("abc"), "abc", 0, true},
		{"the empty string", str(""), "", 0, true},
		{"too short for a length", []byte{1, 0}, "", 0, false},
		{"a length of zero", u32(0), "", 0, false},
		{"a length past the end", append(u32(40), 'a', 0, 0, 0), "", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, rest, ok := stringOf(tt.in)
			if got != tt.want || len(rest) != tt.wantRest || ok != tt.wantOK {
				t.Errorf("stringOf = %q, %d bytes left, %v; want %q, %d, %v", got, len(rest), ok, tt.want, tt.wantRest, tt.wantOK)
			}
		})
	}
}
