// SPDX-License-Identifier: GPL-2.0-only

package socks

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"os"
	"sync"

	"github.com/rm4n0s/errors"
)

// The messages on the socket pair between Tube and tube-socks (docs/SPEC.md §19.9): one JSON
// object on each line.
const (
	// TypePort is tube-socks' first message: it listens, on Port of 127.0.0.1.
	TypePort = "port"
	// TypeFailed is tube-socks' first message when it cannot listen: Text says why.
	TypeFailed = "failed"
	// TypeNetwork gives tube-socks the run's DNS servers, search domains and whether it has
	// IPv6; Tube sends it before TypeAccept, and again after a reconnect or a switch.
	TypeNetwork = "network"
	// TypeAccept lets tube-socks take connections: Tube sends it once the rules of pf let the
	// run's group reach the port.
	TypeAccept = "accept"
)

// MaxMessage is the longest line on the socket pair, in bytes.
const MaxMessage = 64 << 10

// ControlFD is tube-socks' descriptor of the socket pair.
const ControlFD = 4

// exitFailed is tube-socks' exit status when it failed: Tube's own (docs/SPEC.md §10).
const exitFailed = 125

// Argv0 is tube-socks' argv[0]: the name by which tube knows that it is tube-socks.
const Argv0 = "tube-socks"

// Message is one line on the socket pair.
type Message struct {
	Type   string           `json:"type"`
	Port   uint16           `json:"port,omitempty"`
	Text   string           `json:"text,omitempty"`
	DNS    []netip.AddrPort `json:"dns,omitempty"`
	Search []string         `json:"search,omitempty"`
	IPv6   bool             `json:"ipv6,omitempty"`
}

// WriteMessage writes one message as a line.
func WriteMessage(w io.Writer, m Message) error {
	// A Message of these fields always encodes.
	b, _ := json.Marshal(m)
	if _, err := w.Write(append(b, '\n')); err != nil {
		return errors.NewErr(TagControlWriteFailed, err).SetMetadata("type", m.Type)
	}
	return nil
}

// ReadMessage reads one line as a message of a known type. When the other side closed the
// socket pair, the error is TagControlReadFailed with io.EOF.
func ReadMessage(r *bufio.Reader) (Message, error) {
	line, err := readLine(r)
	if err != nil {
		return Message{}, errors.NewErr(TagControlReadFailed, err)
	}
	var m Message
	if json.Unmarshal(line, &m) != nil || !knownType(m.Type) {
		return Message{}, errors.New(TagControlInvalid, "a message on tube-socks' socket pair is not one of Tube's", "size", len(line))
	}
	return m, nil
}

// readLine reads a line of at most MaxMessage bytes, without its newline.
func readLine(r *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		chunk, isPrefix, err := r.ReadLine()
		if err != nil {
			return nil, err
		}
		line = append(line, chunk...)
		if len(line) > MaxMessage {
			return nil, bufio.ErrTooLong
		}
		if !isPrefix {
			return line, nil
		}
	}
}

// knownType says whether t is the type of a message.
func knownType(t string) bool {
	switch t {
	case TypePort, TypeFailed, TypeNetwork, TypeAccept:
		return true
	}
	return false
}

// ConfigOf is the resolver's Config of a network message.
func ConfigOf(m Message) Config {
	return Config{Servers: m.DNS, Search: m.Search, IPv6: m.IPv6}
}

// Serve is tube-socks with its socket pair: it listens on 127.0.0.1 on a port that the system
// chooses and says it, takes the network messages, and takes connections after Tube's accept.
// It returns nil when Tube closes the socket pair (the run is over) or ctx ends.
func Serve(ctx context.Context, ctl io.ReadWriter, srv *Server) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = WriteMessage(ctl, Message{Type: TypeFailed, Text: err.Error()}) // the error says it
		return errors.NewErr(TagListenFailed, err)
	}
	var closeOnce sync.Once
	closeLn := func() { closeOnce.Do(func() { _ = ln.Close() }) }
	defer closeLn()
	// A listener of tcp on 127.0.0.1 has a *net.TCPAddr.
	port := ln.Addr().(*net.TCPAddr).Port
	if err := WriteMessage(ctl, Message{Type: TypePort, Port: uint16(port)}); err != nil {
		return err
	}
	accept := make(chan struct{})
	c := &controller{r: bufio.NewReader(ctl), resolver: srv.resolver, accept: accept}
	readControl := errors.Async(c.read)
	ended := make(chan error, 1)
	go func() { ended <- readControl() }()
	select {
	case <-accept:
	case err := <-ended:
		return err
	case <-ctx.Done():
		return nil
	}
	serve := errors.Async(listening{srv: srv, ln: ln}.serve)
	served := make(chan error, 1)
	go func() { served <- serve() }()
	select {
	case err = <-ended:
	case err = <-served:
	case <-ctx.Done():
	}
	closeLn()
	return err
}

// listening is a server and its listener, whose serving goes to a goroutine.
type listening struct {
	srv *Server
	ln  net.Listener
}

func (l listening) serve() error { return l.srv.Serve(l.ln) }

// controller reads Tube's messages: a network message gives the resolver its Config, the first
// accept closes accept.
type controller struct {
	r          *bufio.Reader
	resolver   *Resolver
	accept     chan struct{}
	acceptOnce sync.Once
}

// read reads Tube's messages until the socket pair closes.
func (c *controller) read() error {
	for {
		m, err := ReadMessage(c.r)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch m.Type {
		case TypeNetwork:
			c.resolver.Set(ConfigOf(m))
		case TypeAccept:
			c.acceptOnce.Do(func() { close(c.accept) })
		}
	}
}

// Main is tube-socks: Serve on the socket pair of ControlFD, with the machine's hosts file. Its
// standard streams lead nowhere (Tube gives it /dev/null), so it says nothing; the exit status
// is 0 when Tube ended it, 125 when it failed.
func Main() int {
	ctl := os.NewFile(ControlFD, "tube-socks-control")
	if err := Serve(context.Background(), ctl, NewServer(&Resolver{Hosts: DefaultHosts})); err != nil {
		return exitFailed
	}
	return 0
}
