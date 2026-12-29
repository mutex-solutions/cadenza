package updates

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

// The signing metadata the app is built with (codeSigningMetadata in app.json).
const (
	KeyID     = "main"
	Algorithm = "rsa-v1_5-sha256"
)

// Signer signs manifests and directives with the update key.
type Signer struct {
	key *rsa.PrivateKey
}

// LoadSigner reads an RSA private key in PEM (PKCS #8 or PKCS #1).
func LoadSigner(path string) (*Signer, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- the publisher names its own key file
	if err != nil {
		return nil, err
	}
	return ParseSigner(b)
}

// ParseSigner reads an RSA private key in PEM (PKCS #8 or PKCS #1), also one
// pasted on a single line, as password managers store it.
func ParseSigner(pemBytes []byte) (*Signer, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		block, _ = pem.Decode(rewrap(pemBytes))
	}
	if block == nil {
		return nil, errors.New("the signing key is not PEM")
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return &Signer{key: k}, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("the signing key cannot be read: %w", err)
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("the signing key is not an RSA key")
	}
	return &Signer{key: rk}, nil
}

// rewrap restores the line breaks of a PEM block that lost them.
func rewrap(b []byte) []byte {
	m := oneLinePEM.FindSubmatch(b)
	if m == nil {
		return nil
	}
	body := strings.Join(strings.Fields(string(m[2])), "")
	var out strings.Builder
	fmt.Fprintf(&out, "-----BEGIN %s-----\n", m[1])
	for len(body) > 64 {
		out.WriteString(body[:64] + "\n")
		body = body[64:]
	}
	fmt.Fprintf(&out, "%s\n-----END %s-----\n", body, m[1])
	return []byte(out.String())
}

var oneLinePEM = regexp.MustCompile(`^\s*-----BEGIN ([A-Z ]+)-----(.*?)-----END ([A-Z ]+)-----\s*$`)

// Sign returns body with its expo-signature header value: an Expo structured
// field dictionary with the base64 RSA PKCS #1 v1.5 SHA-256 signature.
func (s *Signer) Sign(body []byte) (Signed, error) {
	sum := sha256.Sum256(body)
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, sum[:])
	if err != nil {
		return Signed{}, err
	}
	header := fmt.Sprintf(`sig="%s", keyid="%s", alg="%s"`, base64.StdEncoding.EncodeToString(sig), KeyID, Algorithm)
	return Signed{Body: string(body), Signature: header}, nil
}

// verify fails unless doc is what Sign made with this key.
func (s *Signer) verify(doc Signed) error {
	sig, ok := strings.CutPrefix(doc.Signature, `sig="`)
	sig, known := strings.CutSuffix(sig, fmt.Sprintf(`", keyid="%s", alg="%s"`, KeyID, Algorithm))
	raw, err := base64.StdEncoding.DecodeString(sig)
	if !ok || !known || err != nil {
		return errors.New("it has no signature of the signing key")
	}
	sum := sha256.Sum256([]byte(doc.Body))
	if rsa.VerifyPKCS1v15(&s.key.PublicKey, crypto.SHA256, sum[:], raw) != nil {
		return errors.New("its signature does not fit its content and the signing key")
	}
	return nil
}

// CheckCertificate fails unless certPEM holds the public half of the key and
// is a certificate the app accepts for code signing: expo-updates requires
// the Digital Signature key usage and the Code Signing extended key usage.
func (s *Signer) CheckCertificate(certPEM []byte) error {
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return errors.New("the certificate is not a PEM CERTIFICATE")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return err
	}
	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok || !pub.Equal(&s.key.PublicKey) {
		return errors.New("the signing key does not match the certificate the app is built with")
	}
	if cert.KeyUsage&x509.KeyUsageDigitalSignature == 0 || !slices.Contains(cert.ExtKeyUsage, x509.ExtKeyUsageCodeSigning) {
		return errors.New("the certificate lacks the Digital Signature key usage or the Code Signing extended key usage, " +
			"so the app rejects every update; make a new one (docs/maintainers/ota-updates.md)")
	}
	return nil
}
