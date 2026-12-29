// Command cadenza-check runs the repository checks that aren't a linter:
//
//	cadenza-check size [-update] [-v]   file and function size limits, with a shrink-only baseline
//	cadenza-check names                 no two files of a folder differ only by capitals
//	cadenza-check licenses              licences of Go and npm dependencies
//	cadenza-check baselines             no baseline gained or raised an entry since origin/main
//	cadenza-check patch                 a patch release has a new native build when the phone app's native side changed, and only then
//	cadenza-check changes               which CI areas a change needs (go, web, android, …)
//	cadenza-check shard                 the packages of one Go test shard
//	cadenza-check quarantine            the go test pattern of the quarantined flaky tests
//	cadenza-check ci-time               recent CI runs against the CI time budget
//
// `make check` runs size, names, licenses and baselines from the repository root;
// CI runs the others (.github/workflows/ci.yml).
package main
