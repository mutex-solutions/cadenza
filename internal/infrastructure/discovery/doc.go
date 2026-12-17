// Package discovery advertises a Cadenza server on the local network so the
// apps can find it without typing an address. It defines the UDP IPv4
// multicast message format (protocol.go) and an announcer that answers
// probes and announces the server on every local network interface.
package discovery
