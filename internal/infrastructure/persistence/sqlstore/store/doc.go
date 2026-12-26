// Package store is Cadenza's SQL store, the same code for both engines: what
// sqlite and postgres open and embed. An engine brings its dialect and, if it
// isn't SQLite, its own SQL for the queries sqlc compiled (Engine). It is in
// the binary once: a copy of it per engine took 3 MB.
package store
