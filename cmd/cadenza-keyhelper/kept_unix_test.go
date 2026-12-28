//go:build unix

package main

import (
	"fmt"
	"os"
	"regexp"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// On a Mac Go passes over SSL_CERT_FILE, so the trial has a way of its own to
// trust the made-up authority. The real certificates of a system are no help.
func TestTheTrialTrustsItsAuthorityOnEverySystem(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	c.start("unset SSL_CERT_FILE SSL_CERT_DIR")
	c.pair()
	l, id := c.ask()
	c.server.send(id, theKey)
	_ = l.SetDeadline(time.Now().Add(5 * time.Second))
	if r, err := l.do(keywire.Control{Op: "wait", ID: id}); err != nil || !r.OK {
		t.Errorf("no key without SSL_CERT_FILE: %q, %v", r.Why, err)
	}
}

// Whoever stands between the helper and the server hears nothing and gives no
// leave.
func TestAServerNobodyVouchesForHearsNothing(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	c.write("authority.pem", string(newAuthority(t).pem)) // another one than the server's
	c.start()
	c.pair()
	l, id := c.ask()
	c.server.send(id, theKey)
	_ = l.SetDeadline(time.Now().Add(3 * time.Second))
	if r, err := l.do(keywire.Control{Op: "wait", ID: id}); err == nil {
		t.Errorf("the wait got %+v", r)
	}
	if r := c.server.row(id); r.state != "sent" {
		t.Errorf("the server heard a check: %s", r.state)
	}
}

// lockedKB is how much memory the helper has locked, as Linux tells anybody.
func (c *computer) lockedKB() string {
	c.t.Helper()
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", c.helper.Process.Pid))
	found := regexp.MustCompile(`VmLck:\s+(\d+) kB`).FindSubmatch(b)
	if err != nil || found == nil {
		c.t.Fatalf("the status says nothing of locked memory; %v", err)
	}
	return string(found[1])
}

func TestTheKeyLiesInLockedMemoryUntilTheEnd(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("only Linux says how much is locked")
	}
	c := started(t)
	if n := c.lockedKB(); n != "0" {
		t.Errorf("%s KiB are locked before there is a key", n)
	}
	g := c.live()
	if c.lockedKB() == "0" {
		t.Error("the key is in memory that isn't locked")
	}
	g.end()
	if n := c.lockedKB(); n != "0" {
		t.Errorf("%s KiB are locked after the end", n)
	}
}

// The file that names the user is a pipe here, so the helper stands still at
// the first thing it reads. It has to be shut by then.
func TestTheHelperIsShutBeforeItReadsAnything(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || os.Getuid() == 0 {
		t.Skip("the system has no such mark, or root sees everything")
	}
	c := newComputer(t)
	if err := os.Remove(c.at("allowed")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(c.at("allowed"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.start()
	var w *os.File
	eventually(t, "the helper reads who may ask", func() (reads bool) {
		var err error
		w, err = os.OpenFile(c.at("allowed"), os.O_WRONLY|syscall.O_NONBLOCK, 0) // refused until somebody reads
		return err == nil
	})
	if f, err := os.Open(fmt.Sprintf("/proc/%d/environ", c.helper.Process.Pid)); err == nil {
		f.Close()
		t.Error("the helper reads who may ask before it is shut")
	}
	if _, err := fmt.Fprintf(w, "dana %d\n", os.Getuid()); err != nil {
		t.Error(err)
	}
	w.Close()
	if r := c.must(c.dial(), keywire.Control{Op: "hello"}); !r.OK {
		t.Errorf("hello: %+v", r)
	}
}

// Go answers a SIGQUIT nobody handles with the processor's registers. The
// helper never lets it, not even while it is already ending.
func TestALaterSIGQUITPrintsNothing(t *testing.T) {
	t.Parallel()
	c := started(t)
	g := c.live()
	c.server.fallSilent()
	if err := c.helper.Process.Signal(syscall.SIGQUIT); err != nil {
		t.Fatal(err)
	}
	if err := <-reads(g.line); err == nil { // it is ending now
		t.Error("the connection is still open")
	}
	eventually(t, "the end", func() bool { return c.helper.Process.Signal(syscall.SIGQUIT) != nil })
	if code := c.over(); code != 0 { // it looks at what was said
		t.Errorf("exit %d", code)
	}
}
