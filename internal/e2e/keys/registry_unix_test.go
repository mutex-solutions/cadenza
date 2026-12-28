//go:build unix

package keys

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	registryName = "registry.npmjs.org"
	registryURL  = "https://" + registryName
	packageName  = "@acme/private"
	packageText  = "module.exports = 'the private package';\n"
)

// registry is the made-up service: it gives its one package to whoever shows
// the key. What it was asked is kept in memory only, for the key is in it.
type registry struct {
	at      string
	tarball []byte

	mu    sync.Mutex
	asked []*http.Request
	// says answers a request in place of the registry; false: it didn't.
	says func(w io.Writer, q *http.Request, gone <-chan struct{}) bool
}

func newRegistry(w *world) *registry {
	w.Helper()
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{w.ca.issue(w.T, registryName)}, MinVersion: tls.VersionTLS12})
	if err != nil {
		w.Fatal(err)
	}
	r := &registry{at: l.Addr().String(), tarball: tarball(w)}
	var all sync.WaitGroup
	w.Cleanup(func() {
		l.Close()
		all.Wait()
	})
	all.Go(func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			all.Go(func() { r.serve(c) })
		}
	})
	return r
}

func (r *registry) serve(c net.Conn) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * patience))
	in := bufio.NewReader(c)
	q, err := http.ReadRequest(in)
	if err != nil {
		return
	}
	r.mu.Lock()
	r.asked = append(r.asked, q)
	says := r.says
	r.mu.Unlock()
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		_, _ = in.ReadByte()
	}()
	if says != nil && says(c, q, gone) {
		return
	}
	rec := httptest.NewRecorder()
	r.answer(rec, q)
	res := rec.Result()
	res.ContentLength = int64(rec.Body.Len())
	if q.Method == http.MethodHead {
		res.Body = nil
	}
	_ = res.Write(c)
}

// answer is what a registry with one private package says.
func (r *registry) answer(w http.ResponseWriter, q *http.Request) {
	const file = "/" + packageName + "/-/private-1.0.0.tgz"
	switch {
	case q.Header.Get("Authorization") != "Bearer "+theKey:
		http.Error(w, `{"error":"no such package"}`, http.StatusNotFound)
	case q.URL.Path == file:
		_, _ = w.Write(r.tarball)
	case q.URL.Path == "/"+packageName:
		sum := sha512.Sum512(r.tarball)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"name": packageName, "dist-tags": map[string]string{"latest": "1.0.0"},
			"versions": map[string]any{"1.0.0": map[string]any{"name": packageName, "version": "1.0.0",
				"scripts": map[string]string{"postinstall": "touch ../../../ran-a-script"},
				"dist":    map[string]string{"tarball": registryURL + file, "integrity": "sha512-" + base64.StdEncoding.EncodeToString(sum[:])}}}})
	case q.URL.Path == "/"+packageName+".git/info/refs":
		line := func(text string) string { return fmt.Sprintf("%04x%s", len(text)+4, text) }
		w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")
		_, _ = io.WriteString(w, line("# service=git-upload-pack\n")+"0000"+line(strings.Repeat("a", 40)+" refs/heads/main\x00agent=made-up\n")+"0000")
	default:
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
	}
}

func tarball(w *world) []byte {
	w.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	t := tar.NewWriter(z)
	for _, f := range [][2]string{
		{"package/package.json", `{"name":"` + packageName + `","version":"1.0.0","main":"index.js","scripts":{"postinstall":"touch ../../../ran-a-script"}}`},
		{"package/index.js", packageText},
	} {
		if err := t.WriteHeader(&tar.Header{Name: f[0], Mode: 0o644, Size: int64(len(f[1]))}); err != nil {
			w.Fatal(err)
		}
		if _, err := t.Write([]byte(f[1])); err != nil {
			w.Fatal(err)
		}
	}
	if err := t.Close(); err != nil {
		w.Fatal(err)
	}
	if err := z.Close(); err != nil {
		w.Fatal(err)
	}
	return b.Bytes()
}

// does sets what answers in place of the registry; nil ends that.
func (r *registry) does(says func(w io.Writer, q *http.Request, gone <-chan struct{}) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.says = says
}

func (r *registry) requests() []*http.Request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.asked)
}
