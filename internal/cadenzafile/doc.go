// Package cadenzafile reads and writes .cadenza files (ADR-0021, R77–R78):
// one artifact in an ordinary ZIP that anyone can unpack. The layout is
//
//	manifest.json   what the file holds: format, artifact, sender, files
//	manifest.sig    the sender's Ed25519 signature of manifest.json's bytes
//	content.md      the artifact's text (its SHA-256 is in the manifest)
//	files/<sha256>  each file, named by the SHA-256 of its bytes
//	index.html      a readable page for people without Cadenza (not signed)
//
// Reading refuses any other name (so nothing lands outside the file), more
// entries or bytes than the limits, and a signature that does not match,
// before anything about the sender is shown. Newer readers read every older
// format version.
package cadenzafile
