//go:build keyhelpertrial

package cli

import (
	"crypto/x509"
	"os"
	"path/filepath"
)

// A program built with this tag looks for the key helper in the folder that
// stands for the computer (cmd/cadenza-keyhelper, system_trial.go), so that
// tests can run both without root. It trusts the authority.pem there in place
// of the system's, with GODEBUG=x509usefallbackroots=1: on a Mac Go passes
// over SSL_CERT_FILE. None that is shipped has it.
func init() {
	dir := os.Getenv("CADENZA_KEYHELPER_TRIAL")
	keySocketPath = filepath.Join(dir, "control.sock")
	if authority, err := os.ReadFile(filepath.Join(dir, "authority.pem")); err == nil { //nolint:gosec // the folder of the trial
		roots := x509.NewCertPool()
		roots.AppendCertsFromPEM(authority)
		x509.SetFallbackRoots(roots)
	}
}
