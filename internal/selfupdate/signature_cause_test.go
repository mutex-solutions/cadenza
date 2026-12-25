package selfupdate_test

import (
	"crypto/x509"
	"encoding/json"
	"errors"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/selfupdate"
	"github.com/mutex-solutions/cadenza/internal/testkit/sigtest"
)

func TestSignatureErrorsKeepTheirCause(t *testing.T) {
	ca := sigtest.NewCA(t)
	signer := ca.Signer()
	t.Run("bundle", func(t *testing.T) {
		err := signer.Verify(sums, []byte("{"), "0.3.6")
		var syntax *json.SyntaxError
		if !errors.Is(err, selfupdate.ErrBadSignature) || !errors.As(err, &syntax) {
			t.Fatalf("missing JSON syntax error: %v", err)
		}
	})
	t.Run("unknown authority", func(t *testing.T) {
		sig := sigtest.NewCA(t).Sign(t, sums, "0.3.6")
		err := signer.Verify(sums, sig, "0.3.6")
		var unknown x509.UnknownAuthorityError
		if !errors.Is(err, selfupdate.ErrUnknownSigner) || !errors.As(err, &unknown) {
			t.Fatalf("missing unknown authority error: %v", err)
		}
	})
	t.Run("certificate usage", func(t *testing.T) {
		sig := ca.SignWith(t, sums, workflow+"@refs/tags/v0.3.6", github, func(c *x509.Certificate) {
			c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		})
		err := signer.Verify(sums, sig, "0.3.6")
		var invalid x509.CertificateInvalidError
		if !errors.Is(err, selfupdate.ErrBadSignature) || !errors.As(err, &invalid) {
			t.Fatalf("missing invalid certificate error: %v", err)
		}
	})
}
