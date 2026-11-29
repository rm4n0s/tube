// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package main

import (
	"flag"
	"io"

	"github.com/rm4n0s/errors"
)

// TagUsage is the Tag of a mistake in the arguments; it ends gtube with status 2.
const TagUsage = "GtubeUsage"

// flags are the options of the command line (docs/SPEC.md §20.1).
type flags struct {
	version bool
	help    bool
	// target is the application and its arguments; empty when gtube keeps the menu and the
	// profiles.
	target []string
}

// parseFlags reads the options. They end at the first argument that is not one, or at "--":
// everything after is the application and its arguments, untouched. An error never has the
// value of an argument in it.
func parseFlags(args []string) (flags, error) {
	var f flags
	fs := flag.NewFlagSet("gtube", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&f.version, "version", false, "")
	fs.BoolVar(&f.help, "help", false, "")
	fs.BoolVar(&f.help, "h", false, "")
	if err := fs.Parse(args); err != nil {
		return flags{}, errors.NewErr(TagUsage, err)
	}
	f.target = fs.Args()
	return f, nil
}
