//go:build linux || darwin

package cli

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// openKeys has the server list keys of the session as in use, one for each name.
func openKeys(f *keyFixture, names ...string) (ids []string) {
	f.Lock()
	defer f.Unlock()
	f.open, f.ended = nil, nil
	for _, name := range names {
		g := w.Grant{ID: kernel.NewID("kr"), Name: name, State: w.Live, Until: time.Now().Unix() + 900}
		f.open, ids = append(f.open, g), append(ids, g.ID)
	}
	return ids
}

// lives has the lock of a key's name, as its helper does.
func lives(t *testing.T, dir, name string) {
	t.Helper()
	locks, err := filepath.Glob(filepath.Join(dir, "agents", "*"))
	must(t, err)
	if len(locks) != 1 {
		t.Fatalf("folders of this computer: %q", locks)
	}
	lock, err := lockKey(filepath.Join(locks[0], keyHash("agent", "thread", name)))
	if err != nil || lock == nil {
		t.Fatalf("no lock for %s: %v", name, err)
	}
	t.Cleanup(func() { _ = lock.Close() })
}

// A key whose helper died is in use for nobody. The session's next command says
// so, whatever name it asks for, and leaves alone what still has a helper.
func TestKeyOfADeadHelperEndsWithACommandOfAnotherName(t *testing.T) {
	f, run, dir := newKeyRunner(t)
	lives(t, dir, "LIVES")
	for _, c := range []struct {
		code int
		args []string
	}{
		{0, []string{"use", "NEW", "--why", "read", "--", emptyProgram}},
		{3, []string{"run", "NEVER", "--", emptyProgram}},
		{3, []string{"use", "LIVES", "--why", "read", "--", emptyProgram}},
	} {
		ids := openKeys(f, "OLD", "LIVES", "OLDER")
		run(c.code, c.args...)
		f.Lock()
		if want := []string{ids[0], ids[2]}; !slices.Equal(f.ended, want) || len(f.open) != 1 {
			t.Errorf("%s %s: ended %q, want %q", c.args[0], c.args[1], f.ended, want)
		}
		f.Unlock()
	}
}

// Twenty of them hold a command up no longer than one did, also where the server
// takes no end.
func TestKeysOfDeadHelpersHoldNoCommandUp(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	names := make([]string, 20)
	for i := range names {
		names[i] = fmt.Sprintf("OLD%d", i)
	}
	took := func(names ...string) time.Duration {
		openKeys(f, names...)
		began := time.Now()
		run(0, "use", "NEW", "--why", "read", "--", emptyProgram)
		return time.Since(began)
	}
	none, twenty := took(), took(names...)
	f.Lock()
	if len(f.ended) != 20 {
		t.Errorf("ended %d of 20", len(f.ended))
	}
	calls := 0
	f.instead = func(op string, out http.ResponseWriter) bool {
		if op == w.OpEnd {
			calls++
			out.WriteHeader(http.StatusServiceUnavailable)
		}
		return op == w.OpEnd
	}
	f.Unlock()
	away := took(names...)
	f.Lock()
	defer f.Unlock()
	t.Logf("none %s, twenty %s, twenty and no answer %s with %d calls", none, twenty, away, calls)
	if away > none+brieflyLate+3*time.Second || calls == 0 || calls > 5 {
		t.Errorf("held up for %s by %d calls", away, calls)
	}
}

// Commands that start at the same moment look at each other's names. None finds
// its own taken by that, and no key that has a helper ends.
func TestKeyCommandsAtTheSameMomentLeaveEachOtherAlone(t *testing.T) {
	f, run, dir := newKeyRunner(t)
	lives(t, dir, "LIVES")
	ids := openKeys(f, "LIVES", "A", "B", "C", "D")
	said := make([]string, 4)
	var all sync.WaitGroup
	for i, name := range []string{"A", "B", "C", "D"} {
		all.Go(func() { said[i] = run(3, "run", name, "--", emptyProgram) })
	}
	all.Wait()
	f.Lock()
	defer f.Unlock()
	if slices.Contains(f.ended, ids[0]) || len(f.open) != 1 {
		t.Errorf("ended %q of %q", f.ended, ids)
	}
	for _, s := range said {
		if strings.Contains(s, "busy") {
			t.Errorf("a name nobody has: %q", s)
		}
	}
}

// Whoever only looks at a name doesn't take it.
func TestKeyNameThatIsLookedAtIsFree(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s")
	looks, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	must(t, err)
	must(t, unix.Flock(int(looks.Fd()), unix.LOCK_SH))
	time.AfterFunc(50*time.Millisecond, func() { _ = looks.Close() })
	lock, err := lockKey(path)
	if err != nil || lock == nil {
		t.Fatalf("taken by a look: %v", err)
	}
	_ = lock.Close()
}
