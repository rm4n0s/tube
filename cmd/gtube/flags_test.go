// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package main

import (
	"reflect"
	"testing"

	"github.com/rm4n0s/tube/internal/core/errtest"
)

func TestParseFlags(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		want  flags
		route string
	}{
		{"no arguments", nil, flags{}, ""},
		{"an application", []string{"firefox"}, flags{target: []string{"firefox"}}, ""},
		{"the options of the application are its own", []string{"ping", "-c", "3", "host"}, flags{target: []string{"ping", "-c", "3", "host"}}, ""},
		{"--", []string{"--", "ping", "--version"}, flags{target: []string{"ping", "--version"}}, ""},
		{"an application that begins with a hyphen", []string{"--", "-odd"}, flags{target: []string{"-odd"}}, ""},
		{"--version", []string{"--version"}, flags{version: true}, ""},
		{"-version", []string{"-version"}, flags{version: true}, ""},
		{"-h", []string{"-h"}, flags{help: true}, ""},
		{"--help", []string{"--help"}, flags{help: true}, ""},
		{"an option that is not known", []string{"--nosuch"}, flags{}, "parseFlags.GtubeUsage"},
		{"--profile is tube's, not gtube's", []string{"--profile", "work", "ping"}, flags{}, "parseFlags.GtubeUsage"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseFlags(tt.args)
			if tt.route != "" {
				errtest.Route(t, err, tt.route)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got.target) == 0 {
				got.target = nil
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseFlags(%q) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}
}
