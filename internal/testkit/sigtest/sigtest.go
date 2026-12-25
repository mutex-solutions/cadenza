// Package sigtest signs fake releases for tests the way the release workflow
// signs real ones, with a certificate authority made on the spot in place of
// Sigstore's.
package sigtest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/json"
	"math/big"
	"net/url"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/selfupdate"
)

// CA stands in for Sigstore's certificate authority.
type CA struct {
	root, inter       *x509.Certificate
	rootKey, interKey *ecdsa.PrivateKey
}

// made is when the authority's certificates begin; a signature is made a day
// later, long before any test runs, as a real one is.
var made = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// NewCA makes an authority with a root and an intermediate.
func NewCA(t testing.TB) *CA {
	t.Helper()
	ca := &CA{rootKey: newKey(t), interKey: newKey(t)}
	tmpl := func(name string) *x509.Certificate {
		return &x509.Certificate{
			SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name},
			NotBefore: made, NotAfter: made.AddDate(10, 0, 0),
			IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
		}
	}
	ca.root = issue(t, tmpl("test root"), nil, &ca.rootKey.PublicKey, ca.rootKey)
	ca.inter = issue(t, tmpl("test intermediate"), ca.root, &ca.interKey.PublicKey, ca.rootKey)
	return ca
}

// Signer trusts this authority for what selfupdate.ReleaseSigner asks of a
// real release: the same workflow and issuer.
func (ca *CA) Signer() selfupdate.Signer {
	s := selfupdate.ReleaseSigner()
	s.Roots, s.Intermediates = x509.NewCertPool(), x509.NewCertPool()
	s.Roots.AddCert(ca.root)
	s.Intermediates.AddCert(ca.inter)
	return s
}

// Sign returns the signature file for checksums.txt of release version, as
// the release workflow would make it.
func (ca *CA) Sign(t testing.TB, sums []byte, version string) []byte {
	t.Helper()
	s := selfupdate.ReleaseSigner()
	return ca.SignAs(t, sums, s.Workflows[0]+"@refs/tags/v"+version, s.Issuer)
}

// SignAs signs blob as identity, vouched for by issuer.
func (ca *CA) SignAs(t testing.TB, blob []byte, identity, issuer string) []byte {
	t.Helper()
	return ca.SignWith(t, blob, identity, issuer, func(*x509.Certificate) {})
}

// SignWith is SignAs with a certificate that change has altered before the
// authority issued it.
func (ca *CA) SignWith(t testing.TB, blob []byte, identity, issuer string, change func(*x509.Certificate)) []byte {
	t.Helper()
	u, err := url.Parse(identity)
	if err != nil {
		t.Fatal(err)
	}
	key := newKey(t)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2), NotBefore: made.AddDate(0, 0, 1), NotAfter: made.AddDate(0, 0, 1).Add(10 * time.Minute),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
		URIs:            []*url.URL{u},
		ExtraExtensions: []pkix.Extension{{Id: asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 1}, Value: []byte(issuer)}},
	}
	change(tmpl)
	leaf := issue(t, tmpl, ca.inter, &key.PublicKey, ca.interKey)
	digest := sha256.Sum256(blob)
	sig, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return Bundle(t, leaf.Raw, sig)
}

// Bundle is a Sigstore bundle holding a certificate and a signature.
func Bundle(t testing.TB, cert, sig []byte) []byte {
	t.Helper()
	type raw struct {
		RawBytes []byte `json:"rawBytes"`
	}
	b, err := json.Marshal(map[string]any{
		"mediaType":            "application/vnd.dev.sigstore.bundle.v0.3+json",
		"verificationMaterial": map[string]any{"certificate": raw{cert}},
		"messageSignature":     map[string]any{"signature": sig},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newKey(t testing.TB) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// issue signs tmpl with the parent's key; without a parent it signs itself.
func issue(t testing.TB, tmpl, parent *x509.Certificate, pub *ecdsa.PublicKey, signer *ecdsa.PrivateKey) *x509.Certificate {
	t.Helper()
	if parent == nil {
		parent = tmpl
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, signer)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
