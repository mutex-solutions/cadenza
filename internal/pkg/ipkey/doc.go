// Package ipkey turns a client address into the key rate limits share: an
// IPv4 address stays itself, while an IPv6 address is grouped by its /64
// network, because one host usually controls a whole /64 and rotating the
// low bits must not grant fresh attempts.
package ipkey
