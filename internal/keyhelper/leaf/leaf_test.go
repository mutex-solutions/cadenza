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
	"net"
	"strings"
	"testing"
	"time"
)

const name = "registry.npmjs.org"

var asked = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

func issued(t *testing.T) (leaf, issuer *x509.Certificate, cert tls.Certificate) {
	t.Helper()
	cert, issuerPEM, err := Issue(name, asked.Add(-time.Minute), asked.Add(10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	block, rest := pem.Decode(issuerPEM)
	if block == nil || block.Type != "CERTIFICATE" || len(rest) != 0 {
		t.Fatalf("the issuer is not one certificate: %s", issuerPEM)
	}
	return parsed(t, cert.Certificate[0]), parsed(t, block.Bytes), cert
}

func parsed(t *testing.T, der []byte) *x509.Certificate {
	t.Helper()
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func trusts(issuer, leaf *x509.Certificate, name string, at time.Time) error {
	roots := x509.NewCertPool()
	roots.AddCert(issuer)
	_, err := leaf.Verify(x509.VerifyOptions{DNSName: name, Roots: roots, CurrentTime: at})
	return err
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestLeafIsForOneNameAndItsTime(t *testing.T) {
	leaf, issuer, _ := issued(t)
	for _, c := range []struct {
		about, name string
		at          time.Time
		ok          bool
	}{
		{"a minute before it was asked", name, asked.Add(-time.Minute), true},
		{"at the deadline", name, asked.Add(10 * time.Minute), true},
		{"earlier", name, asked.Add(-time.Minute - time.Second), false},
		{"after the deadline", name, asked.Add(10*time.Minute + time.Second), false},
		{"another name", "npmjs.org", asked, false},
		{"a name below it", "a." + name, asked, false},
	} {
		if err := trusts(issuer, leaf, c.name, c.at); (err == nil) != c.ok {
			t.Errorf("%s: %v", c.about, err)
		}
	}
	if len(leaf.DNSNames) != 1 || leaf.DNSNames[0] != name || len(leaf.IPAddresses)+len(leaf.URIs)+len(leaf.EmailAddresses) != 0 || leaf.IsCA {
		t.Errorf("the certificate says more than its name: %v", leaf.DNSNames)
	}
	if pub, ok := leaf.PublicKey.(*ecdsa.PublicKey); !ok || pub.Curve != elliptic.P256() {
		t.Error("the certificate's key is not P-256")
	}
	if err := trusts(issuer, issuer, name, asked); err == nil {
		t.Error("the issuer itself passes for the service")
	}
}

func TestLeafAndIssuerSayWhatTheyAreFor(t *testing.T) {
	leaf, issuer, _ := issued(t)
	if len(leaf.ExtKeyUsage) != 1 || leaf.ExtKeyUsage[0] != x509.ExtKeyUsageServerAuth || len(leaf.UnknownExtKeyUsage) != 0 {
		t.Errorf("the certificate is not for servers alone: %v", leaf.ExtKeyUsage)
	}
	if !issuer.PermittedDNSDomainsCritical {
		t.Error("a program may overlook that the issuer is for one name")
	}
	if !issuer.NotBefore.Equal(leaf.NotBefore) || !issuer.NotAfter.Equal(leaf.NotAfter) {
		t.Errorf("the issuer is valid from %s to %s", issuer.NotBefore, issuer.NotAfter)
	}
}

// Whoever had an issuer's key or a certificate's could still make no
// certificate the program takes for another name.
func TestNoSecondNameFromOneIssuer(t *testing.T) {
	key, issuerKey := newKey(t), newKey(t)
	secret, err := issuerKey.Bytes() // sign wipes the key
	if err != nil {
		t.Fatal(err)
	}
	from, to := asked.Add(-time.Minute), asked.Add(10*time.Minute)
	der, issuerDER, err := sign(name, from, to, key, issuerKey)
	if err != nil {
		t.Fatal(err)
	}
	if issuerKey, err = ecdsa.ParseRawPrivateKey(elliptic.P256(), secret); err != nil {
		t.Fatal(err)
	}
	issuer, leaf := parsed(t, issuerDER), parsed(t, der)
	second := func(parent *x509.Certificate, by *ecdsa.PrivateKey, name string) *x509.Certificate {
		other, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{DNSNames: []string{name}, NotBefore: from, NotAfter: to}, parent, key.Public(), by)
		if err != nil {
			t.Fatal(err)
		}
		return parsed(t, other)
	}
	if err := trusts(issuer, second(issuer, issuerKey, name), name, asked); err != nil {
		t.Fatalf("the control fails too: %v", err)
	}
	if err := trusts(issuer, second(issuer, issuerKey, "other.example"), "other.example", asked); err == nil {
		t.Error("the issuer signs for a second name")
	}
	below := x509.NewCertPool()
	below.AddCert(leaf)
	roots := x509.NewCertPool()
	roots.AddCert(issuer)
	if _, err := second(leaf, key, name).Verify(x509.VerifyOptions{DNSName: name, Roots: roots, Intermediates: below, CurrentTime: asked}); err == nil {
		t.Error("the certificate signs another one")
	}
	der, err = x509.CreateCertificate(rand.Reader, &x509.Certificate{Subject: pkix.Name{CommonName: "below"}, NotBefore: from, NotAfter: to,
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}, issuer, key.Public(), issuerKey)
	if err != nil {
		t.Fatal(err)
	}
	below.AddCert(parsed(t, der))
	if _, err := second(parsed(t, der), key, name).Verify(x509.VerifyOptions{DNSName: name, Roots: roots, Intermediates: below, CurrentTime: asked}); err == nil {
		t.Error("the issuer makes another issuer")
	}
}

func TestEveryGrantHasAnIssuerOfItsOwn(t *testing.T) {
	leaf, issuer, cert := issued(t)
	leaf2, issuer2, cert2 := issued(t)
	if trusts(issuer, leaf2, name, asked) == nil || trusts(issuer2, leaf, name, asked) == nil {
		t.Error("one grant's certificate passes in another")
	}
	if cert.PrivateKey.(*ecdsa.PrivateKey).Equal(cert2.PrivateKey) || leaf.SerialNumber.Cmp(leaf2.SerialNumber) == 0 {
		t.Error("two grants share a key or a number")
	}
	if issuer.PublicKey.(*ecdsa.PublicKey).Equal(leaf.PublicKey) {
		t.Error("the certificate signed itself")
	}
}

func TestIssuersKeySignsOnce(t *testing.T) {
	for name, works := range map[string]bool{name: true, "é.org": false} { // no certificate can hold the second
		key := newKey(t)
		words := key.D.Bits() //nolint:staticcheck // SA1019: the words that must be wiped
		if _, _, err := sign(name, asked, asked.Add(time.Minute), newKey(t), key); (err == nil) != works {
			t.Fatalf("%s: %v", name, err)
		}
		for _, w := range words {
			if w != 0 {
				t.Fatalf("%s: a part of the key is still there", name)
			}
		}
		if _, _, err := sign("a.org", asked, asked.Add(time.Minute), newKey(t), key); err == nil {
			t.Errorf("%s: a wiped key still signs", name)
		}
	}
}

func TestRefusedNamesAndTimes(t *testing.T) {
	to := asked.Add(time.Minute)
	for _, bad := range []string{"", ".", "a..b", "a.", "*.npmjs.org", "Registry.npmjs.org", "registry.npmjs.org:443", "https://a", "127.0.0.1", "::1",
		"-a.org", "a-.org", "a b", "a\x00b", "é.org", strings.Repeat("a", 64) + ".org", strings.Repeat("a.", 126) + "ab"} {
		if _, _, err := Issue(bad, asked, to); !errors.Is(err, errName) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	for _, to := range []time.Time{asked, asked.Add(-time.Second), asked.Add(longest + time.Second)} {
		if cert, issuer, err := Issue(name, asked, to); !errors.Is(err, errTime) || cert.PrivateKey != nil || issuer != nil {
			t.Errorf("until %s: %v", to, err)
		}
	}
}

func TestTLSWorksWithIt(t *testing.T) {
	cert, issuerPEM, err := Issue(name, time.Now().Add(-time.Minute), time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(issuerPEM)
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	soon := time.Now().Add(20 * time.Second)
	_, _ = a.SetDeadline(soon), b.SetDeadline(soon)
	go func() {
		_ = tls.Server(b, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}).Handshake()
	}()
	if err := tls.Client(a, &tls.Config{RootCAs: roots, ServerName: name, MinVersion: tls.VersionTLS12}).Handshake(); err != nil {
		t.Error(err)
	}
}
