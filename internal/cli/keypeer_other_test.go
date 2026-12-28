//go:build !darwin

package cli

import "net"

// peerFacts is for a Mac, where a failure has to say all it can.
func peerFacts(net.Conn, int) string { return "" }
