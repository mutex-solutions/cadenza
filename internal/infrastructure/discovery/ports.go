package discovery

import "net/netip"

// Packet is one received datagram and its sender.
type Packet struct {
	Data []byte         // the raw datagram
	From netip.AddrPort // the sender's address and port
}

// Transport is the packet network an Announcer runs on. The UDP multicast
// implementation lives in the transport subpackage; tests inject a fake.
type Transport interface {
	// Interfaces lists the local IPv4 interfaces joined for multicast.
	Interfaces() []netip.Prefix
	// SendMulticast sends data to the discovery group through iface's IPv4 address.
	SendMulticast(data []byte, iface netip.Addr) error
	// SendUnicast sends data to one address.
	SendUnicast(data []byte, to netip.AddrPort) error
	// Receive waits for one datagram. Close unblocks it.
	Receive() (Packet, error)
	// Close releases the socket.
	Close() error
}
