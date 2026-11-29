// SPDX-License-Identifier: GPL-2.0-only

package socks

import "strconv"

// UserJSName is the file of a Firefox or Thunderbird profile whose preferences are set at each
// start.
const UserJSName = "user.js"

// UserJS is the user.js of Tube's Firefox and Thunderbird on macOS (docs/SPEC.md §19.9): every
// connection through tube-socks on the port, the names looked up by it, and no lookup or
// connection of Firefox's own beside it. The names were checked in Firefox's source
// (modules/libpref/init/StaticPrefList.yaml and all.js) on 2026-11-29.
func UserJS(port uint16) string {
	return `// Written by Tube at each start (docs/SPEC.md §19.9); changes here are lost.
user_pref("network.proxy.type", 1);
user_pref("network.proxy.socks", "127.0.0.1");
user_pref("network.proxy.socks_port", ` + strconv.Itoa(int(port)) + `);
user_pref("network.proxy.socks_version", 5);
user_pref("network.proxy.socks5_remote_dns", true);
user_pref("network.proxy.socks_remote_dns", true);
user_pref("network.proxy.no_proxies_on", "");
user_pref("network.proxy.failover_direct", false);
user_pref("network.dns.disablePrefetch", true);
user_pref("network.trr.mode", 5);
user_pref("network.http.http3.enable", false);
user_pref("media.peerconnection.ice.proxy_only_if_behind_proxy", true);
`
}
