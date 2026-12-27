// Package gate stands between an agent's program and the one service its key
// is for. It serves one connection of the program: it lets only plain reads
// with the right pass through, sends each to the service on a connection of
// its own, and hands the reply back once it was searched for the key.
//
// It tells nobody why a connection ended, except that a reply held the key:
// an error could carry what the program or the service sent.
package gate
