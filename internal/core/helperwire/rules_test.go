// SPDX-License-Identifier: GPL-2.0-only

package helperwire

import (
	"flag"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/tube/internal/core/errtest"
)

// updateGoldens rewrites the golden files instead of comparing them.
var updateGoldens = flag.Bool("update-goldens", false, "rewrite the golden files")

// golden compares got with the golden file of the name, or rewrites it with -update-goldens.
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "goldens", name+".txt")
	if *updateGoldens {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the golden file %s: %v (run with -update-goldens)", path, err)
	}
	if got != string(want) {
		t.Errorf("the rules differ from %s:\n--- got\n%s--- want\n%s", path, got, want)
	}
}

func TestGoldenRules(t *testing.T) {
	p := netip.MustParsePrefix
	slot := Slot{N: 2, GID: 471}
	v4 := Network{Addrs: []netip.Prefix{p("10.8.0.2/24")}, MTU: 1500}
	both := Network{Addrs: []netip.Prefix{p("10.8.0.2/24"), p("fd00:8::2/64")}, MTU: 1500}
	v6 := Network{Addrs: []netip.Prefix{p("fd00:8::2/64")}, MTU: 1500}
	tests := []struct {
		name   string
		n      Network
		device string
		port   uint16
	}{
		{"rules-ipv4-before-socks", v4, "utun5", 0},
		{"rules-ipv4", v4, "utun5", 50123},
		{"rules-ipv4-ipv6", both, "utun12", 61000},
		{"rules-ipv6", v6, "utun0", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Rules(slot, tt.n, tt.device, tt.port)
			if err != nil {
				t.Fatal(err)
			}
			golden(t, tt.name, got)
		})
	}
	t.Run("rules-over", func(t *testing.T) {
		got, err := RulesOver(slot)
		if err != nil {
			t.Fatal(err)
		}
		golden(t, "rules-over", got)
	})
}

func TestRulesRefuse(t *testing.T) {
	p := netip.MustParsePrefix
	good := Network{Addrs: []netip.Prefix{p("10.8.0.2/24")}, MTU: 1500}
	tests := []struct {
		name   string
		slot   Slot
		n      Network
		device string
		route  string
	}{
		{"slot 0", Slot{N: 0, GID: 470}, good, "utun3", "Rules->checkSlot.HelperRulesBadSlot"},
		{"slot 9", Slot{N: Slots + 1, GID: 470}, good, "utun3", "Rules->checkSlot.HelperRulesBadSlot"},
		{"root's group", Slot{N: 1}, good, "utun3", "Rules->checkSlot.HelperRulesBadGroup"},
		{"no address", Slot{N: 1, GID: 470}, Network{MTU: 1500}, "utun3", "Rules->CheckNetwork.HelperNetworkNoAddress"},
		{"another device", Slot{N: 1, GID: 470}, good, "en0", "Rules->checkDevice.HelperRulesBadDevice"},
		{"no number", Slot{N: 1, GID: 470}, good, "utun", "Rules->checkDevice.HelperRulesBadDevice"},
		{"a leading zero", Slot{N: 1, GID: 470}, good, "utun03", "Rules->checkDevice.HelperRulesBadDevice"},
		{"too long", Slot{N: 1, GID: 470}, good, "utun12345", "Rules->checkDevice.HelperRulesBadDevice"},
		{"over 16 bits", Slot{N: 1, GID: 470}, good, "utun9999x", "Rules->checkDevice.HelperRulesBadDevice"},
		{"a rule in the name", Slot{N: 1, GID: 470}, good, "utun1 all\npass", "Rules->checkDevice.HelperRulesBadDevice"},
		{"a sign", Slot{N: 1, GID: 470}, good, "utun+1", "Rules->checkDevice.HelperRulesBadDevice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Rules(tt.slot, tt.n, tt.device, 0)
			if got != "" {
				t.Errorf("rules were made:\n%s", got)
			}
			errtest.Route(t, err, tt.route)
		})
	}
	t.Run("over: root's group", func(t *testing.T) {
		got, err := RulesOver(Slot{N: 1})
		if got != "" {
			t.Errorf("rules were made:\n%s", got)
		}
		errtest.Route(t, err, "RulesOver->checkSlot.HelperRulesBadGroup")
	})
}
