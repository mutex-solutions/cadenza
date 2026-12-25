// Package nightly judges a finished nightly workflow run from its jobs, as
// the GitHub API lists them. macOS runners are scarce: GitHub cancels a job
// that waited too long for one, and such a run says nothing about the code,
// so it is tried again instead of being reported as a failure. The command
// is `cadenza-check nightly`.
package nightly
