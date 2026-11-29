// SPDX-License-Identifier: GPL-2.0-only

package helperwire

import (
	"strconv"
	"strings"

	"github.com/rm4n0s/errors"
)

// The Tags of the errors of the rules.
const (
	TagRulesBadSlot   = "HelperRulesBadSlot"
	TagRulesBadGroup  = "HelperRulesBadGroup"
	TagRulesBadDevice = "HelperRulesBadDevice"
)

// Slot is one of the helper's slots (§19.4): its number, 1 to Slots, and the id of its group.
type Slot struct {
	// N is the slot's number, 1 to Slots.
	N int
	// GID is the id of the slot's group; never 0, root's group.
	GID uint32
}

// checkSlot checks what of a slot goes into the rules: its number and its group, which is never
// root's group (wheel, 0).
func checkSlot(slot Slot) error {
	if slot.N < 1 || slot.N > Slots {
		return errors.New(TagRulesBadSlot, "the slot is not one of the helper's", "slot", slot.N)
	}
	if slot.GID == 0 {
		return errors.New(TagRulesBadGroup, "the slot's group is root's group", "slot", slot.N)
	}
	return nil
}

// checkDevice checks that a device's name is a utun's: utun and a number of at most 4 digits.
func checkDevice(device string) error {
	digits, ok := strings.CutPrefix(device, "utun")
	if ok && len(digits) >= 1 && len(digits) <= 4 {
		if _, err := strconv.ParseUint(digits, 10, 16); err == nil && (digits == "0" || digits[0] != '0') {
			return nil
		}
	}
	return errors.New(TagRulesBadDevice, "the device is not a utun device", "device", strconv.Quote(device))
}

// RulesOver is the filter of the slot's anchor while it is open and not configured yet, or
// when its run is over (§19.6): the group's TCP and UDP are dropped everywhere.
func RulesOver(slot Slot) (string, error) {
	if err := checkSlot(slot); err != nil {
		return "", err
	}
	return "block drop out quick proto { tcp udp } from any to any group " + gid(slot) + "\n", nil
}

// Rules is the filter of the slot's anchor for a run that is connected (§19.6, D41): the group's
// TCP and UDP go into the device and nowhere else, and on the loopback it reaches the port of
// tube-socks and nothing else, which nobody else reaches. While socksPort is 0 (tube-socks does
// not listen yet), the group has no loopback at all. The network must have passed
// CheckNetwork; it is checked again, with the slot and the device, so that nothing but checked
// values is ever written into the rules.
func Rules(slot Slot, n Network, device string, socksPort uint16) (string, error) {
	if err := checkSlot(slot); err != nil {
		return "", err
	}
	if err := CheckNetwork(n); err != nil {
		return "", err
	}
	if err := checkDevice(device); err != nil {
		return "", err
	}
	g := gid(slot)
	tcpudp := " proto { tcp udp } "
	var b strings.Builder
	line := func(parts ...string) {
		b.WriteString(strings.Join(parts, ""))
		b.WriteByte('\n')
	}
	line("pass out quick on ", device, " all")
	if socksPort != 0 {
		p := strconv.Itoa(int(socksPort))
		line("block drop out quick on lo0", tcpudp, "from any to 127.0.0.1 port ", p, " group != ", g)
		line("pass out quick on lo0", tcpudp, "from any to 127.0.0.1 port ", p, " group ", g, " no state")
		line("pass out quick on lo0", tcpudp, "from 127.0.0.1 port ", p, " to any group ", g, " no state")
	}
	line("block drop out quick on lo0", tcpudp, "from any to any group ", g)
	if a := n.Addr4(); a.IsValid() {
		line("pass out quick on ! ", device, " route-to (", device, " ", a.String(), ") inet", tcpudp, "from any to any group ", g, " keep state")
	}
	if a := n.Addr6(); a.IsValid() {
		line("pass out quick on ! ", device, " route-to (", device, " ", a.String(), ") inet6", tcpudp, "from any to any group ", g, " keep state")
	}
	line("block drop out quick", tcpudp, "from any to any group ", g)
	return b.String(), nil
}

// gid is the slot's group id as pf reads it.
func gid(slot Slot) string {
	return strconv.FormatUint(uint64(slot.GID), 10)
}
