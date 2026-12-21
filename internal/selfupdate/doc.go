// Package selfupdate replaces a running cadenza or cadenza-server binary with
// a published release: it finds the release, downloads the archive for this
// OS and architecture, checks it against the release's checksums.txt, and
// swaps the binary in only after the new one has run. `cadenza upgrade` and
// `cadenza-server upgrade` drive it.
package selfupdate
