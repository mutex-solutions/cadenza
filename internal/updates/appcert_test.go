package updates

import (
	"bytes"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"slices"
	"testing"
)

// The phone app is built with this certificate; updates must be signed by
// its key. The file must hold the certificate and nothing else.
func TestCommittedAppCertificate(t *testing.T) {
	b, err := os.ReadFile("../../client/apps/mobile/certs/updates-certificate.pem")
	if err != nil {
		t.Fatal(err)
	}
	block, rest := pem.Decode(b)
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		t.Fatal("updates-certificate.pem must hold exactly one CERTIFICATE block")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cert.PublicKey.(*rsa.PublicKey); !ok {
		t.Fatalf("the certificate's key is %T, not RSA (codeSigningMetadata alg %s)", cert.PublicKey, Algorithm)
	}
	if cert.KeyUsage&x509.KeyUsageDigitalSignature == 0 || !slices.Contains(cert.ExtKeyUsage, x509.ExtKeyUsageCodeSigning) {
		t.Fatal("the certificate lacks Digital Signature or Code Signing usage, so the app would reject every update")
	}
}
