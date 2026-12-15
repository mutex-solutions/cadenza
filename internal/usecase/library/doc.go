// Package library is Cadenza's core: artifacts (today "threads", one per task), posts (final once
// made), questions and the owner's replies (plan §4, §5, §9, D5, D12).
//
// Rules live on the aggregates (Thread, Question). The Service runs use cases
// in one transaction each, appends events to the event log in that same
// transaction, and publishes them after commit.
package library
