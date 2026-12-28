//go:build unix

package cli

import (
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The whole command, as a shell starts it once it is connected: it ends with
// the program's own exit code, and says nothing but its one line.
func TestKeyUseStartedAsACommandEndsAsTheProgramDid(t *testing.T) {
	for script, want := range map[string]int{"exit 0": 0, "exit 7": 7} {
		certFolder(t)
		handlerAt(t, aHelper())
		h := newKeyHome(t, stateServer("waiting", "no"))
		if code := h.Run(append([]string{"key"}, useSh(script)...)); code != want || h.errOut.String() != keyWaits+"key not used\n" {
			t.Errorf("%s: exit %d, want %d: %q", script, code, want, &h.errOut)
		}
	}
}

// Without a key the whole command ends with 3 and its one line.
func TestKeyUseStartedAsACommandSaysNoKey(t *testing.T) {
	helper := aHelper()
	helper.say["wait"] = keywire.Reply{Why: "refused"}
	handlerAt(t, helper)
	h := newKeyHome(t, stateServer("waiting", "no"))
	args, ran := program(t)
	if code := h.Run(append([]string{"key"}, args...)); code != spec.ExitNotAllowed || h.errOut.String() != keyWaits+"no key: refused\n" || ran() {
		t.Errorf("exit %d, want %d: %q, ran %t", code, spec.ExitNotAllowed, &h.errOut, ran())
	}
}

// A text of exactly 200 bytes is still asked with.
func TestKeyUseTakesATextOfTwoHundredBytes(t *testing.T) {
	certFolder(t)
	helper := aHelper()
	handlerAt(t, helper)
	h := newKeyHome(t, stateServer("waiting", "no"))
	why := strings.Repeat("a", keySaysSize)
	if code := h.key(t, "use", "npm", "--why", why, "--", "true"); code != 0 {
		t.Fatalf("exit %d: %s", code, &h.errOut)
	}
	helper.mu.Lock()
	defer helper.mu.Unlock()
	if i := slices.IndexFunc(helper.asked, func(m keywire.Control) bool { return m.Op == "ask" }); i < 0 || helper.asked[i].SaysWhy != why {
		t.Errorf("the helper was not asked with the whole text: %+v", helper.asked)
	}
}

// The whole command line ends as the program did, or with "no key", and says
// nothing beside the one line.
func TestTheCommandLineEndsAsTheProgramDid(t *testing.T) {
	for about, c := range map[string]struct {
		wait   *keywire.Reply
		script string
		code   int
		errOut string
	}{
		"the program fails":     {nil, "exit 7", 7, "key not used\n"},
		"the program succeeds":  {nil, "exit 0", 0, "key not used\n"},
		"the person refuses it": {&keywire.Reply{Why: "refused"}, "exit 0", spec.ExitNotAllowed, "no key: refused\n"},
	} {
		certFolder(t)
		helper := aHelper()
		if c.wait != nil {
			helper.say["wait"] = *c.wait
		}
		handlerAt(t, helper)
		h := newKeyHome(t, stateServer("waiting", "no"))
		if code := h.Run(append([]string{"key"}, useSh(c.script)...)); code != c.code || h.errOut.String() != keyWaits+c.errOut {
			t.Errorf("%s: exit %d, want %d; said %q, want %q", about, code, c.code, &h.errOut, c.errOut)
		}
	}
}

// help before the command shows the help: nobody is asked, nothing is paired
// and no program runs.
func TestHelpBeforeTheKeyCommandOnlyShowsHelp(t *testing.T) {
	use, ran := program(t)
	for _, args := range [][]string{{"help", "key"}, {"help", "key", "pair"}, append([]string{"help", "key"}, use...), {"--json", "help", "key", "status"}} {
		certFolder(t)
		helper := aHelper()
		handlerAt(t, helper)
		h := newKeyHome(t, stateServer("waiting", "no"))
		if code := h.Run(args); code != 0 || h.out.String() != keyHelp || h.errOut.Len() != 0 || ran() || len(helper.ops()) != 0 {
			t.Errorf("%q: exit %d, said %q, %q, ran %t, the helper heard %q", args, code, &h.out, &h.errOut, ran(), helper.ops())
		}
	}
}

// A signal between the key and the start of the program ends the command as a
// signal does, whatever else failed at that moment.
func TestASignalBeforeTheProgramStartsIsNoError(t *testing.T) {
	keepAlive(syscall.SIGTERM)
	roots := filepath.Join(t.TempDir(), "roots")
	if err := syscall.Mkfifo(roots, 0o600); err != nil {
		t.Fatal(err)
	}
	left := certFolder(t, roots)
	helper := aHelper()
	handlerAt(t, helper)
	h := newKeyHome(t, stateServer("waiting", "no"))
	sent := make(chan error, 1)
	go func() {
		f, err := os.OpenFile(roots, os.O_WRONLY, 0) // opens once the command reads the roots
		if err != nil {
			sent <- err
			return
		}
		defer f.Close()
		heard := make(chan os.Signal, 1)
		signal.Notify(heard, syscall.SIGTERM)
		err = syscall.Kill(os.Getpid(), syscall.SIGTERM)
		<-heard
		signal.Stop(heard)                           // returns when everybody who listens has it
		_, _ = f.Write(make([]byte, keyRootsSize+1)) // too many, so the command fails
		sent <- err
	}()
	args, ran := program(t)
	code := h.Run(append([]string{"key"}, args...))
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	if want := keySignalled + int(syscall.SIGTERM); code != want || h.errOut.String() != keyWaits+"key not used\n" || ran() || left() != 0 {
		t.Errorf("exit %d, want %d: %q, ran %t, %d folders left", code, want, &h.errOut, ran(), left())
	}
	helper.left(t)
}
