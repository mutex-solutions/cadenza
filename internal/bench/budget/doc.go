// Package budget holds the server's performance budgets: p50,
// p95 and p99 per action on the standard library under the expected load,
// and the health limits. Changing a number here is a reviewed decision; a PR
// that loosens one says why.
package budget
