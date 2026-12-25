package selfupdate

import "crypto/sha256"

// VerifyAt checks a signature made for ref ("@refs/tags/v1.2.3") of a
// workflow, so a test can use another project's real release.
func (s Signer) VerifyAt(sums, sig []byte, ref string) error {
	return s.verify(sha256.Sum256(sums), sig, ref)
}
