// Package library is Cadenza's core: artifacts (called threads in code, one
// per task), posts (final once made), questions and the owner's replies.
//
// Rules live on the aggregates (Thread, Question). The Service runs use cases
// in one transaction each, appends events to the event log in that same
// transaction, and publishes them after commit.
package library
