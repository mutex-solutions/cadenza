//go:build unix

package keys

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// front is the HTTPS address everybody reaches the server at. It keeps what
// passes, can hold a call, lose its answer, and lie as a server would that
// somebody took over.
type front struct {
	*httptest.Server
	w *world

	mu            sync.Mutex
	server        string // the real one; empty while there is none
	before, after func(x *exchange)
	held          map[string]chan struct{}
	wire          *os.File
	heard         map[string]int // calls by name
}

// exchange is one call. before may answer it itself, by setting status; after
// may change the answer.
type exchange struct {
	step   string // the call's name in the spec
	path   string
	token  string
	body   []byte
	status int
	answer []byte
	lost   bool // the caller hears nothing
}

func newFront(w *world) *front {
	w.Helper()
	wire, err := os.Create(w.at("said", "wire"))
	if err != nil {
		w.Fatal(err)
	}
	f := &front{w: w, held: map[string]chan struct{}{}, heard: map[string]int{}, wire: wire}
	f.Server = httptest.NewUnstartedServer(f)
	f.TLS = &tls.Config{Certificates: []tls.Certificate{w.ca.issue(w.T, "127.0.0.1")}, MinVersion: tls.VersionTLS12}
	f.StartTLS()
	roots := x509.NewCertPool()
	roots.AddCert(w.ca.cert)
	f.Client().Transport.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	w.Cleanup(func() {
		for _, e := range append(spec.KeyEndpoints[:len(spec.KeyEndpoints):len(spec.KeyEndpoints)], spec.Endpoints...) {
			f.release(e.Name)
		}
		f.CloseClientConnections()
		f.Close()
		wire.Close()
	})
	return f
}

func (f *front) to(addr string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.server = addr
}

// hold makes the calls of one name wait until release lets them through.
func (f *front) hold(step string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.held[step] = make(chan struct{})
}

func (f *front) release(step string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if held := f.held[step]; held != nil {
		close(held)
		delete(f.held, step)
	}
}

// calls says how often a call was made.
func (f *front) calls(step string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.heard[step]
}

// lies sets what happens before a call reaches the server, and to its answer.
func (f *front) lies(before, after func(x *exchange)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.before, f.after = before, after
}

// stepOf is the name of a call.
func stepOf(method, path string) string {
	for _, e := range append(spec.KeyEndpoints[:len(spec.KeyEndpoints):len(spec.KeyEndpoints)], spec.Endpoints...) {
		want, got := strings.Split(e.Path, "/"), strings.Split(path, "/")
		same := e.Method == method && len(want) == len(got)
		for i := 0; same && i < len(want); i++ {
			same = want[i] == got[i] || strings.HasPrefix(want[i], "{")
		}
		if same {
			return e.Name
		}
	}
	return ""
}

func (f *front) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	x := &exchange{step: stepOf(r.Method, r.URL.Path), path: r.URL.Path, body: body, token: strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")}
	f.mu.Lock()
	before, after, held := f.before, f.after, f.held[x.step]
	f.heard[x.step]++
	f.mu.Unlock()
	if held != nil {
		<-held
	}
	if before != nil {
		before(x)
	}
	var head bytes.Buffer
	_ = r.Header.Write(&head)
	f.keep(r.Method+" "+r.URL.String()+"\n"+head.String(), x.body)
	says := http.Header{"Content-Type": {"application/json"}}
	if x.status == 0 && !x.lost {
		says = f.forward(x, r)
	}
	if after != nil {
		after(x)
	}
	f.keep("", x.answer)
	if x.lost {
		panic(http.ErrAbortHandler)
	}
	for name, values := range says {
		if name != "Content-Length" {
			w.Header()[name] = values
		}
	}
	w.WriteHeader(x.status)
	_, _ = w.Write(x.answer)
}

func (f *front) keep(line string, body []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, _ = f.wire.WriteString(line)
	_, _ = f.wire.Write(append(body, '\n'))
}

// forward asks the real server. Without one the answer is what a proxy says.
func (f *front) forward(x *exchange, r *http.Request) http.Header {
	f.mu.Lock()
	server := f.server
	f.mu.Unlock()
	x.status, x.answer = http.StatusBadGateway, []byte("no server")
	if server == "" {
		return http.Header{}
	}
	q, err := http.NewRequestWithContext(r.Context(), r.Method, "http://"+server+r.URL.RequestURI(), bytes.NewReader(x.body)) //nolint:gosec // the test's own server
	if err != nil {
		return http.Header{}
	}
	q.Header, q.Host = r.Header.Clone(), r.Host
	res, err := http.DefaultTransport.RoundTrip(q)
	if err != nil {
		return http.Header{}
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(res.Body)
	if err != nil {
		return http.Header{}
	}
	x.status, x.answer = res.StatusCode, answer
	return res.Header
}

// authority is a made-up one for certificates.
type authority struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  []byte
}

func newAuthority(t *testing.T) *authority {
	t.Helper()
	a := &authority{key: newKey(t), cert: &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "made up for a test"}, IsCA: true,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}}
	der, err := x509.CreateCertificate(rand.Reader, a.cert, a.cert, a.key.Public(), a.key)
	if err == nil {
		a.cert, err = x509.ParseCertificate(der)
	}
	if err != nil {
		t.Fatal(err)
	}
	a.pem = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return a
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func (a *authority) issue(t *testing.T, name string) tls.Certificate {
	t.Helper()
	key := newKey(t)
	about := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: a.cert.NotBefore, NotAfter: a.cert.NotAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	if ip := net.ParseIP(name); ip != nil {
		about.IPAddresses = []net.IP{ip}
	} else {
		about.DNSNames = []string{name}
	}
	der, err := x509.CreateCertificate(rand.Reader, about, a.cert, key.Public(), a.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}
