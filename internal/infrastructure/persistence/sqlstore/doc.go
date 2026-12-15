// Package sqlstore holds Cadenza's SQL storage: one schema per database
// engine, shared queries compiled by sqlc for both, and the repository code
// in sqlite/ (hand-written) and postgres/ (generated from sqlite/repo.go by
// `make gen`, so the two cannot drift).
package sqlstore
