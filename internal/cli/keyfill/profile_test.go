//go:build linux || darwin

package keyfill

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func there(path string) bool { _, err := os.Lstat(path); return err == nil }

func over(context.Context, time.Duration) error { return nil }

func writePort(t *testing.T, dir, port string) {
	t.Helper()
	check(t, os.WriteFile(filepath.Join(dir, "DevToolsActivePort"), []byte(port+"\n/devtools/browser/x"), 0o600))
}

// madeProfile is a folder of cadenza's own, with a file of a browser that ran
// at port. Nobody listens at port 1: that browser has ended.
func madeProfile(t *testing.T, state, port string) string {
	t.Helper()
	dir, err := NewProfile(state)
	check(t, err)
	check(t, os.MkdirAll(filepath.Join(dir, "Default", "Cache"), 0o700))
	check(t, os.WriteFile(filepath.Join(dir, "Default", "Login Data"), []byte("typed"), 0o600))
	writePort(t, dir, port)
	return dir
}

func opened(t *testing.T, state, dir string) *Profile {
	t.Helper()
	_, p := OpenProfile(state, dir)
	if p == nil {
		t.Fatalf("%s: not a folder of cadenza's", dir)
	}
	return p
}

// precious is a private folder of the user's, and says at the end of the test
// that nothing of it went.
func precious(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	file := filepath.Join(dir, "id")
	check(t, os.Mkdir(dir, 0o700))
	check(t, os.WriteFile(file, []byte("kept"), 0o600))
	writePort(t, dir, "1")
	t.Cleanup(func() {
		if b, err := os.ReadFile(file); err != nil || string(b) != "kept" || !there(filepath.Join(dir, "DevToolsActivePort")) {
			t.Errorf("something of the user's folder %s is gone: %v", name, err)
		}
	})
	return dir
}

func TestAProfileGoesWhenItsBrowserEnds(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	check(t, err)
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	state := t.TempDir()
	dir := madeProfile(t, state, port)
	info, err := os.Stat(dir)
	check(t, err)
	if info.Mode().Perm() != 0o700 || filepath.Dir(filepath.Dir(dir)) != state {
		t.Errorf("made %s, %s", dir, info.Mode())
	}
	first, second := opened(t, state, dir), opened(t, state, dir+"/")
	if first.port != port {
		t.Errorf("port %q", first.port)
	}
	pauses := 0
	gone := first.RemoveAfter(t.Context(), func(context.Context, time.Duration) error {
		switch pauses++; pauses {
		case 3:
			if !there(filepath.Join(dir, "Default")) {
				t.Error("emptied while the browser ran")
			}
			_ = l.Close()
		case 6: // the browser's last words
			check(t, os.WriteFile(filepath.Join(dir, "last"), nil, 0o600))
		}
		return nil
	})
	if !gone || there(dir) || there(dir+madeSuffix) {
		t.Errorf("said gone %t, and there is %t", gone, there(dir))
	}
	if !second.RemoveAfter(t.Context(), over) {
		t.Error("the second says that something was kept")
	}
}

// A folder that somebody names is used, and never removed, wherever it lies.
func TestOnlyWhatCadenzaMadeIsRemoved(t *testing.T) {
	state, other := t.TempDir(), t.TempDir()
	home := filepath.Join(state, profilesFolder)
	made := madeProfile(t, state, "1")
	elsewhere := madeProfile(t, other, "1")
	plain := precious(t, "profile")
	t.Setenv("TMPDIR", filepath.Dir(plain))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Dir(plain))
	link := filepath.Join(home, strings.Repeat("a", 32))
	check(t, os.Symlink(plain, link))
	moved := filepath.Join(home, strings.Repeat("b", 32)) // under a good name, but not made
	check(t, os.Mkdir(moved, 0o700))
	writePort(t, moved, "1")
	check(t, os.WriteFile(moved+madeSuffix, []byte("1 2\n"), 0o600))
	namesake := precious(t, filepath.Base(made))
	for _, dir := range []string{plain, elsewhere, link, moved, namesake, home + "/../" + filepath.Base(plain), made + "/Default"} {
		if _, p := OpenProfile(state, dir); p != nil {
			t.Errorf("%s would be removed", dir)
		}
	}
	if port, _ := OpenProfile(state, plain); port != "1" {
		t.Errorf("the port of a named folder: %q", port)
	}
	if port, p := OpenProfile(state, filepath.Join(other, "none")); port != "" || p != nil {
		t.Error("no browser runs without a folder")
	}
	opened(t, state, made).RemoveAfter(t.Context(), over)
	if there(made) || !there(elsewhere) || !there(moved) {
		t.Error("not only what was made is gone")
	}
}

// The folder around them is cadenza's own too: a link there makes and removes
// nothing.
func TestNoFolderIsMadeBehindALink(t *testing.T) {
	state, victim := t.TempDir(), precious(t, "x")
	check(t, os.Symlink(victim, filepath.Join(state, profilesFolder)))
	if dir, err := NewProfile(state); err == nil {
		t.Errorf("made %s", dir)
	}
	name := strings.Repeat("c", 32)
	inside := filepath.Join(victim, name)
	check(t, os.Mkdir(inside, 0o700))
	writePort(t, inside, "1")
	info, err := os.Stat(inside)
	check(t, err)
	st := info.Sys().(*syscall.Stat_t)
	check(t, os.WriteFile(inside+madeSuffix, []byte(fmt.Sprintf("%d %d\n", st.Dev, st.Ino)), 0o600))
	if _, p := OpenProfile(state, filepath.Join(state, profilesFolder, name)); p != nil {
		t.Error("what lies behind a link would be removed")
	}
	SweepProfiles(t.Context(), state)
	if !there(inside) {
		t.Error("what lies behind a link is gone")
	}
}

// A path that means one folder to one reader and another to the next.
func TestDotsAfterALinkRemoveNothingElse(t *testing.T) {
	state := t.TempDir()
	made := madeProfile(t, state, "1")
	name := filepath.Base(made)
	victim := precious(t, name)
	link := filepath.Join(state, profilesFolder, "link")
	check(t, os.Symlink(victim, link))
	if _, p := OpenProfile(state, link+"/../"+name); p != nil {
		p.Close()
		t.Error("opened the cleaned name instead of the supplied folder")
	}
	if !there(victim) {
		t.Error("the folder behind the link is gone")
	}
}

// Links put in the place of the folder, of the one around it and into it, while
// the browser runs.
func TestLinksPutInLaterLeadNowhere(t *testing.T) {
	for _, place := range []string{"the folder", "the folder around it", "inside", "a folder inside"} {
		t.Run(place, func(t *testing.T) {
			state := t.TempDir()
			dir := madeProfile(t, state, "1")
			victim := precious(t, filepath.Base(dir))
			p := opened(t, state, dir)
			once := false
			gone := p.RemoveAfter(t.Context(), func(context.Context, time.Duration) error {
				if once {
					return nil
				}
				once = true
				switch place {
				case "the folder":
					check(t, os.Rename(dir, dir+"-aside"))
					check(t, os.Symlink(victim, dir))
				case "the folder around it":
					check(t, os.Rename(filepath.Dir(dir), filepath.Dir(dir)+"-aside"))
					check(t, os.Symlink(filepath.Dir(victim), filepath.Dir(dir)))
				case "inside":
					check(t, os.Symlink(victim, filepath.Join(dir, "out")))
				case "a folder inside":
					check(t, os.RemoveAll(filepath.Join(dir, "Default")))
					check(t, os.Symlink(victim, filepath.Join(dir, "Default")))
				}
				return nil
			})
			if gone != (place != "the folder") || there(filepath.Join(dir+"-aside", "Default")) {
				t.Error("what was filled in is still there")
			}
		})
	}
}

// What can be reached through the held folder goes, whatever became of its
// name or its rights. What can't is said.
func TestAProfileMovedLockedOrShutIsEmptied(t *testing.T) {
	for name, do := range map[string]func(dir string){
		"moved, with another in its place": func(dir string) {
			check(t, os.Rename(dir, dir+"-kept"))
			check(t, os.Mkdir(dir, 0o700))
		},
		"locked": func(dir string) {
			for _, name := range []string{dir, dir + madeSuffix} {
				f, err := os.Open(name)
				check(t, err)
				t.Cleanup(func() { _ = f.Close() })
				_ = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
			}
		},
		"shut":        func(dir string) { check(t, os.Chmod(dir, 0)) },
		"shut inside": func(dir string) { check(t, os.Chmod(filepath.Join(dir, "Default"), 0)) },
	} {
		t.Run(name, func(t *testing.T) {
			state := t.TempDir()
			dir := madeProfile(t, state, "1")
			p := opened(t, state, dir)
			do(dir)
			if p.RemoveAfter(t.Context(), over) == strings.HasPrefix(name, "moved") {
				t.Error("wrong removal report")
			}
			for _, at := range []string{dir, dir + "-kept"} {
				_ = os.Chmod(at, 0o700) //nolint:gosec // to look into it
				if there(filepath.Join(at, "Default")) {
					t.Errorf("%s has its files", at)
				}
			}
		})
	}
	t.Run("too deep", func(t *testing.T) {
		state := t.TempDir()
		dir := madeProfile(t, state, "1")
		check(t, os.MkdirAll(filepath.Join(dir, strings.Repeat("d/", maxDepth+2)), 0o700))
		if opened(t, state, dir).RemoveAfter(t.Context(), over) || there(filepath.Join(dir, "Default")) {
			t.Error("a rest that stayed isn't said, or the others stayed too")
		}
	})
	t.Run("the browser never ends", func(t *testing.T) {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		check(t, err)
		defer l.Close()
		_, port, _ := net.SplitHostPort(l.Addr().String())
		state := t.TempDir()
		dir := madeProfile(t, state, port)
		waited := time.Duration(0)
		gone := opened(t, state, dir).RemoveAfter(t.Context(), func(_ context.Context, d time.Duration) error {
			waited += time.Hour
			return map[bool]error{true: context.Canceled}[waited > 5*time.Hour]
		})
		if gone || !there(dir) {
			t.Error("removed under a browser that runs")
		}
	})
}

// After a helper was ended, the next start removes what nobody uses.
func TestWhatNobodyUsesIsSwept(t *testing.T) {
	browser := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"webSocketDebuggerUrl":"ws://`+r.Host+`/devtools/browser/x"}`) //nolint:gosec // to this test only
	}))
	defer browser.Close()
	_, port, _ := net.SplitHostPort(browser.Listener.Addr().String())
	state := t.TempDir()
	ended, running, used := madeProfile(t, state, "1"), madeProfile(t, state, port), madeProfile(t, state, "1")
	fresh, err := NewProfile(state)
	check(t, err)
	old, err := NewProfile(state)
	check(t, err)
	check(t, os.Chtimes(old+madeSuffix, time.Now(), time.Now().Add(-2*unusedFor)))
	victim := precious(t, "x")
	swapped := madeProfile(t, state, "1")
	check(t, os.RemoveAll(swapped))
	check(t, os.Symlink(victim, swapped))
	holder := opened(t, state, used)
	defer holder.Close()
	// One browser takes the call and says nothing, and another program has the port of one that ended.
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	check(t, err)
	defer silent.Close()
	other := httptest.NewServer(http.NotFoundHandler())
	defer other.Close()
	_, silentPort, _ := net.SplitHostPort(silent.Addr().String())
	_, otherPort, _ := net.SplitHostPort(other.Listener.Addr().String())
	quiet, taken := madeProfile(t, state, silentPort), madeProfile(t, state, otherPort)
	SweepProfiles(t.Context(), state)
	for name, want := range map[string]bool{ended: false, running: true, used: true, fresh: true, old: false, quiet: true, taken: false} {
		if there(name) != want {
			t.Errorf("%s: there %t, want %t", name, !want, want)
		}
	}
	SweepProfiles(t.Context(), filepath.Join(state, "none"))
}

// The folder has to be the one of the browser that answers at its port.
func TestAProfileBelongsToTheBrowserThatSaysSo(t *testing.T) {
	browser := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"webSocketDebuggerUrl":"ws://`+r.Host+`/devtools/browser/x"}`) //nolint:gosec // to this test only
	}))
	defer browser.Close()
	_, port, _ := net.SplitHostPort(browser.Listener.Addr().String())
	state := t.TempDir()
	for name, want := range map[string]bool{"x": true, "y": false} {
		dir := madeProfile(t, state, port)
		check(t, os.WriteFile(filepath.Join(dir, "DevToolsActivePort"), []byte(port+"\n/devtools/browser/"+name), 0o600))
		p := opened(t, state, dir)
		if p.InUse(t.Context()) != want {
			t.Errorf("the browser %s: want %t", name, want)
		}
		p.Close()
	}
	p := opened(t, state, madeProfile(t, state, "1"))
	defer p.Close()
	if p.InUse(t.Context()) {
		t.Error("nobody answers, and it is in use")
	}
}

// The port in a folder is a number: nothing else that stands there becomes a
// part of an address.
func TestThePortOfAProfileIsANumber(t *testing.T) {
	asked := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { asked <- r.URL.String() }))
	defer server.Close()
	host := server.Listener.Addr().String()
	state := t.TempDir()
	for _, port := range []string{"1@" + host + "/elsewhere#", "0", "65536", "080", "+80", "", "80/x"} {
		dir := madeProfile(t, state, port)
		if got, p := OpenProfile(state, dir); got != "" || p != nil {
			t.Errorf("%q is taken for a port", port)
		}
	}
	SweepProfiles(t.Context(), state)
	select {
	case at := <-asked:
		t.Errorf("asked at %s", at)
	default:
	}
	if got, p := OpenProfile(state, madeProfile(t, state, "8080\r")); got != "8080" || p == nil {
		t.Errorf("read %q", got)
	} else {
		p.Close()
	}
}

// A real browser writes to its profile until its very end.
func TestChromiumLeavesNoProfile(t *testing.T) {
	binary := chromium(t)
	state := t.TempDir()
	dir, err := NewProfile(state)
	check(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "--headless", "--disable-background-networking", "--no-first-run", "--user-data-dir="+dir, "--remote-debugging-port=0", "about:blank")
	stderr, err := cmd.StderrPipe()
	check(t, err)
	check(t, cmd.Start())
	port := debugPort(t, stderr)
	got, p := OpenProfile(state, dir)
	for p == nil && ctx.Err() == nil { // it says its port before it writes it down
		<-time.After(10 * time.Millisecond)
		got, p = OpenProfile(state, dir)
	}
	if got != port || p == nil || p.ended() || !p.InUse(ctx) {
		t.Errorf("port %q, want %q, profile %v", got, port, p)
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	if p != nil && !p.RemoveAfter(ctx, func(ctx context.Context, d time.Duration) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
			return nil
		}
	}) {
		t.Error("said to be there still")
	}
	_ = cmd.Wait()
	if there(dir) {
		t.Error("the profile is still there")
	}
}

func TestProfileReportsMissingContents(t *testing.T) {
	for _, part := range []string{"Default", "Default/Login Data"} {
		state := t.TempDir()
		dir := madeProfile(t, state, "1")
		p := opened(t, state, dir)
		check(t, os.Rename(filepath.Join(dir, part), filepath.Join(state, "aside")))
		if p.remove() {
			t.Errorf("reported removed after %s moved", part)
		}
		if there(dir) {
			t.Error("did not clean up what remained")
		}
		p.Close()
	}
}

// openFiles counts this program's own.
func openFiles(t *testing.T) int {
	t.Helper()
	files, err := os.ReadDir("/dev/fd")
	check(t, err)
	// The runtime can open sockets and pipes of its own during a test.
	count := 0
	for _, file := range files {
		n, err := strconv.Atoi(file.Name())
		var st syscall.Stat_t
		if err == nil && syscall.Fstat(n, &st) == nil {
			switch st.Mode & syscall.S_IFMT {
			case syscall.S_IFDIR, syscall.S_IFREG, syscall.S_IFLNK:
				count++
			}
		}
	}
	return count
}

// profileWithFiles counts the port, login data and browser link already there.
func profileWithFiles(n int) func(*testing.T, string) {
	return func(t *testing.T, dir string) {
		for i := range n - 3 {
			name := filepath.Join(dir, "Default", "Cache", fmt.Sprint(i))
			check(t, os.WriteFile(name, []byte("typed"), 0o600))
		}
	}
}

// What a browser does with its files says nothing about what is left. A file
// that still has a name outside does.
func TestAProfileIsKeptOnlyIfAFileOfItIs(t *testing.T) {
	login := filepath.Join("Default", "Login Data")
	write := func(t *testing.T, name string) { check(t, os.WriteFile(name, []byte("typed"), 0o600)) }
	for name, c := range map[string]struct {
		before, during func(t *testing.T, dir string)
		kept           bool
	}{
		"nothing changed": {},
		"a file replaced by a new one": {during: func(t *testing.T, dir string) {
			write(t, filepath.Join(dir, "new"))
			check(t, os.Rename(filepath.Join(dir, "new"), filepath.Join(dir, login)))
		}},
		"files and folders removed": {during: func(t *testing.T, dir string) { check(t, os.RemoveAll(filepath.Join(dir, "Default"))) }},
		"a link replaced": {during: func(t *testing.T, dir string) {
			check(t, os.Remove(filepath.Join(dir, "SingletonLock")))
			check(t, os.Symlink("elsewhere", filepath.Join(dir, "SingletonLock")))
		}},
		"new files, some of them gone": {during: func(t *testing.T, dir string) {
			write(t, filepath.Join(dir, "journal"))
			write(t, filepath.Join(dir, "short"))
			check(t, os.Remove(filepath.Join(dir, "short")))
		}},
		"moved within": {during: func(t *testing.T, dir string) {
			check(t, os.Rename(filepath.Join(dir, login), filepath.Join(dir, "elsewhere")))
		}},
		"two names within": {before: func(t *testing.T, dir string) {
			check(t, os.Link(filepath.Join(dir, login), filepath.Join(dir, "second")))
		}},
		"as many as is held": {before: profileWithFiles(1000)},
		"two names within at the limit": {before: func(t *testing.T, dir string) {
			profileWithFiles(999)(t, dir)
			check(t, os.Link(filepath.Join(dir, login), filepath.Join(dir, "second")))
		}},
		"one more than that": {before: profileWithFiles(1001), kept: true},
		"a file moved out": {during: func(t *testing.T, dir string) {
			check(t, os.Rename(filepath.Join(dir, login), filepath.Join(t.TempDir(), "x")))
		}, kept: true},
		"a folder moved out": {during: func(t *testing.T, dir string) {
			check(t, os.Rename(filepath.Join(dir, "Default"), filepath.Join(t.TempDir(), "x")))
		}, kept: true},
		"a name outside from before": {before: func(t *testing.T, dir string) {
			check(t, os.Link(filepath.Join(dir, login), filepath.Join(t.TempDir(), "x")))
		}, kept: true},
		"a name outside from meanwhile": {during: func(t *testing.T, dir string) {
			check(t, os.Link(filepath.Join(dir, login), filepath.Join(t.TempDir(), "x")))
		}, kept: true},
		"a name outside of a new file": {during: func(t *testing.T, dir string) {
			write(t, filepath.Join(dir, "new"))
			check(t, os.Link(filepath.Join(dir, "new"), filepath.Join(t.TempDir(), "x")))
		}, kept: true},
	} {
		t.Run(name, func(t *testing.T) {
			state := t.TempDir()
			dir := madeProfile(t, state, "1")
			check(t, os.Symlink("nowhere", filepath.Join(dir, "SingletonLock")))
			if c.before != nil {
				c.before(t, dir)
			}
			had := openFiles(t)
			p := opened(t, state, dir)
			once := false
			gone := p.RemoveAfter(t.Context(), func(context.Context, time.Duration) error {
				if !once && c.during != nil {
					c.during(t, dir)
				}
				once = true
				return nil
			})
			if gone == c.kept || there(dir) {
				t.Errorf("said gone %t, and the folder is there: %t", gone, there(dir))
			}
			if has := openFiles(t); has != had {
				t.Errorf("%d files open, %d before", has, had)
			}
		})
	}
}

// Two helpers may fill one browser, first the password and then the code. The
// one that comes second finds nothing to remove, and nothing was kept.
func TestAProfileThatAnotherHelperRemovedIsGone(t *testing.T) {
	for name, c := range map[string]struct {
		meanwhile func(t *testing.T, dir string)
		gone      bool
	}{
		"removed": {gone: true},
		"moved away": {meanwhile: func(t *testing.T, dir string) {
			check(t, os.Rename(dir, filepath.Join(t.TempDir(), "x")))
		}},
		"a file kept": {meanwhile: func(t *testing.T, dir string) {
			check(t, os.Link(filepath.Join(dir, "Default", "Login Data"), filepath.Join(t.TempDir(), "x")))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			state := t.TempDir()
			dir := madeProfile(t, state, "1")
			first, second := opened(t, state, dir), opened(t, state, dir)
			if c.meanwhile != nil {
				c.meanwhile(t, dir)
			}
			if got := first.RemoveAfter(t.Context(), over); got != c.gone {
				t.Errorf("the first says %t", got)
			}
			if got := second.RemoveAfter(t.Context(), over); got != c.gone {
				t.Errorf("the second says %t", got)
			}
		})
	}
}

// Whatever ends the wait, nothing of the folder stays open.
func TestAProfileIsLetGoOf(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	check(t, err)
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	state := t.TempDir()
	dir := madeProfile(t, state, port)
	had := openFiles(t)
	if opened(t, state, dir).RemoveAfter(t.Context(), func(context.Context, time.Duration) error { return context.Canceled }) {
		t.Error("removed under a browser that runs")
	}
	if has := openFiles(t); has != had {
		t.Errorf("stopped: %d files open, %d before", has, had)
	}
	opened(t, state, dir).Close()
	if has := openFiles(t); has != had {
		t.Errorf("not used: %d files open, %d before", has, had)
	}
}

// An ordinary fill, with a real browser and a made-up password, leaves nothing
// and says so. For ten in a row, on Linux or a Mac:
// CADENZA_TEST_CHROMIUM=<the browser's program> go test ./internal/cli/keyfill -run TestAnOrdinaryFillLeavesNoProfile -count=10 -v
func TestAnOrdinaryFillLeavesNoProfile(t *testing.T) {
	binary := chromium(t)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	state, s := t.TempDir(), newSendingSite(t)
	dir, err := NewProfile(state)
	check(t, err)
	cmd := exec.CommandContext(ctx, binary, "--headless", "--no-first-run", "--disable-background-networking", "--user-data-dir="+dir, "--remote-debugging-port=0", s.page(""))
	stderr, err := cmd.StderrPipe()
	check(t, err)
	check(t, cmd.Start())
	defer func() { _ = cmd.Wait() }()
	defer func() { _ = cmd.Process.Signal(syscall.SIGTERM) }()
	port := debugPort(t, stderr)
	if got := s.next(ctx, t); got != "site GET /ready" {
		t.Fatal(got)
	}
	_, p := OpenProfile(state, dir)
	if p != nil {
		defer p.Close()
	}
	if p == nil || !p.InUse(ctx) {
		t.Fatal("not the profile of this browser")
	}
	page, r := Pin(ctx, port, w.Request{Site: s.site, Method: w.Fill, Fields: []w.Field{{Kind: w.Username}, {Kind: w.Password}}, Submit: "send"})
	if page == nil {
		t.Fatal(r.Reason)
	}
	defer page.Close()
	if r := page.Prepare(true); !r.Checked {
		t.Fatal(r.Reason)
	}
	if r := page.Fill([][]byte{[]byte("tester"), []byte("made-up")}, func() bool { return true }); !r.Submitted {
		t.Fatalf("%+v", r)
	}
	if got := s.next(ctx, t); got != "site POST /ok" {
		t.Fatal(got)
	}
	check(t, cmd.Process.Signal(syscall.SIGTERM))
	if !p.RemoveAfter(ctx, func(ctx context.Context, d time.Duration) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
			return nil
		}
	}) || there(dir) {
		t.Errorf("said to be kept: the folder is there: %t", there(dir))
	}
}
