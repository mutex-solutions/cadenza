//go:build unix

package cli

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper/leaf"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// impostor listens as a proxy that is itself the service, with cert. heard
// closes it, and gives what it was sent.
func impostor(t *testing.T, cert tls.Certificate) (addr string, heard func() string) {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	var mu sync.Mutex
	var all sync.WaitGroup
	var got []string
	serve := func(c net.Conn) {
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(20 * time.Second)) // a mistake must not hang the test
		in := bufio.NewReader(c)
		if _, err := http.ReadRequest(in); err != nil {
			return
		}
		_, _ = io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
		s := tls.Server(&keyConn{Conn: c, in: in, forget: func() bool { return true }}, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
		r, err := http.ReadRequest(bufio.NewReader(s))
		if err != nil {
			return // the program didn't trust it
		}
		mu.Lock()
		got = append(got, r.URL.Path+" "+r.Header.Get("Authorization"))
		mu.Unlock()
		_, _ = io.WriteString(s, "HTTP/1.1 404 Not Found\r\nConnection: close\r\nContent-Length: 0\r\n\r\n")
		_ = s.Close()
	}
	all.Go(func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			all.Go(func() { serve(c) })
		}
	})
	return "http://" + l.Addr().String(), func() string {
		l.Close()
		all.Wait()
		return strings.Join(got, ",")
	}
}

// anybodyCanMake is whether another user of the computer could put a file at
// path, where there is none now.
func anybodyCanMake(t *testing.T, path string) bool {
	t.Helper()
	for {
		i, err := os.Stat(path)
		if err == nil {
			return i.IsDir() && i.Mode()&0o002 != 0
		}
		path = filepath.Dir(path)
	}
}

// grantFor is a key for privateHost, the profile that hands its pass to npm
// there, and the certificate and issuer somebody else made for that name.
func grantFor(t *testing.T) (g *keyGrant, profile keywire.Profile, theirs tls.Certificate, theirIssuer string) {
	t.Helper()
	now := time.Now()
	issue := func() (tls.Certificate, string) {
		cert, issuer, err := leaf.Issue(privateHost, now.Add(-time.Minute), now.Add(10*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		return cert, string(issuer)
	}
	_, issuer := issue()
	theirs, theirIssuer = issue()
	profile = keywire.Profiles()[0]
	for i, name := range profile.PassEnv {
		profile.PassEnv[i] = strings.Replace(name, "registry.npmjs.org", privateHost, 1)
	}
	return &keyGrant{id: "kr_a", pass: "thepass", issuer: issuer}, profile, theirs, theirIssuer
}

// What a program leaves running keeps its environment when the command is
// over. The port of its proxy is free then, and anybody may listen there. They
// still can't read what the program sends: no authority of theirs gets to a
// place the program trusts, and without one the program refuses them. The
// folder for temporary files is here as /tmp is, for everybody to write to.
func TestNobodyElseHearsWhatStaysAfterAKey(t *testing.T) {
	for _, c := range []struct{ program, script string }{
		{"curl", `printf 'Authorization: Bearer %s\n' "$NPM_TOKEN" | curl -sS -m 20 -H @- https://` + privateHost + `/private`},
		{"npm", "npm view private dist-tags.latest --registry=https://" + privateHost + "/"},
	} {
		t.Run(c.program, func(t *testing.T) {
			_, home := startsAlone(t, c.program)
			t.Setenv("HOME", home)
			t.Setenv("npm_config_update_notifier", "false")
			t.Setenv("npm_config_fetch_retries", "0")
			certFolder(t)
			if err := os.Chmod(os.Getenv("TMPDIR"), 0o777|os.ModeSticky); err != nil { //nolint:gosec // G302: as /tmp is
				t.Fatal(err)
			}
			g, profile, theirs, theirIssuer := grantFor(t)
			handlerAt(t, aHelper())
			h := newKeyHome(t, stateServer("", ""))
			_, cmd, err := h.keyProgram([]string{"npm"}, []string{"true"})
			if err != nil {
				t.Fatal(err)
			}
			if code, err := h.runWithKey(t.Context(), g, profile, cmd, nil); code != 0 || err != nil {
				t.Fatalf("exit %d, %v", code, err)
			}
			value := func(name string) string {
				for _, line := range cmd.Env {
					if v, ok := strings.CutPrefix(line, name+"="); ok {
						return v
					}
				}
				t.Fatalf("the program has no %s", name)
				return ""
			}
			later := func() (heard, said string) { // the program, once the command is over
				addr, heardBy := impostor(t, theirs) // any port is as good as the free one
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				stays := exec.CommandContext(ctx, "sh", "-c", c.script) //nolint:gosec // G204: the scripts above
				stays.Dir = h.Cwd
				for _, line := range cmd.Env {
					stays.Env = append(stays.Env, strings.ReplaceAll(line, value("HTTPS_PROXY"), addr))
				}
				out, _ := stays.CombinedOutput()
				return heardBy(), string(out)
			}
			node, certificates := strings.TrimPrefix(value("NODE_OPTIONS"), "--require="), value("SSL_CERT_FILE")
			if anybodyCanMake(t, node) {
				writeFiles(t, filepath.Dir(node), map[string]string{filepath.Base(node): ""})
			}
			plant := func() {
				writeFiles(t, filepath.Dir(certificates), map[string]string{filepath.Base(certificates): theirIssuer})
			}
			if anybodyCanMake(t, certificates) {
				plant()
			}
			if heard, said := later(); heard != "" {
				t.Errorf("somebody else heard %q: %s", heard, said)
			}
			// With their authority in place they would hear it, so the test
			// would see it.
			plant()
			if heard, said := later(); !strings.Contains(heard, "/private Bearer thepass") {
				t.Errorf("with their authority they heard %q: %s", heard, said)
			}
		})
	}
}

// The CLI's folder is looked at before anybody is asked for a key: with one
// that somebody else could change, no program runs.
func TestAKeyNeedsAFolderOfOnesOwn(t *testing.T) {
	link := func(dir string) error { return errors.Join(os.Rename(dir, dir+"-real"), os.Symlink(dir+"-real", dir)) }
	rights := func(mode os.FileMode) func(dir string) error {
		return func(dir string) error { return os.Chmod(dir, mode) }
	}
	for about, change := range map[string]func(dir string) error{"a link": link, "for its group": rights(0o770), "for everybody": rights(0o702)} {
		for _, name := range []string{"", "key-use"} {
			certFolder(t)
			helper := aHelper()
			handlerAt(t, helper)
			h := newKeyHome(t, stateServer("waiting", "no"))
			_, err := h.keyFolder()
			dir := filepath.Join(h.ConfigDir, name)
			if err = errors.Join(err, change(dir)); err != nil {
				t.Fatal(err)
			}
			args, ran := program(t)
			code := h.key(t, args...)
			if want := "error: The folder " + dir + " is a link, somebody else's, or one others can write to"; code != 1 || ran() || !strings.HasPrefix(h.errOut.String(), want) || len(helper.ops()) != 0 {
				t.Errorf("%s, %q: exit %d, ran %t, %q, the helper heard %q", about, name, code, ran(), &h.errOut, helper.ops())
			}
			if _, _, err := h.keyCertFile(exampleIssuer(t)); err == nil {
				t.Errorf("%s, %q: the certificates are written all the same", about, name)
			}
		}
	}
}

func TestSomebodyElsesFolderIsNotOnesOwn(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the system's folder is root's own")
	}
	i, err := os.Lstat("/usr") // of root, and nobody else may write to it
	if err != nil || i.Mode().Perm()&0o022 != 0 {
		t.Skipf("%v, %v", i, err)
	}
	if onlyOurs(i) {
		t.Error("somebody else's folder is taken for one's own")
	}
}

// A killed command can't remove its folder. A later one does, once the folder
// is old and its command no longer lives.
func TestAKilledCommandsFolderGoesLater(t *testing.T) {
	a := certApp(t)
	folder, err := a.keyFolder()
	if err != nil {
		t.Fatal(err)
	}
	next := func() {
		t.Helper()
		_, remove, err := a.keyCertFile(exampleIssuer(t))
		if err != nil {
			t.Fatal(err)
		}
		remove()
	}
	there := func(path string) bool {
		_, err := os.Lstat(path)
		return err == nil
	}
	old := time.Now().Add(-keyRunAge - time.Minute)
	age := func(path string) {
		t.Helper()
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	writeFiles(t, folder, map[string]string{"npm.cjs": "", "other/file": "", keyRunPrefix + "file": "", keyRunPrefix + "new/file": ""})
	keep := []string{"npm.cjs", "other", keyRunPrefix + "file", keyRunPrefix + "new"}
	for _, name := range keep[:3] {
		age(filepath.Join(folder, name))
	}

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], certFolderRun) //nolint:gosec // this test binary itself
	cmd.Env = append(os.Environ(), "CADENZA_CONFIG_DIR="+a.ConfigDir, certFolderEnv+"="+string(exampleIssuer(t)))
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	file, _ := bufio.NewReader(out).ReadString('\n')
	file = strings.TrimSpace(file)
	age(filepath.Dir(file))
	next()
	if !there(file) {
		t.Error("the certificates of a command that lives are gone")
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if !there(file) {
		t.Fatal("the killed command left nothing, so this shows nothing")
	}
	next()
	if there(filepath.Dir(file)) {
		t.Error("the killed command's folder is still there")
	}
	for _, name := range keep {
		if !there(filepath.Join(folder, name)) {
			t.Errorf("%s is gone", name)
		}
	}
}

// Node may read its file while another command writes it: it is whole at any
// moment, because a new one takes its place. Without the file no program runs.
func TestTheFileForNodeIsAlwaysWhole(t *testing.T) {
	certFolder(t)
	handlerAt(t, aHelper())
	h := newKeyHome(t, stateServer("waiting", "no"))
	folder, err := h.keyFolder()
	if err != nil {
		t.Fatal(err)
	}
	write := func(run string) string {
		writeFiles(t, filepath.Join(folder, run), map[string]string{"lock": ""})
		file, err := keyNodeFile(filepath.Join(folder, run), npmEnv)
		if err != nil {
			t.Error(err)
		}
		return file
	}
	file := write("run-1")
	first, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	whole, _ := os.ReadFile(file)
	write("run-2")
	if second, err := os.Stat(file); err != nil || os.SameFile(first, second) {
		t.Errorf("the file was written over: %v", err)
	}
	var all sync.WaitGroup
	for _, run := range []string{"run-3", "run-4", "run-5", "run-6"} {
		all.Go(func() {
			for range 50 {
				write(run)
				if b, err := os.ReadFile(file); err != nil || string(b) != string(whole) {
					t.Errorf("half a file: %q, %v", b, err)
				}
			}
		})
	}
	all.Wait()

	if err := errors.Join(os.Remove(file), os.Mkdir(file, 0o700)); err != nil {
		t.Fatal(err)
	}
	args, ran := program(t)
	if code := h.key(t, args...); code == 0 || ran() || !strings.Contains(h.errOut.String(), "the file that hands npm its pass") {
		t.Errorf("without the file: exit %d, ran %t, %q", code, ran(), &h.errOut)
	}
}
