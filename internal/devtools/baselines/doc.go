// Package baselines keeps the repository's baselines shrink-only: the size
// baseline, the complexity exclusions in .golangci.yml, the Prettier ignore
// list and the web bundle baseline may lose or lower entries, never gain or
// raise one. Each file is compared with its version at the merge base.
package baselines
