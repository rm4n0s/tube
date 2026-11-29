// SPDX-License-Identifier: GPL-2.0-only

// Command probe is the application of the Flatpak tests (package flatpaktest): a program
// without a C library, so that it runs in a Flatpak runtime that has no file at all.
//
//	probe report [<name>]   print, as JSON, resolv.conf, the network links, the arguments and,
//	                        with a name, the addresses that a lookup of it gives
//	probe wait <token>      print "ready" and sleep for a minute; the token only marks the
//	                        process, so that a test finds it
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"slices"
	"time"
)

// report is what "probe report" prints: flatpaktest.Report.
type report struct {
	Resolv      string   `json:"resolv"`
	ResolvError string   `json:"resolv_error"`
	Links       []string `json:"links"`
	Args        []string `json:"args"`
	Addrs       []string `json:"addrs"`
	LookupError string   `json:"lookup_error"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "probe: report [<name>] or wait <token>")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "wait":
		fmt.Println("ready")
		time.Sleep(time.Minute)
	case "report":
		r := report{Args: os.Args[2:]}
		data, err := os.ReadFile("/etc/resolv.conf")
		if err != nil {
			r.ResolvError = err.Error()
		}
		r.Resolv = string(data)
		links, err := net.Interfaces()
		if err != nil {
			fmt.Fprintln(os.Stderr, "probe:", err)
			os.Exit(1)
		}
		for _, l := range links {
			r.Links = append(r.Links, l.Name)
		}
		slices.Sort(r.Links)
		if len(os.Args) > 2 {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			r.Addrs, err = (&net.Resolver{PreferGo: true}).LookupHost(ctx, os.Args[2])
			if err != nil {
				r.LookupError = err.Error()
			}
			slices.Sort(r.Addrs)
		}
		if err := json.NewEncoder(os.Stdout).Encode(r); err != nil {
			fmt.Fprintln(os.Stderr, "probe:", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "probe: %q is not a role\n", os.Args[1])
		os.Exit(2)
	}
}
