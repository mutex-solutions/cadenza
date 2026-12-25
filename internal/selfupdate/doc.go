// Package selfupdate replaces a running cadenza or cadenza-server binary with
// a published release: it finds the release, checks the signature of its
// checksums.txt, downloads the archive for this OS and architecture, checks
// it against that file, and swaps the binary in only after the new one has
// run. `cadenza upgrade` and `cadenza-server upgrade` drive it.
package selfupdate
