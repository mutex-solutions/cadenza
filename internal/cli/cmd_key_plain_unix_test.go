//go:build unix

package cli

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// listener is anybody at a port: it takes what it is sent as plain HTTP and
// answers that there is nothing. heard closes it, and gives what it was sent.
func listener(t *testing.T) (addr string, heard func() string) {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	var mu sync.Mutex
	var all sync.WaitGroup
	var got []string
	all.Go(func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			all.Go(func() {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(20 * time.Second)) // a mistake must not hang the test
				r, err := http.ReadRequest(bufio.NewReader(c))
				if err != nil {
					return
				}
				mu.Lock()
				got = append(got, r.Method+" "+r.RequestURI+" "+r.Header.Get("Authorization"))
				mu.Unlock()
				_, _ = io.WriteString(c, "HTTP/1.1 404 Not Found\r\nConnection: close\r\nContent-Length: 0\r\n\r\n")
			})
		}
	})
	return "http://" + l.Addr().String(), func() string {
		l.Close()
		all.Wait()
		return strings.Join(got, ",")
	}
}

// What a program leaves running keeps the address of its proxy when the
// command is over. The port is free then, and anybody on the computer may
// listen there. npm takes that proxy also for a registry with a plain http
// address, such as one of the person's own on this computer, and sends the
// person's own token for it there, for the listener to read. So once the
// command is over, Node must not know the proxy any more.
func TestNobodyElseHearsThePersonsOwnTokenAfterAKey(t *testing.T) {
	npm, home := startsAlone(t, "npm")
	const token = "the-persons-own-token"
	for name, value := range map[string]string{"HOME": home, "npm_config_update_notifier": "false", "npm_config_fetch_retries": "0",
		"npm_config_//plain.invalid/:_authToken": token} {
		t.Setenv(name, value)
	}
	certFolder(t)
	g, profile, _, _ := grantFor(t)
	handlerAt(t, aHelper())
	h := newKeyHome(t, stateServer("", ""))
	_, cmd, err := h.keyProgram([]string{"npm"}, []string{"true"})
	if err != nil {
		t.Fatal(err)
	}
	if code, err := h.runWithKey(t.Context(), g, profile, cmd, nil); code != 0 || err != nil {
		t.Fatalf("exit %d, %v", code, err)
	}
	proxy := ""
	for _, line := range cmd.Env {
		if v, ok := strings.CutPrefix(line, "HTTPS_PROXY="); ok {
			proxy = v
		}
	}
	later := func(keep func(line string) bool) (heard, said string) { // the program, once the command is over
		addr, heardBy := listener(t) // any port is as good as the free one
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		stays := exec.CommandContext(ctx, npm, "view", "private", "dist-tags.latest", "--registry=http://plain.invalid/")
		stays.Dir = h.Cwd
		for _, line := range cmd.Env {
			if keep(line) {
				stays.Env = append(stays.Env, strings.ReplaceAll(line, proxy, addr))
			}
		}
		out, _ := stays.CombinedOutput()
		return heardBy(), string(out)
	}
	// Without the file Node runs first they hear it, so the test would see it.
	if heard, said := later(func(line string) bool { return !strings.HasPrefix(line, "NODE_OPTIONS=") }); proxy == "" || !strings.Contains(heard, token) {
		t.Fatalf("without the file for Node they heard %q through %q: %s", heard, proxy, said)
	}
	if heard, _ := later(func(string) bool { return true }); strings.Contains(heard, token) {
		t.Errorf("somebody else heard %q", heard)
	}
}
