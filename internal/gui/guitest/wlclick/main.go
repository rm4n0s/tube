// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

// Command wlclick clicks in the headless compositor of a proof (scripts/gui-proof.sh): it gives
// the compositor that WAYLAND_DISPLAY names a virtual pointer and clicks with it.
//
//	wlclick <width>x<height> (click|double-click) <X>,<Y>
//
// The size is the size of the output; the place is a place of it. It is never run on the
// desktop of the user: scripts/gui-proof.sh runs it inside scripts/headless.sh.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rm4n0s/tube/internal/gui/guitest/wlpointer"
)

// usage is what a mistake in the arguments prints.
const usage = "usage: wlclick <width>x<height> (click|double-click) <X>,<Y>"

// limit is the longest that a click may take.
const limit = 10 * time.Second

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.LookupEnv, os.Stderr))
}

// pair reads two whole numbers that are not negative, with a separator between them.
func pair(text, sep string) (a, b int, ok bool) {
	first, second, found := strings.Cut(text, sep)
	if !found {
		return 0, 0, false
	}
	a, errA := strconv.Atoi(first)
	b, errB := strconv.Atoi(second)
	return a, b, errA == nil && errB == nil && a >= 0 && b >= 0
}

// run is the program with its arguments, environment and standard error given. It returns the
// exit status: 0, 2 for a mistake in the arguments, 1 when the click failed.
func run(ctx context.Context, args []string, env func(string) (string, bool), stderr io.Writer) int {
	say := func(text string) {
		// When standard error is closed there is nowhere to tell.
		_, _ = fmt.Fprintln(stderr, text)
	}
	if len(args) != 3 || (args[1] != "click" && args[1] != "double-click") {
		say(usage)
		return 2
	}
	width, height, okSize := pair(args[0], "x")
	x, y, okPlace := pair(args[2], ",")
	if !okSize || !okPlace || width == 0 || height == 0 {
		say(usage)
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if err := click(ctx, env, width, height, x, y, args[1] == "double-click"); err != nil {
		say("wlclick: " + err.Error())
		return 1
	}
	return 0
}

// click opens a pointer on the compositor of the environment, clicks, and removes the pointer.
func click(ctx context.Context, env func(string) (string, bool), width, height, x, y int, double bool) error {
	socket, err := wlpointer.SocketPath(env)
	if err != nil {
		return err
	}
	p, err := wlpointer.Open(ctx, socket, width, height)
	if err != nil {
		return err
	}
	if double {
		err = p.DoubleClick(x, y)
	} else {
		err = p.Click(x, y)
	}
	if closeErr := p.Close(); err == nil {
		err = closeErr
	}
	return err
}
