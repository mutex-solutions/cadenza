//go:build linux || darwin

package cli

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

// ownKeyServer is a test's own server over HTTPS, with a certificate of its own:
// the one httptest has is the same for every server, so a helper of another
// test would trust this one too.
func ownKeyServer(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	must(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, public, private)
	must(t, err)
	srv := httptest.NewUnstartedServer(h)
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{certificate}, PrivateKey: private}}, MinVersion: tls.VersionTLS12}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

// A helper goes on for minutes to tell a server that is gone how its key ended.
// The server of a later test may get the same port, and must not hear it.
func TestKeyServerHearsNoHelperOfAnotherTest(t *testing.T) {
	_, _, before := newKeyRunner(t)
	c := &http.Client{Transport: &http.Transport{}}
	if !trustOnly(c, filepath.Join(before, "certificate")) {
		t.Fatal("no certificate")
	}
	heard := false
	srv := ownKeyServer(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { heard = true }))
	if resp, err := c.Get(srv.URL); err == nil {
		_ = resp.Body.Close()
	}
	if heard {
		t.Error("the next test's server heard a helper of the test before")
	}
}
