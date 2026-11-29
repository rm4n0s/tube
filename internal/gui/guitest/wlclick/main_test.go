// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	nothing := filepath.Join(t.TempDir(), "no-compositor")
	tests := []struct {
		name       string
		args       []string
		env        map[string]string
		wantStatus int
		wantErr    string
	}{
		{"no arguments", nil, nil, 2, usage},
		{"an action that it does not have", []string{"1000x700", "drag", "1,2"}, nil, 2, usage},
		{"a size that is no size", []string{"1000", "click", "1,2"}, nil, 2, usage},
		{"a size of nothing", []string{"0x700", "click", "1,2"}, nil, 2, usage},
		{"a place that is no place", []string{"1000x700", "click", "1;2"}, nil, 2, usage},
		{"a place before the output", []string{"1000x700", "click", "-1,2"}, nil, 2, usage},
		{"too many arguments", []string{"1000x700", "click", "1,2", "3,4"}, nil, 2, usage},
		{"no compositor in the environment", []string{"1000x700", "click", "1,2"}, nil, 1, "wlclick: "},
		{"no compositor at the socket", []string{"1000x700", "double-click", "1,2"}, map[string]string{"WAYLAND_DISPLAY": nothing}, 1, "wlclick: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var errOut bytes.Buffer
			env := func(name string) (string, bool) {
				v, ok := tt.env[name]
				return v, ok
			}
			if got := run(context.Background(), tt.args, env, &errOut); got != tt.wantStatus {
				t.Errorf("status %d, want %d", got, tt.wantStatus)
			}
			if !strings.HasPrefix(errOut.String(), tt.wantErr) || strings.Count(errOut.String(), "\n") != 1 {
				t.Errorf("standard error is %q, want one line that starts with %q", errOut.String(), tt.wantErr)
			}
		})
	}
}

func TestPair(t *testing.T) {
	tests := []struct {
		text, sep string
		a, b      int
		ok        bool
	}{
		{"1000x700", "x", 1000, 700, true},
		{"300,90", ",", 300, 90, true},
		{"0,0", ",", 0, 0, true},
		{"300", ",", 0, 0, false},
		{"a,1", ",", 0, 1, false},
		{"1,-1", ",", 1, -1, false},
		{"", ",", 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			a, b, ok := pair(tt.text, tt.sep)
			if ok != tt.ok || (ok && (a != tt.a || b != tt.b)) {
				t.Errorf("pair(%q) = %d, %d, %v; want %d, %d, %v", tt.text, a, b, ok, tt.a, tt.b, tt.ok)
			}
		})
	}
}
