// Package leaf makes the certificate a program meets when it speaks to a
// service through the key helper: one for each grant, for one name and a few
// minutes. The key that signed it is gone before anybody gets the certificate,
// so nothing else can ever be signed by the issuer the program trusts.
package leaf

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

// longest is how long a certificate may be valid: the ten minutes of a grant,
// and one before it for clocks that differ a little.
const longest = 11 * time.Minute

// longestName is the longest a host name can be.
const longestName = 253

var (
	errName = errors.New("leaf: not one host name in lower case")
	errTime = errors.New("leaf: not a time a certificate may be valid")
)

var _ keyhelper.Issuer = Issue

// Issue makes a certificate for name, valid from from to to, and the
// certificate of its issuer to trust it by. Both times come from one reading
// of the clock: more than eleven minutes apart they are refused.
func Issue(name string, from, to time.Time) (cert tls.Certificate, issuerPEM []byte, err error) {
	if !hostName(name) {
		return tls.Certificate{}, nil, errName
	}
	if !to.After(from) || to.Sub(from) > longest {
		return tls.Certificate{}, nil, errTime
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	issuerKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	der, issuerDER, err := sign(name, from, to, key, issuerKey)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key},
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: issuerDER}), nil
}

// sign makes both certificates and wipes the issuer's key. The issuer may sign
// for name only, and no other issuer.
func sign(name string, from, to time.Time, key, issuerKey *ecdsa.PrivateKey) (der, issuerDER []byte, err error) {
	defer wipe(issuerKey)
	about := &x509.Certificate{Subject: pkix.Name{CommonName: "Cadenza key helper, one grant"}, NotBefore: from, NotAfter: to,
		IsCA: true, BasicConstraintsValid: true, MaxPathLenZero: true, KeyUsage: x509.KeyUsageCertSign,
		PermittedDNSDomainsCritical: true, PermittedDNSDomains: []string{name}}
	issuerDER, err = x509.CreateCertificate(rand.Reader, about, about, issuerKey.Public(), issuerKey)
	if err != nil {
		return nil, nil, err
	}
	issuer, err := x509.ParseCertificate(issuerDER)
	if err != nil {
		return nil, nil, err
	}
	der, err = x509.CreateCertificate(rand.Reader, &x509.Certificate{DNSNames: []string{name}, NotBefore: from, NotAfter: to,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}},
		issuer, key.Public(), issuerKey)
	return der, issuerDER, err
}

// wipe overwrites the key. A copy the library made for signing goes with it at
// the next garbage collection.
func wipe(key *ecdsa.PrivateKey) {
	clear(key.D.Bits()) //nolint:staticcheck // SA1019: nothing else reaches the key itself to overwrite it
}

// hostName is whether s is one host name in lower case: no wildcard, no
// address and no port.
func hostName(s string) bool {
	if _, err := netip.ParseAddr(s); err == nil || len(s) > longestName {
		return false
	}
	for label := range strings.SplitSeq(s, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' || strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return false
		}
	}
	return true
}
