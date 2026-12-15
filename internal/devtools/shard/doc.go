// Package shard splits Go packages across CI runners so the race tests
// finish sooner (ADR-0019: parallel and sharded). Packages are balanced by
// how long their tests take, from a weights file kept with the code; a
// package not in the file counts as one second. The command is
// `cadenza-check shard`.
package shard
