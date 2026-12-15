// Package selfupdate replaces the running cadenza binary with a published
// release: it finds the release, downloads the archive for this OS and
// architecture, checks it against the release's checksums.txt, and swaps the
// binary in only after the new one has run. `cadenza upgrade` drives it.
package selfupdate
