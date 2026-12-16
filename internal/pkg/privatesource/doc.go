// Package privatesource recognizes requests and addresses on this computer or
// a private network: loopback, RFC 1918, IPv6 ULA, link-local and Tailscale.
// Local mode uses Request to refuse public callers, and pairing uses it to
// record whether a pairing started on the local network.
package privatesource
