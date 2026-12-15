// Package quarantine reads the list of flaky Go tests (ADR-0019: flaky tests
// are quarantined and fixed, never retried forever). A listed test is skipped
// by the CI jobs that gate a merge and run on its own in a job that reports
// but cannot fail the build. Every entry has the date it was added and links
// the issue that tracks its fix; a nightly check fails when an entry is older
// than MaxAge or its issue was closed. The command is `cadenza-check quarantine`.
package quarantine
