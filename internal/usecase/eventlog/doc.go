// Package eventlog is the numbered change log (plan D15). Every change to a
// thread, post, question, reply or machine is appended in the same database
// transaction as the change itself, through a Batch. After commit, the Bus
// delivers changes to live streams, waiting agents and notifications in
// sequence order, never past a number that may still commit (see Bus). Apps
// that were offline catch up by reading the log after the last number they
// saw, up to the bus's released number.
package eventlog
