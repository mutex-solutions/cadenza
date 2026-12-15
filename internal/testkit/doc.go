// Package testkit wires Cadenza's real services onto an in-memory SQLite
// database, with fakes only at the edges (object storage, push providers).
// Tests across packages use it so they exercise the same wiring as the server.
package testkit
