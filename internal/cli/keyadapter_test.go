package cli

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// opener lets every open in, and gives the connection to serve.
type opener struct {
	keytest.Handler
	serve func(ctx context.Context, id string, c net.Conn) error
}

func (o *opener) Open(ctx context.Context, id string, c net.Conn) error { return o.serve(ctx, id, c) }

func openerAt(t *testing.T, reply keywire.Reply, serve func(ctx context.Context, id string, c net.Conn) error) *opener {
	t.Helper()
	o := &opener{Handler: keytest.Handler{Reply: reply}, serve: serve}
	handlerAt(t, o)
	return o
}

func testAdapter(t *testing.T) (addr string, stop func()) {
	t.Helper()
	addr, stop, err := (&App{}).keyAdapter(t.Context(), "kr_a")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	host, ok := strings.CutPrefix(addr, "http://127.0.0.1:")
	if !ok || host == "" {
		t.Fatalf("the program's proxy would be %q", addr)
	}
	// A Mac has no such address, and nothing there says so: hence the limit.
	if c, err := net.DialTimeout("tcp", "127.0.0.2:"+host, time.Second); err == nil {
		c.Close()
		t.Error("the port is open on another address too")
	}
	return strings.TrimPrefix(addr, "http://"), stop
}

func programAt(t *testing.T, addr string) net.Conn {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	_ = c.SetDeadline(time.Now().Add(10 * time.Second)) // a mistake must not hang the test
	return c
}

func TestAdapterCarriesBytesBothWays(t *testing.T) {
	o := openerAt(t, keywire.Reply{OK: true}, func(_ context.Context, id string, c net.Conn) error {
		defer c.Close()
		b, err := io.ReadAll(c)
		_, _ = io.WriteString(c, id+" got "+string(b))
		return err
	})
	addr, _ := testAdapter(t)
	big := strings.Repeat("\x00\xffbytes\n", 1<<16)
	for _, sent := range []string{"", "one", big} {
		c := programAt(t, addr)
		_, _ = io.WriteString(c, sent)
		_ = closeWrite(c)
		if got, err := io.ReadAll(c); err != nil || string(got) != "kr_a got "+sent {
			t.Errorf("%d bytes sent, %d came back: %v", len(sent), len(got), err)
		}
	}
	if len(o.Asked) != 3 || o.Asked[0] != (keywire.Control{Op: "open", ID: "kr_a"}) || o.On[0] == o.On[1] {
		t.Errorf("not one open on a connection of its own for each: %+v", o.Asked)
	}
}

func TestAdapterGivesNothingWithoutAnOpen(t *testing.T) {
	for about, reply := range map[string]keywire.Reply{"over": {Why: "closed"}, "no answer": {}} {
		openerAt(t, reply, func(_ context.Context, _ string, c net.Conn) error {
			t.Errorf("%s: a connection was opened", about)
			return c.Close()
		})
		addr, _ := testAdapter(t)
		if b, err := io.ReadAll(programAt(t, addr)); len(b) != 0 || errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("%s: the program got %q, %v", about, b, err)
		}
	}
	keySocketPath = filepath.Join(t.TempDir(), "none")
	addr, _ := testAdapter(t)
	if b, _ := io.ReadAll(programAt(t, addr)); len(b) != 0 {
		t.Errorf("without a helper the program got %q", b)
	}
}

// Refused connections must not pile up at the helper until the command ends.
func TestAdapterLeavesTheHelperAfterARefusal(t *testing.T) {
	left := make(chan error, 1)
	helperAt(t, func(c net.Conn) {
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(10 * time.Second))
		in := bufio.NewReader(c)
		_, _ = in.ReadString('\n')
		_, _ = io.WriteString(c, `{"ok":false,"why":"closed"}`+"\n")
		_, err := in.ReadByte()
		left <- err
	})
	addr, _ := testAdapter(t)
	_, _ = io.ReadAll(programAt(t, addr))
	if err := <-left; !errors.Is(err, io.EOF) {
		t.Errorf("the connection to the helper is still open: %v", err)
	}
}

func TestStoppedAdapterHoldsNothing(t *testing.T) {
	for _, about := range []string{"stopped", "command over"} {
		opened, cut := make(chan struct{}, keyConns), make(chan struct{}, keyConns)
		openerAt(t, keywire.Reply{OK: true}, func(_ context.Context, _ string, c net.Conn) error {
			opened <- struct{}{}
			_, err := io.Copy(io.Discard, c)
			cut <- struct{}{}
			return err
		})
		ctx, cancel := context.WithCancel(t.Context())
		addr, stop, err := (&App{}).keyAdapter(ctx, "kr_a")
		if err != nil {
			t.Fatal(err)
		}
		addr = strings.TrimPrefix(addr, "http://")
		programs := make([]net.Conn, keyConns)
		for i := range programs {
			programs[i] = programAt(t, addr)
			<-opened
		}
		began := time.Now()
		if about == "command over" {
			cancel()
			for c, err := net.Dial("tcp", addr); err == nil; c, err = net.Dial("tcp", addr) {
				c.Close()
				if time.Since(began) > keyCloseTime {
					t.Fatalf("%s: the port is still open", about)
				}
			}
		}
		stop()
		for _, c := range programs {
			_, _ = io.ReadAll(c)
			<-cut
		}
		if d := time.Since(began); d >= keyCloseTime { // they are cut, not left to end
			t.Errorf("%s: closing took %s", about, d)
		}
		if _, err := net.Dial("tcp", addr); err == nil {
			t.Errorf("%s: the port is still open", about)
		}
		stop() // twice is fine
		cancel()
	}
}

// oneConnListener gives one connection, and then none until it is closed.
type oneConnListener struct {
	net.Listener
	conn   chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func (l *oneConnListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conn:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *oneConnListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

// slowConn closes when the test says so.
type slowConn struct {
	net.Conn
	may chan struct{}
}

func (c *slowConn) Close() error {
	<-c.may
	return c.Conn.Close()
}

func TestStoppedAdapterWaitsForEveryConnection(t *testing.T) {
	old := keySocketPath
	defer func() { keySocketPath = old }()
	keySocketPath = ""
	synctest.Test(t, func(t *testing.T) {
		_, c := net.Pipe()
		slow := &slowConn{Conn: c, may: make(chan struct{})}
		l := &oneConnListener{conn: make(chan net.Conn, 1), closed: make(chan struct{})}
		l.conn <- slow
		stop := (&App{}).serveKeyConns(t.Context(), l, "kr_a")
		synctest.Wait()
		stopped := make(chan struct{})
		go func() {
			stop()
			close(stopped)
		}()
		synctest.Wait()
		select {
		case <-stopped:
			t.Error("stop came back while a connection was open")
		default:
		}
		close(slow.may)
		<-stopped
	})
}

// Whoever fills the port makes others wait, no more.
func TestAdapterTakesSoManyConnections(t *testing.T) {
	opened, leave := make(chan struct{}, keyConns+1), make(chan struct{})
	openerAt(t, keywire.Reply{OK: true}, func(_ context.Context, _ string, c net.Conn) error {
		opened <- struct{}{}
		<-leave
		return c.Close()
	})
	synced := &countingListener{accepted: make(chan struct{}, keyConns+1)}
	var err error
	if synced.Listener, err = net.Listen("tcp4", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	var all sync.WaitGroup
	all.Go(func() { (&App{}).takeKeyConns(ctx, synced, "kr_a", &all) })
	defer func() {
		cancel()
		synced.Close()
		all.Wait()
	}()
	var programs []net.Conn
	for range keyConns + 1 {
		programs = append(programs, programAt(t, synced.Addr().String()))
	}
	for range keyConns {
		<-opened
	}
	if n := len(synced.accepted); n != keyConns {
		t.Fatalf("%d connections are taken, want %d", n, keyConns)
	}
	select {
	case <-opened:
		t.Fatal("one more connection got a place")
	default:
	}
	leave <- struct{}{} // one is done
	for _, c := range programs[:keyConns] {
		go func() {
			_, _ = io.Copy(io.Discard, c)
			c.Close()
		}()
	}
	<-opened // the last one's turn
	close(leave)
}

type countingListener struct {
	net.Listener
	accepted chan struct{}
}

func (l *countingListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err == nil {
		l.accepted <- struct{}{}
	}
	return c, err
}

// failingListener fails so often before it closes.
type failingListener struct {
	net.Listener
	left int
	over func()
}

func (l *failingListener) Accept() (net.Conn, error) {
	if l.left--; l.left == 0 {
		l.over()
	}
	return nil, syscall.EMFILE
}

func TestAdapterOutlivesAFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var all sync.WaitGroup
		began := time.Now()
		l := &failingListener{left: keyConns + 5, over: cancel} // more than there are places
		(&App{}).takeKeyConns(ctx, l, "kr_a", &all)
		if l.left != 0 || time.Since(began) != (keyConns+4)*keyPauseTime {
			t.Errorf("%d tries left after %s", l.left, time.Since(began))
		}
	})
}

func TestJoinedConnectionsHaveAnEnd(t *testing.T) {
	for about, c := range map[string]struct {
		close string
		after time.Duration
	}{"both silent": {"", keyConnTime}, "the program is done": {"program", keyCloseTime}, "the helper is done": {"helper", keyCloseTime}} {
		synctest.Test(t, func(t *testing.T) {
			program, a := net.Pipe()
			helper, b := net.Pipe()
			defer program.Close()
			defer helper.Close()
			switch c.close {
			case "program":
				program.Close()
			case "helper":
				helper.Close()
			}
			began := time.Now()
			joinKeyConns(a, b)
			if d := time.Since(began); d != c.after {
				t.Errorf("%s: over after %s, want %s", about, d, c.after)
			}
		})
	}
}

// The helper answers and closes while the program still sends.
func TestAdapterGivesTheWholeLastAnswer(t *testing.T) {
	answer := strings.Repeat("the reason ", 1<<12)
	openerAt(t, keywire.Reply{OK: true}, func(_ context.Context, _ string, c net.Conn) error {
		_, _ = io.WriteString(c, answer)
		return c.Close()
	})
	addr, _ := testAdapter(t)
	c := programAt(t, addr)
	sent := make(chan error, 1)
	go func() {
		_, err := io.Copy(c, io.LimitReader(zeros{}, 16<<20))
		sent <- err
	}()
	if err := <-sent; err != nil {
		t.Fatalf("the program can't go on sending: %v", err)
	}
	if got, err := io.ReadAll(c); err != nil || string(got) != answer {
		t.Errorf("%d of %d bytes: %v", len(got), len(answer), err)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { return len(p), nil }

const (
	privatePackage = `{"name":"private","dist-tags":{"latest":"1.2.3"},"versions":{"1.2.3":{"name":"private","version":"1.2.3"}}}`
	privateHost    = "registry.npmjs.invalid" // a name no network has: only the adapter leads there
)

// proxyFor is the least of a helper's gate: it takes one CONNECT, and is the
// service itself with the grant's certificate. It shows a private package to
// whoever has the pass.
func proxyFor(cert tls.Certificate) func(context.Context, string, net.Conn) error {
	return func(_ context.Context, _ string, c net.Conn) error {
		defer c.Close()
		in := bufio.NewReader(c)
		if r, err := http.ReadRequest(in); err != nil || r.Method != http.MethodConnect || r.Host != privateHost+":443" {
			return errors.Join(err, errors.New("not a CONNECT to the service"))
		}
		_, _ = io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
		s := tls.Server(&keyConn{Conn: c, in: in, forget: func() bool { return true }}, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
		r, err := http.ReadRequest(bufio.NewReader(s))
		if err != nil {
			return err
		}
		status, body := "200 OK", privatePackage
		if r.Header.Get("Authorization") != "Bearer thepass" {
			status, body = "401 Unauthorized", "{}"
		}
		_, err = fmt.Fprintf(s, "HTTP/1.1 %s\r\nConnection: close\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n%s", status, len(body), body)
		return errors.Join(err, s.Close())
	}
}

func TestProgramReadsThroughAdapterWithItsCertificates(t *testing.T) {
	cert, issuer, err := keytest.Issue(privateHost, time.Now().Add(-time.Minute), time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	openerAt(t, keywire.Reply{OK: true}, proxyFor(cert))
	addr, stop, err := (&App{}).keyAdapter(t.Context(), "kr_a")
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	file, remove, err := certApp(t).keyCertFile(issuer)
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	trusted, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(trusted)
	proxy, err := url.Parse(addr)
	if err != nil {
		t.Fatal(err)
	}
	hc := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+privateHost+"/private", nil)
	req.Header.Set("Authorization", "Bearer thepass")
	resp, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if b, err := io.ReadAll(resp.Body); err != nil || string(b) != privatePackage {
		t.Errorf("%q, %v", b, err)
	}
}

// certApp has a folder of its own for what a program with a key gets.
func certApp(t *testing.T) *App {
	t.Helper()
	return &App{ConfigDir: filepath.Join(t.TempDir(), "config")}
}

// certFolder gives this test its own temporary folder and certificates of the
// system. left counts what is in that folder, and what commands with a key
// left in the folders of this test's Apps.
func certFolder(t *testing.T, roots ...string) (left func() int) {
	t.Helper()
	dir, old := t.TempDir(), keyRootFiles
	t.Setenv("TMPDIR", dir)
	t.Cleanup(func() { keyRootFiles = old })
	keyRootFiles = roots
	return func() int {
		all, err := os.ReadDir(dir)
		runs, bad := filepath.Glob(filepath.Join(filepath.Dir(dir), "*", "config", "key-use", fmt.Sprint(keyRunPrefix, "*")))
		if err != nil || bad != nil {
			t.Fatal(err, bad)
		}
		return len(all) + len(runs)
	}
}

func exampleIssuer(t *testing.T) []byte {
	t.Helper()
	_, issuer, err := keytest.Issue("registry.npmjs.org", time.Now(), time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return issuer
}

func TestCertificateFolderIsPrivateAndRemoved(t *testing.T) {
	system := filepath.Join(t.TempDir(), "system.pem")
	if err := os.WriteFile(system, []byte("the system's\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	issuer := exampleIssuer(t)
	for about, c := range map[string]struct {
		roots []string
		want  string
	}{
		"the first file there is": {[]string{system + ".none", system, t.TempDir()}, string(issuer) + "the system's\n"},
		"no file":                 {[]string{system + ".none"}, string(issuer)},
	} {
		left := certFolder(t, c.roots...)
		file, remove, err := certApp(t).keyCertFile(append([]byte("words before it\n"), issuer...))
		if err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(file); err != nil || string(b) != c.want {
			t.Errorf("%s: %q, %v", about, b, err)
		}
		for path, mode := range map[string]os.FileMode{file: 0o600, filepath.Dir(file): os.ModeDir | 0o700} {
			if i, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && i.Mode() != mode {
				t.Errorf("%s: %s is %v, %v", about, path, i.Mode(), err)
			}
		}
		if left() != 1 {
			t.Errorf("%s: %d folders", about, left())
		}
		remove()
		remove()
		if left() != 0 {
			t.Errorf("%s: the folder is still there", about)
		}
	}
}

// serverCertificate is one that may sign no other.
func serverCertificate(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	about := &x509.Certificate{DNSNames: []string{"registry.npmjs.org"}, NotAfter: time.Now().Add(time.Minute)}
	der, err := x509.CreateCertificate(rand.Reader, about, about, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestRefusedCertificatesLeaveNothing(t *testing.T) {
	issuer := exampleIssuer(t)
	big := filepath.Join(t.TempDir(), "big.pem")
	if err := os.WriteFile(big, make([]byte, keyRootsSize+1), 0o600); err != nil {
		t.Fatal(err)
	}
	other := bytes.Replace(issuer, []byte("CERTIFICATE"), []byte("PRIVATE KEY"), 2)
	for about, c := range map[string]struct {
		issuer []byte
		roots  string
	}{
		"nothing":                 {nil, ""},
		"no certificate":          {[]byte("hello"), ""},
		"another kind":            {other, ""},
		"two":                     {append(bytes.Clone(issuer), issuer...), ""},
		"more behind it":          {append(bytes.Clone(issuer), "more"...), ""},
		"broken":                  {[]byte("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"), ""},
		"one that signs no other": {serverCertificate(t), ""},
		"too many of the system":  {issuer, big},
		"a folder of the system":  {issuer, t.TempDir()},
		"a name that is no path":  {issuer, "a\x00b"},
	} {
		left := certFolder(t, c.roots)
		file, remove, err := certApp(t).keyCertFile(c.issuer)
		if !isUnavailable(err) || file != "" || remove != nil || left() != 0 {
			t.Errorf("%s: %q, %v, %d left", about, file, err, left())
		}
	}
	certFolder(t)
	if _, _, err := (&App{ConfigDir: filepath.Join(big, "none")}).keyCertFile(issuer); !isUnavailable(err) {
		t.Errorf("without a folder: %v", err)
	}
}

const (
	certFolderEnv  = "CADENZA_TEST_CERT_FOLDER"
	certFolderGone = "CADENZA_TEST_CERT_FOLDER_GONE" // remove it before the signal
	certFolderRun  = "-test.run=^TestCertificateFolderGoesWithASignal$"
)

// TestCertificateFolderGoesWithASignal runs this test again as a program of its
// own, and ends that with each signal.
func TestCertificateFolderGoesWithASignal(t *testing.T) {
	if os.Getenv(certFolderEnv) != "" {
		holdCertFolder()
		return
	}
	if runtime.GOOS == "windows" {
		t.Skip("no signals between programs")
	}
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
		t.Run(sig.String(), func(t *testing.T) {
			t.Parallel()
			dir := certApp(t).ConfigDir
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], certFolderRun) //nolint:gosec // this test binary itself
			cmd.Env = append(os.Environ(), "CADENZA_CONFIG_DIR="+dir, certFolderEnv+"="+string(exampleIssuer(t)))
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			// What this program ignores, as under nohup, the new one would too.
			heard := make(chan os.Signal, 1)
			signal.Notify(heard, sig)
			defer signal.Stop(heard)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			file, err := bufio.NewReader(out).ReadString('\n')
			if _, there := os.Stat(strings.TrimSpace(file)); err != nil || there != nil {
				t.Fatalf("no file to begin with: %q, %v, %v", file, err, there)
			}
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			_ = cmd.Wait()
			if left, err := os.ReadDir(filepath.Join(dir, "key-use")); err != nil || len(left) != 0 {
				t.Errorf("%d folders are left: %v", len(left), err)
			}
			if s, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); sig != syscall.SIGQUIT && (!ok || !s.Signaled() || s.Signal() != sig) {
				t.Errorf("it ended with %v, want the signal", cmd.ProcessState)
			}
		})
	}
}

// Under nohup the end of the terminal ends nothing, also not the folder.
func TestCertificateFolderLeavesIgnoredSignalsAlone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no signals between programs")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", `trap "" HUP; exec "$0" "$1"`, os.Args[0], certFolderRun) //nolint:gosec // this test binary itself
	cmd.Env = append(os.Environ(), "CADENZA_CONFIG_DIR="+certApp(t).ConfigDir, certFolderEnv+"="+string(exampleIssuer(t)))
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	in := bufio.NewReader(out)
	_, _ = in.ReadString('\n')
	if ignored, err := in.ReadString('\n'); ignored != "true\n" {
		t.Errorf("still ignored: %q, %v", ignored, err)
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	_ = cmd.Wait()
}

// Once the folder is gone, or could not be made, a signal does what it always
// did.
func TestSignalsAreFreeAfterTheCertificateFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no signals between programs")
	}
	for about, env := range map[string]string{"removed": certFolderGone + "=1", "not made": "CADENZA_CONFIG_DIR=" + filepath.Join(os.Args[0], "none")} {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		cmd := exec.CommandContext(ctx, os.Args[0], certFolderRun) //nolint:gosec // this test binary itself
		cmd.Env = append(os.Environ(), "CADENZA_CONFIG_DIR="+certApp(t).ConfigDir, certFolderEnv+"="+string(exampleIssuer(t)), env)
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		file, _ := bufio.NewReader(out).ReadString('\n')
		if made := file != "\n"; made != (about == "removed") {
			t.Errorf("%s: the file is %q", about, file)
		}
		_ = cmd.Process.Signal(syscall.SIGTERM)
		_ = cmd.Wait()
		if s, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || !s.Signaled() || s.Signal() != syscall.SIGTERM {
			t.Errorf("%s: it ended with %v, want the signal", about, cmd.ProcessState)
		}
		cancel()
	}
}

// holdCertFolder makes a folder, says where, and whether the end of the
// terminal is still ignored, and waits for a signal.
func holdCertFolder() {
	file, remove, err := (&App{Getenv: os.Getenv}).keyCertFile([]byte(os.Getenv(certFolderEnv)))
	if err == nil && os.Getenv(certFolderGone) != "" {
		remove()
	}
	fmt.Printf("%s\n%t\n", file, signal.Ignored(syscall.SIGHUP))
	<-time.After(30 * time.Second) // no longer, should the test be gone
	os.Exit(1)
}

func FuzzKeyIssuer(f *testing.F) {
	_, issuer, err := keytest.Issue("registry.npmjs.org", time.Now(), time.Now().Add(time.Minute))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(issuer)
	f.Add([]byte("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"))
	f.Fuzz(func(t *testing.T, given []byte) {
		out, ok := oneIssuer(given)
		if !ok {
			if out != nil {
				t.Fatal("a part of a refused certificate")
			}
			return
		}
		if again, ok := oneIssuer(out); !ok || !bytes.Equal(again, out) || bytes.Count(out, []byte("BEGIN")) != 1 {
			t.Fatalf("not one certificate: %q", out)
		}
	})
}
