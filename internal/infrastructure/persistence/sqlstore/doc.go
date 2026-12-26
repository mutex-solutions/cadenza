// Package sqlstore holds Cadenza's SQL storage: one schema per database
// engine, shared queries compiled by sqlc for both, and the repository code
// both engines share (store/), which sqlite/ and postgres/ open.
package sqlstore
