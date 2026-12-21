package updates

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"io"
	"math/big"
	"regexp"
	"sync"
	"testing"
	"time"
)

// memStore is an in-memory Store that records the order of writes.
type memStore struct {
	mu      sync.Mutex
	objects map[string][]byte
	types   map[string]string
	puts    []string
}

func newMemStore() *memStore {
	return &memStore{objects: map[string][]byte{}, types: map[string]string{}}
}

func (m *memStore) Get(_ context.Context, key string) (Object, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.objects[key]
	if !ok {
		return Object{}, ErrNotFound
	}
	return Object{Body: io.NopCloser(bytes.NewReader(b)), ContentType: m.types[key], Size: int64(len(b))}, nil
}

func (m *memStore) Put(_ context.Context, key string, body []byte, contentType string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[key] = append([]byte(nil), body...)
	m.types[key] = contentType
	m.puts = append(m.puts, key)
	return nil
}

func (m *memStore) Exists(_ context.Context, key string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.objects[key]
	return ok, nil
}

// testKey is a throwaway signing key with a certificate like the app's:
// self-signed, Digital Signature key usage, Code Signing extended key usage.
type testKey struct {
	key     *rsa.PrivateKey
	keyPEM  []byte
	certPEM []byte
}

var (
	sharedKey     testKey
	sharedKeyOnce sync.Once
)

func newTestKey(t *testing.T) testKey {
	t.Helper()
	sharedKeyOnce.Do(func() {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			t.Fatal(err)
		}
		sharedKey = testKey{
			key:     k,
			keyPEM:  pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}),
			certPEM: makeCert(t, k, x509.KeyUsageDigitalSignature, []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning}),
		}
	})
	return sharedKey
}

func makeCert(t *testing.T, k *rsa.PrivateKey, usage x509.KeyUsage, ext []x509.ExtKeyUsage) []byte {
	t.Helper()
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test updates"},
		NotBefore:    time.Unix(0, 0),
		NotAfter:     time.Unix(4102444800, 0),
		KeyUsage:     usage,
		ExtKeyUsage:  ext,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func (k testKey) signer(t *testing.T) *Signer {
	t.Helper()
	s, err := ParseSigner(k.keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

var sigPattern = regexp.MustCompile(`^sig="([A-Za-z0-9+/=]+)", keyid="main", alg="rsa-v1_5-sha256"$`)

// verify checks an expo-signature header over body against the
// certificate's public key, as the app does.
func (k testKey) verify(t *testing.T, header string, body []byte) {
	t.Helper()
	m := sigPattern.FindStringSubmatch(header)
	if m == nil {
		t.Fatalf("expo-signature %q is not sig, keyid, alg", header)
	}
	sig, err := base64.StdEncoding.DecodeString(m[1])
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(k.certPEM)
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	if err := rsa.VerifyPKCS1v15(cert.PublicKey.(*rsa.PublicKey), crypto.SHA256, sum[:], sig); err != nil {
		t.Fatalf("signature does not verify against the certificate: %v", err)
	}
}
