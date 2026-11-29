// SPDX-License-Identifier: GPL-2.0-only

// Package socks is tube-socks, the SOCKS5 proxy of a run on macOS (docs/SPEC.md §19.9, D39):
// a server of CONNECT only on 127.0.0.1, its resolver, which looks names up in /etc/hosts and
// then at the run's DNS servers itself, the messages that Tube and tube-socks say to each
// other over their socket pair, and the user.js of Tube's Firefox and Thunderbird.
//
// It is plain Go with no OS tag, so that it is tested on any system. tube-socks is a process of
// the run's group: its queries and its connections go through the tunnel because of that, not
// because of anything here.
package socks

// The Tags of this package's errors.
const (
	// TagNameInvalid: a name that cannot be looked up (empty, too long, a bad character).
	TagNameInvalid = "SocksNameInvalid"
	// TagNameNotFound: no DNS server knows the name, nor /etc/hosts.
	TagNameNotFound = "SocksNameNotFound"
	// TagNoDNSServer: the run has no DNS server, and the name is not in /etc/hosts.
	TagNoDNSServer = "SocksNoDNSServer"
	// TagDNSUDPFailed: a query over UDP got no answer (no reply in time, a refusal).
	TagDNSUDPFailed = "SocksDNSUDPFailed"
	// TagDNSTCPFailed: a query over TCP, after a truncated answer, got no answer.
	TagDNSTCPFailed = "SocksDNSTCPFailed"
	// TagDNSAnswerInvalid: an answer that is not the answer to the query.
	TagDNSAnswerInvalid = "SocksDNSAnswerInvalid"
	// TagDNSServerFailed: a DNS server answered with an error other than "no such name".
	TagDNSServerFailed = "SocksDNSServerFailed"
	// TagAcceptFailed: the proxy's listener failed.
	TagAcceptFailed = "SocksAcceptFailed"
	// TagListenFailed: tube-socks could not listen on 127.0.0.1.
	TagListenFailed = "SocksListenFailed"
	// TagControlWriteFailed: a message could not be written on the socket pair.
	TagControlWriteFailed = "SocksControlWriteFailed"
	// TagControlReadFailed: the socket pair could not be read (io.EOF when the other side
	// closed it).
	TagControlReadFailed = "SocksControlReadFailed"
	// TagControlInvalid: a message on the socket pair that is not one of this package's.
	TagControlInvalid = "SocksControlInvalid"
)
