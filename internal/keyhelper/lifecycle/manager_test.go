package lifecycle

import (
	"context"
	"errors"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

// script plays the service manager's program: it writes down each call, and
// answers those it knows.
type script struct {
	calls   []string
	answers map[string]string
	fails   map[string]bool
	knows   string // the helper itself, which a manager may run too
}

func (s *script) run(_ context.Context, program string, args ...string) (string, error) {
	call := strings.Join(args, " ")
	s.calls = append(s.calls, call)
	if program != systemctl && program != launchctl && (program != s.knows || call != keyhelper.CommandRecheck) {
		return "", errors.New("another program")
	}
	if s.fails[call] {
		return s.answers[call], errors.New("failed")
	}
	return s.answers[call], nil
}

func newSystemd(t *testing.T) (systemd, *script) {
	p, _ := keyhelper.PlacesOn("linux")
	s := &script{answers: map[string]string{}, fails: map[string]bool{}}
	d := systemd{places: p, dirs: []string{t.TempDir(), t.TempDir()}, run: s.run}
	for _, unit := range []string{p.Service, p.SocketUnit, p.RecheckUnit, d.recheckPath()} {
		s.answers["show --property=ActiveState --value "+unit] = "inactive"
		must(t, os.WriteFile(path.Join(d.dirs[1], unit), nil, 0o600))
	}
	return d, s
}

func TestSystemdStop(t *testing.T) {
	d, s := newSystemd(t)
	ctx := context.Background()
	const stop, stopAll = "stop cadenza-keyhelper.socket cadenza-keyhelper.service",
		"stop cadenza-keyhelper.socket cadenza-keyhelper.service cadenza-keyhelper-recheck.path cadenza-keyhelper-recheck.service"
	must(t, d.stop(ctx, false))
	if s.calls[0] != stop {
		t.Errorf("%q", s.calls)
	}
	s.calls = nil
	must(t, d.stop(ctx, true))
	if s.calls[0] != stopAll || len(s.calls) != 5 {
		t.Errorf("%q", s.calls)
	}
	// A unit that isn't there makes it fail, and nothing runs all the same.
	s.fails[stop] = true
	must(t, d.stop(ctx, false))
	for _, state := range []string{"active", "activating", "deactivating", "reloading", ""} {
		s.answers["show --property=ActiveState --value cadenza-keyhelper.service"] = state
		if d.stop(ctx, false) == nil {
			t.Errorf("%q counts as stopped", state)
		}
	}
	s.answers["show --property=ActiveState --value cadenza-keyhelper.service"] = "failed"
	must(t, d.stop(ctx, false))
	s.fails["show --property=ActiveState --value cadenza-keyhelper.service"] = true
	if d.stop(ctx, false) == nil {
		t.Error("nobody knows if it runs, and it counts as stopped")
	}
}

func TestSystemdLetInAndStart(t *testing.T) {
	d, s := newSystemd(t)
	must(t, d.letIn(4242))
	file := path.Join(d.dirs[0], "cadenza-keyhelper.socket.d/allowed-user.conf")
	if body, err := os.ReadFile(file); err != nil || string(body) != "[Socket]\nSocketUser=4242\n" {
		t.Errorf("%q, %v", body, err)
	}
	must(t, d.start(context.Background()))
	want := []string{"daemon-reload", "enable cadenza-keyhelper-recheck.path cadenza-keyhelper-recheck.service cadenza-keyhelper.socket",
		"reset-failed cadenza-keyhelper-recheck.path cadenza-keyhelper-recheck.service cadenza-keyhelper.socket cadenza-keyhelper.service",
		"start cadenza-keyhelper-recheck.service", "start cadenza-keyhelper-recheck.path", "start cadenza-keyhelper.socket", "start cadenza-keyhelper.service"}
	if strings.Join(s.calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("%q", s.calls)
	}
	// systemd forgot a unit that didn't fail, and says so: that is no failure.
	s.calls, s.fails[want[2]] = nil, true
	must(t, d.start(context.Background()))
	if len(s.calls) != len(want) {
		t.Errorf("%q", s.calls)
	}
	s.calls, s.fails[want[3]] = nil, true
	if d.start(context.Background()) == nil || len(s.calls) != 4 {
		t.Errorf("the check can't work, and the helper started: %q", s.calls)
	}
}

func TestSystemdForget(t *testing.T) {
	d, s := newSystemd(t)
	must(t, d.letIn(4242))
	must(t, os.WriteFile(path.Join(d.dirs[1], "other.service"), nil, 0o600))
	must(t, d.forget(context.Background()))
	if left, _ := os.ReadDir(d.dirs[0]); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
	if left, _ := os.ReadDir(d.dirs[1]); len(left) != 1 {
		t.Errorf("only the other one stays: %v", left)
	}
	all := strings.Join(s.calls, "\n")
	for _, unit := range []string{"cadenza-keyhelper.service", "cadenza-keyhelper.socket", "cadenza-keyhelper-recheck.path", "cadenza-keyhelper-recheck.service"} {
		if !strings.Contains(all, "disable "+unit) {
			t.Errorf("%s would start again: %q", unit, s.calls)
		}
	}
	if !strings.HasSuffix(all, "\ndaemon-reload") {
		t.Errorf("%q", s.calls)
	}
	must(t, d.forget(context.Background())) // again, with nothing there
	s.fails["daemon-reload"] = true
	if d.forget(context.Background()) == nil {
		t.Error("the failure was not told")
	}
}

// After the removal the next start of the computer makes neither the folder
// nor the account again. Whatever else lies there stays.
func TestSystemdForgetsWhatIsMadeAtEveryStart(t *testing.T) {
	d, _ := newSystemd(t)
	d.made = []string{t.TempDir(), t.TempDir()}
	for _, dir := range d.made {
		for _, name := range []string{"cadenza-keyhelper.conf", "other.conf"} {
			must(t, os.WriteFile(path.Join(dir, name), nil, 0o600))
		}
	}
	must(t, d.forget(context.Background()))
	for _, dir := range d.made {
		if left, err := os.ReadDir(dir); err != nil || len(left) != 1 || left[0].Name() != "other.conf" {
			t.Errorf("left: %v, %v", left, err)
		}
	}
	must(t, d.forget(context.Background())) // again, with nothing there
}

// The folders the installed helper looks in, beside each other: a package has
// its files under /usr/lib, what was built by hand under /usr/local/lib.
func TestInstalledSystemdKnowsItsFolders(t *testing.T) {
	p, _ := keyhelper.PlacesOn("linux")
	d := installedSystemd(p)
	for _, lib := range []string{"/usr/lib", "/usr/local/lib"} {
		for _, dir := range []string{lib + "/tmpfiles.d", lib + "/sysusers.d"} {
			if !slices.Contains(d.made, dir) {
				t.Errorf("%s is left out", dir)
			}
		}
		if !slices.Contains(d.dirs, lib+"/systemd/system") {
			t.Errorf("the units in %s are left out", lib)
		}
	}
	if d.dirs[0] != "/etc/systemd/system" {
		t.Errorf("the user is written into %s", d.dirs[0])
	}
}

const (
	socketPlist = `<plist><dict>
	<!-- SockPathOwner and SockPathMode: who may open it -->
	<key>Sockets</key><dict><key>Control</key><dict>
		<key>SockPathMode</key>
		<integer>384</integer>
	</dict></dict></dict></plist>`
	notFound = "Could not find service"
)

func newLaunchd(t *testing.T) (launchd, *script) {
	p, _ := keyhelper.PlacesOn("darwin")
	s := &script{answers: map[string]string{}, fails: map[string]bool{}, knows: "/helper"}
	l := launchd{places: p, dir: t.TempDir(), program: s.knows, run: s.run}
	for _, service := range []string{p.Service, p.RecheckUnit} {
		must(t, os.WriteFile(l.file(service), []byte(socketPlist), 0o600))
		s.answers["print system/"+service], s.fails["print system/"+service] = notFound, true
	}
	return l, s
}

func TestLaunchdStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, s := newLaunchd(t)
		ctx := context.Background()
		must(t, l.stop(ctx, false))
		if got := strings.Join(s.calls, ", "); got != "bootout system/solutions.mutex.cadenza-keyhelper, print system/solutions.mutex.cadenza-keyhelper" {
			t.Error(got)
		}
		s.calls = nil
		must(t, l.stop(ctx, true))
		if got := strings.Join(s.calls, ", "); !strings.Contains(got, "bootout system/solutions.mutex.cadenza-keyhelper-recheck") {
			t.Error(got)
		}
		running := "print system/" + l.places.Service
		for name, set := range map[string]func(){
			"it still runs":  func() { s.answers[running], s.fails[running] = "state = running", false },
			"it is no proof": func() { s.answers[running], s.fails[running] = "Not privileged", true },
			"it says both":   func() { s.answers[running], s.fails[running] = notFound, false },
		} {
			set()
			begin := time.Now()
			if l.stop(ctx, false) == nil {
				t.Errorf("%s, and it counts as stopped", name)
			}
			if took := time.Since(begin); took != stopLooks*stopPause {
				t.Errorf("%s: it waited %s", name, took)
			}
		}
		ctx, cancel := context.WithCancel(ctx)
		cancel()
		if err := l.stop(ctx, false); !errors.Is(err, context.Canceled) {
			t.Errorf("nobody waits any more: %v", err)
		}
	})
}

// launchd makes no folder for a socket, nor for the questions it watches, and
// doesn't wait for one job before it starts another. So they are there before
// launchd hears of either.
func TestLaunchdStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, s := newLaunchd(t)
		ctx := context.Background()
		recheck, service := l.places.RecheckUnit, l.places.Service
		want := []string{"recheck"}
		for _, one := range []string{recheck, service} {
			want = append(want, "enable system/"+one, "bootout system/"+one, "print system/"+one, "bootstrap system "+l.file(one))
		}
		want = append(want, "kickstart system/"+service)
		must(t, l.start(ctx))
		if strings.Join(s.calls, "\n") != strings.Join(want, "\n") {
			t.Errorf("%q", s.calls)
		}
		for i, call := range want {
			if strings.HasPrefix(call, "bootout") || strings.HasPrefix(call, "print") {
				continue // what counts is whether launchd still knows it
			}
			s.calls, s.fails[call] = nil, true
			if l.start(ctx) == nil || len(s.calls) != i+1 {
				t.Errorf("%s failed, and it went on: %q", call, s.calls)
			}
			delete(s.fails, call)
		}
		s.answers["print system/"+recheck] = "Not privileged"
		if l.start(ctx) == nil {
			t.Error("it went on without an answer")
		}
	})
}

func TestLaunchdLetInAndForget(t *testing.T) {
	l, _ := newLaunchd(t)
	file := l.file(l.places.Service)
	for _, uid := range []uint32{501, 502} {
		must(t, l.letIn(uid))
	}
	body, err := os.ReadFile(file)
	if err != nil || strings.Count(string(body), "<key>SockPathOwner</key>\n<integer>502</integer>") != 1 || strings.Contains(string(body), "501") ||
		strings.Count(string(body), "SockPathMode") != 1 {
		t.Errorf("%s, %v", body, err)
	}
	must(t, os.WriteFile(file, []byte(socketPlist+strings.Repeat(" ", maxPlist)), 0o600))
	if l.letIn(501) == nil {
		t.Error("an endless file")
	}
	must(t, os.Remove(file))
	if l.letIn(501) == nil {
		t.Error("no file")
	}
	must(t, os.WriteFile(file, nil, 0o600))
	must(t, os.WriteFile(file+".new", nil, 0o600))
	must(t, l.forget(context.Background()))
	if left, _ := os.ReadDir(l.dir); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
	must(t, l.forget(context.Background()))
}

func TestSetSocketOwnerRefuses(t *testing.T) {
	const mode = "<key>SockPathMode</key><integer>384</integer>"
	const owner = "<key>SockPathOwner</key><integer>0</integer>"
	for name, plist := range map[string]string{
		"no socket":                 "<plist/>",
		"open to all":               "<key>SockPathMode</key><integer>438</integer>",
		"two sockets":               mode + mode,
		"two modes":                 mode + "<key>SockPathMode</key><integer>438</integer>",
		"two owners":                mode + owner + owner,
		"an owner that's no number": mode + "<key>SockPathOwner</key><string>dana</string>",
		"only in a comment":         "<!-- " + mode + " -->",
		"unfinished comment":        mode + owner + "<!--",
	} {
		if out, err := setSocketOwner(plist, 501); err == nil {
			t.Errorf("%s: %s", name, out)
		}
	}
}

func FuzzSetSocketOwner(f *testing.F) {
	f.Add(socketPlist)
	const keys = "<key>SockPathMode</key> <integer>384</integer><key>SockPathOwner</key><integer>7</integer>"
	f.Add(keys)
	f.Add("<!-<!-- x -->- y -->" + keys)
	f.Fuzz(func(t *testing.T, plist string) {
		out, err := setSocketOwner(plist, 501)
		if err != nil {
			return
		}
		if strings.Count(out, "SockPathOwner") != 1 || !strings.Contains(out, "<integer>501</integer>") || strings.Count(out, "SockPathMode") != 1 {
			t.Errorf("%q became %q", plist, out)
		}
		if again, err := setSocketOwner(out, 501); err != nil || again != out {
			t.Errorf("twice isn't the same: %q, %v", again, err)
		}
	})
}

func TestRun(t *testing.T) {
	t.Setenv("SECRET", "x")
	if said, err := run(context.Background(), "/bin/sh", "-c", `echo "a$SECRET$LC_ALL"; echo b >&2`); err != nil || said != "aC\nb" {
		t.Errorf("%q, %v", said, err)
	}
	if said, err := run(context.Background(), "/bin/sh", "-c", "echo why; exit 5"); err == nil || said != "why" || !strings.Contains(err.Error(), "why") {
		t.Errorf("%q, %v", said, err)
	}
}
