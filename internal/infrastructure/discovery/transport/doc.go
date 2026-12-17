// Package transport is the real UDP IPv4 multicast socket for discovery: it
// shares the discovery port between local processes, joins the group on every
// up multicast IPv4 interface, sends with link-local TTL 1, and exposes the
// interfaces so the announcer can advertise the right LAN URL on each.
package transport
