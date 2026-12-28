//go:build unix

package cli

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper/leaf"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// serviceFor is proxyFor with a whole service behind it, which keeps a
// connection open for as long as the program does.
func serviceFor(cert tls.Certificate, service http.HandlerFunc) func(context.Context, string, net.Conn) error {
	return func(_ context.Context, _ string, c net.Conn) error {
		defer c.Close()
		in := bufio.NewReader(c)
		if r, err := http.ReadRequest(in); err != nil || r.Method != http.MethodConnect {
			return err
		}
		_, _ = io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
		s := tls.Server(&keyConn{Conn: c, in: in, forget: func() bool { return true }}, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
		for requests := bufio.NewReader(s); ; {
			r, err := http.ReadRequest(requests)
			if err != nil {
				return nil // the program is done with it
			}
			w := httptest.NewRecorder()
			service(w, r)
			answer := w.Result()
			answer.ContentLength = int64(w.Body.Len())
			if err := answer.Write(s); err != nil {
				return err
			}
		}
	}
}

// unknownPrograms gives what a program needs to reach service through the
// adapter while the system knows nobody's connection.
func unknownPrograms(t *testing.T, service http.HandlerFunc) (dir string, env []string) {
	t.Helper()
	old := keyPeerUser
	t.Cleanup(func() { keyPeerUser = old })
	keyPeerUser = func(net.Conn) (uint32, error) { return 0, errPeerUser }
	now := time.Now()
	cert, issuer, err := leaf.Issue(privateHost, now.Add(-time.Minute), now.Add(10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	openerAt(t, keywire.Reply{OK: true}, serviceFor(cert, service))
	addr, _ := testAdapter(t)
	dir = t.TempDir()
	file := filepath.Join(dir, "issuer.pem")
	if err := os.WriteFile(file, issuer, 0o600); err != nil {
		t.Fatal(err)
	}
	proxy := "http://" + addr
	return dir, []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "HTTPS_PROXY=" + proxy, "https_proxy=" + proxy, "CURL_CA_BUNDLE=" + file,
		"GIT_SSL_CAINFO=" + file, "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "npm_config_https_proxy=" + proxy, "npm_config_cafile=" + file,
		"npm_config_registry=https://" + privateHost + "/", "npm_config_update_notifier=false", "npm_config_fetch_retries=0", "npm_config_audit=false", "npm_config_fund=false"}
}

// runsIn runs a program there; one that waits for a place is ended long before
// the adapter would end it.
func runsIn(t *testing.T, dir string, env []string, name string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	try := exec.CommandContext(ctx, name, "--version")
	try.Dir, try.Env = dir, env[:2]
	if out, err := try.CombinedOutput(); err != nil {
		t.Skipf("%s doesn't start here with a home of its own: %v: %s", name, err, out)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = dir, env, time.Second
	began := time.Now()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s after %s: %v: %s", name, time.Since(began), err, out)
	}
	t.Logf("%s took %s", name, time.Since(began))
	return string(out)
}

// Nothing is answered before all 15 have asked: each needs a place at once.
func TestCurlHasFifteenUnknownConnections(t *testing.T) {
	const many = 15
	var asked atomic.Int32
	all := make(chan struct{})
	dir, env := unknownPrograms(t, func(w http.ResponseWriter, _ *http.Request) {
		if asked.Add(1) == many {
			close(all)
		}
		select {
		case <-all:
			_, _ = io.WriteString(w, "one\n")
		case <-time.After(20 * time.Second):
			w.WriteHeader(http.StatusGatewayTimeout)
		}
	})
	args := []string{"-q", "-sSf", "--http1.1", "--parallel", "--parallel-immediate", "--parallel-max", fmt.Sprint(many)}
	for i := range many {
		args = append(args, fmt.Sprintf("https://%s/%d", privateHost, i))
	}
	if out := runsIn(t, dir, env, "curl", args...); strings.Count(out, "one\n") != many {
		t.Errorf("curl printed %q; %d requests came", out, asked.Load())
	}
}

func TestGitReadsOverAnUnknownConnection(t *testing.T) {
	const head = "0123456789012345678901234567890123456789"
	dir, env := unknownPrograms(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/info/refs") {
			_, _ = io.WriteString(w, head+"\trefs/heads/main\n")
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	if out := runsIn(t, dir, env, "git", "ls-remote", "https://"+privateHost+"/a.git"); !strings.Contains(out, head+"\trefs/heads/main") {
		t.Errorf("git printed %q", out)
	}
}

// npm keeps its connections open between requests, so whoever waits for a
// place would wait for the whole install.
func TestAnInstallWorksOverUnknownConnections(t *testing.T) {
	const packages = 60
	var mu sync.Mutex
	open := map[string]bool{}
	dir, env := unknownPrograms(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		open[r.URL.Path] = true
		mu.Unlock()
		time.Sleep(20 * time.Millisecond) // a service far away: npm opens more connections meanwhile
		name, file, whole := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/-/")
		if whole && file != "" {
			_, _ = w.Write(packed(name))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"name":%q,"dist-tags":{"latest":"1.0.0"},"versions":{"1.0.0":{"name":%q,"version":"1.0.0","dist":{"tarball":"https://%s/%s/-/%s-1.0.0.tgz"}}}}`, name, name, privateHost, name, name) //nolint:gosec // G705: npm reads it, no browser
	})
	var needs []string
	for i := range packages {
		needs = append(needs, fmt.Sprintf(`"made-up-%d":"1.0.0"`, i))
	}
	project := filepath.Join(dir, "project")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "package.json"), []byte(`{"dependencies":{`+strings.Join(needs, ",")+`}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out := runsIn(t, project, env, "npm", "install", "--maxsockets=15")
	for i := range packages {
		if _, err := os.Stat(filepath.Join(project, "node_modules", fmt.Sprintf("made-up-%d", i), "package.json")); err != nil {
			t.Fatalf("%v; npm printed %s", err, out)
		}
	}
	if len(open) != 2*packages {
		t.Errorf("%d addresses were read, want %d", len(open), 2*packages)
	}
}

// packed is a package as a registry gives it.
func packed(name string) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	body := fmt.Sprintf(`{"name":%q,"version":"1.0.0"}`, name)
	_ = w.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0o644, Size: int64(len(body))})
	_, _ = io.WriteString(w, body)
	_ = w.Close()
	_ = z.Close()
	return b.Bytes()
}
