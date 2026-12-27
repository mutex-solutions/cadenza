package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/filelock"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// fakeManager writes down what it is told, and can fail or look around at any
// step.
type fakeManager struct {
	did []string
	at  func(step string) error
}

func (m *fakeManager) step(s string) error {
	m.did = append(m.did, s)
	if m.at != nil {
		return m.at(s)
	}
	return nil
}
func (m *fakeManager) stop(_ context.Context, all bool) error {
	return m.step(fmt.Sprintf("stop %v", all))
}
func (m *fakeManager) letIn(uid uint32) error       { return m.step(fmt.Sprintf("let in %d", uid)) }
func (m *fakeManager) start(context.Context) error  { return m.step("start") }
func (m *fakeManager) forget(context.Context) error { return m.step("forget") }

func (m *fakeManager) steps() string {
	out := strings.Join(m.did, ", ")
	m.did = nil
	return out
}

// newHelper is an installed helper of whoever runs the test, for dana and eve.
func newHelper(t *testing.T) (helper, *fakeManager) {
	t.Helper()
	dir, m := t.TempDir(), &fakeManager{}
	users := map[string]string{"dana": "4242", "eve": "4243", "self": strconv.Itoa(os.Geteuid()), "odd": "x", "last": "4294967295"}
	h := helper{program: path.Join(dir, "bin/helper"), root: uint32(os.Geteuid()), manager: m, //nolint:gosec // never negative
		places: keyhelper.Places{State: path.Join(dir, "state"), Allowed: path.Join(dir, "etc/allowed-user"), Socket: path.Join(dir, "run/control.sock")},
		byName: func(name string) (*user.User, error) {
			if users[name] == "" {
				return nil, errors.New("unknown")
			}
			return &user.User{Uid: users[name], Username: name}, nil
		},
		byID: func(uid string) (*user.User, error) {
			for name, is := range users {
				if is == uid {
					return &user.User{Uid: uid, Username: name}, nil
				}
			}
			return nil, errors.New("unknown")
		}}
	for _, d := range []string{"bin", "state", "run/recheck.d"} {
		must(t, os.MkdirAll(path.Join(dir, d), 0o700))
	}
	for _, f := range []string{"bin/helper", "run/control.sock", "run/recheck.d/X"} {
		must(t, os.WriteFile(path.Join(dir, f), nil, 0o600))
	}
	fillState(t, h)
	return h, m
}

var stateFiles = []string{keyhelper.IdentityFile, keyhelper.PairingFile, keyhelper.AdminFile}

func fillState(t *testing.T, h helper) {
	t.Helper()
	for _, f := range stateFiles {
		must(t, os.WriteFile(path.Join(h.places.State, f), []byte(f), 0o600))
	}
}

// lock keeps everything in a folder from being deleted until the test ends.
func lock(t *testing.T, dir string) {
	t.Helper()
	must(t, os.Chmod(dir, 0o500)) //nolint:gosec // the owner has to look into it
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // so that the test's folder can go
			t.Error(err)
		}
	})
}

func missing(file string) bool {
	_, err := os.Lstat(file)
	return errors.Is(err, fs.ErrNotExist)
}

func TestAllow(t *testing.T) {
	h, m := newHelper(t)
	ctx := context.Background()
	if _, _, err := h.allowed(); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("before anybody was allowed: %v", err)
	}
	// The old user is out before the new one is written down.
	m.at = func(step string) error {
		if step == "stop false" && !missing(h.places.Allowed) {
			t.Error("written before the helper stopped")
		}
		return nil
	}
	must(t, h.allow(ctx, "dana"))
	if got := m.steps(); got != "stop false, let in 4242, start" {
		t.Errorf("steps: %s", got)
	}
	m.at = nil
	if name, uid, err := h.allowed(); name != "dana" || uid != 4242 || err != nil {
		t.Errorf("%s %d %v", name, uid, err)
	}
	if about, err := os.Stat(h.places.Allowed); err != nil || about.Mode().Perm() != 0o644 {
		t.Errorf("the helper can't read it: %v, %v", about, err)
	}
	if about, err := os.Stat(path.Dir(h.places.Allowed)); err != nil || about.Mode().Perm() != 0o755 {
		t.Errorf("the helper can't get there: %v, %v", about, err)
	}
	// A draft that a killed command left is in nobody's way.
	must(t, os.WriteFile(h.places.Allowed+".new", []byte("9"), 0o600))
	must(t, h.allow(ctx, "eve"))
	if _, uid, _ := h.allowed(); uid != 4243 || !missing(h.places.Allowed+".new") {
		t.Errorf("after the draft: %d", uid)
	}
}

// The file with the user is replaced in one step and not written over, or a
// command that is killed could leave half a number.
func TestPutReplacesInOneStep(t *testing.T) {
	dir := t.TempDir()
	file, before := path.Join(dir, "f"), path.Join(dir, "before")
	must(t, put(file, "4242\n"))
	must(t, os.Link(file, before))
	must(t, put(file, "4243\n"))
	if body, err := os.ReadFile(before); err != nil || string(body) != "4242\n" {
		t.Errorf("the old file was written over: %q, %v", body, err)
	}
}

// The limits, said as numbers: the other tests compare with the constants.
func TestLimits(t *testing.T) {
	if commandTime != 2*time.Minute || stopLooks*stopPause != 10*time.Second || maxPlist != 64<<10 {
		t.Errorf("%s, %s, %d", commandTime, stopLooks*stopPause, maxPlist)
	}
}

// An update allows the user again. Who the helper is stays, and so does its
// warning.
func TestAllowKeepsTheIdentity(t *testing.T) {
	h, _ := newHelper(t)
	must(t, h.allow(context.Background(), "dana"))
	must(t, h.allow(context.Background(), "dana"))
	for _, f := range stateFiles {
		if body, err := os.ReadFile(path.Join(h.places.State, f)); err != nil || string(body) != f {
			t.Errorf("%s changed: %q, %v", f, body, err)
		}
	}
}

func TestAllowRefuses(t *testing.T) {
	h, m := newHelper(t)
	for _, name := range []string{"nobody-here", "", "odd", "last", "self"} { // self: the helper's own account
		if err := h.allow(context.Background(), name); err == nil {
			t.Errorf("%q may ask", name)
		}
	}
	bare := h
	bare.places.State += "-missing"
	if bare.allow(context.Background(), "dana") == nil {
		t.Error("no helper is installed, and it was started")
	}
	if got := m.steps(); got != "" || !missing(h.places.Allowed) {
		t.Errorf("a refused user changed something: %s", got)
	}
	for _, at := range []string{"stop false", "let in 4242"} {
		m.at = func(step string) error {
			if step == at {
				return errors.New("no")
			}
			return nil
		}
		if h.allow(context.Background(), "dana") == nil || strings.Contains(m.steps(), "start") {
			t.Errorf("it started after %q failed", at)
		}
		if at == "stop false" && !missing(h.places.Allowed) {
			t.Error("the old helper still runs, and another user is written down")
		}
	}
}

func TestAllowedIsRootsFile(t *testing.T) {
	h, _ := newHelper(t)
	file := h.places.Allowed
	must(t, os.MkdirAll(path.Dir(file), 0o700))
	good := func() {
		t.Helper()
		must(t, os.RemoveAll(file))
		must(t, put(file, "4242\n"))
		if _, _, err := h.allowed(); err != nil {
			t.Fatal(err)
		}
	}
	good()
	for _, body := range []string{"", "\n", "4242", "04242\n", "+1\n", "4294967295\n", "dana\n", "4242\n\n", "4299\n", "4242\n" + strings.Repeat(" ", 20)} {
		must(t, os.WriteFile(file, []byte(body), 0o600))
		if _, _, err := h.allowed(); err == nil {
			t.Errorf("%q was read", body)
		}
	}
	good()
	other := h
	other.root++
	if _, _, err := other.allowed(); err == nil {
		t.Error("somebody else's file")
	}
	must(t, os.Chmod(file, 0o664)) //nolint:gosec // what is refused
	if _, _, err := h.allowed(); err == nil {
		t.Error("a file others can write")
	}
	good()
	must(t, os.Rename(file, file+"2"))
	must(t, os.Symlink(file+"2", file))
	if _, _, err := h.allowed(); err == nil {
		t.Error("a link")
	}
	for name, make := range map[string]func() error{
		"a pipe":         func() error { return syscall.Mkfifo(file, 0o600) }, // reading it would wait for ever
		"an endless one": func() error { return os.WriteFile(file, []byte("4242\n"+strings.Repeat(" ", 20)), 0o600) },
	} {
		must(t, os.Remove(file))
		must(t, make())
		if _, _, err := h.allowed(); err == nil || !strings.Contains(err.Error(), "has to be a file only root can write") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReset(t *testing.T) {
	h, m := newHelper(t)
	ctx := context.Background()
	must(t, h.reset(ctx))
	if got := m.steps(); got != "stop false" {
		t.Errorf("nobody may ask yet: %s", got)
	}
	must(t, h.allow(ctx, "dana"))
	fillState(t, h)
	m.steps()
	m.at = func(step string) error {
		for _, f := range stateFiles {
			if gone := missing(path.Join(h.places.State, f)); gone != (step == "start") {
				t.Errorf("at %s: %s deleted: %v", step, f, gone)
			}
		}
		return nil
	}
	must(t, h.reset(ctx))
	if got := m.steps(); got != "stop false, start" {
		t.Errorf("steps: %s", got)
	}
	if _, uid, err := h.allowed(); uid != 4242 || err != nil {
		t.Errorf("whose programs may ask changed: %d, %v", uid, err)
	}
	m.at = nil
	must(t, h.reset(ctx)) // again, with nothing there
}

func TestResetStopsAtAFailure(t *testing.T) {
	h, m := newHelper(t)
	ctx := context.Background()
	must(t, h.allow(ctx, "dana"))
	m.steps()
	m.at = func(step string) error { return errors.New("it still runs") }
	if h.reset(ctx) == nil || missing(path.Join(h.places.State, keyhelper.IdentityFile)) {
		t.Error("a running helper lost its files")
	}
	m.at = nil
	must(t, os.WriteFile(h.places.Allowed, []byte("broken"), 0o600))
	m.steps()
	if h.reset(ctx) == nil || strings.Contains(m.steps(), "start") {
		t.Error("it started for nobody")
	}
	if os.Geteuid() == 0 {
		return // root deletes everywhere
	}
	// A key that can't be deleted keeps its warning, and nothing starts.
	fillState(t, h)
	must(t, put(h.places.Allowed, "4242\n"))
	lock(t, h.places.State)
	m.steps()
	if h.reset(ctx) == nil || strings.Contains(m.steps(), "start") || missing(path.Join(h.places.State, keyhelper.AdminFile)) {
		t.Error("it went on without deleting the key")
	}
}

// The key goes before its warning, so a killed command never leaves a key
// whose warning is forgotten.
func TestResetDeletesTheKeyFirst(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root deletes everywhere")
	}
	h, _ := newHelper(t)
	must(t, h.allow(context.Background(), "dana"))
	// The pairing can't be deleted: a folder of that name that holds something
	// nobody may touch.
	pairing := path.Join(h.places.State, keyhelper.PairingFile)
	must(t, os.Remove(pairing))
	must(t, os.MkdirAll(path.Join(pairing, "x/y"), 0o700))
	lock(t, path.Join(pairing, "x"))
	if h.reset(context.Background()) == nil {
		t.Fatal("it deleted everything")
	}
	if !missing(path.Join(h.places.State, keyhelper.IdentityFile)) || missing(path.Join(h.places.State, keyhelper.AdminFile)) {
		t.Error("the key is still there, or its warning went before")
	}
}

func TestRemove(t *testing.T) {
	h, m := newHelper(t)
	ctx := context.Background()
	must(t, h.allow(ctx, "dana"))
	m.steps()
	m.at = func(step string) error {
		if step == "stop true" && (missing(path.Join(h.places.State, keyhelper.IdentityFile)) || missing(h.program)) {
			t.Error("deleted while it ran")
		}
		return nil
	}
	must(t, h.remove(ctx))
	if got := m.steps(); got != "stop true, forget" {
		t.Errorf("steps: %s", got)
	}
	for _, at := range []string{h.places.State, path.Dir(h.places.Allowed), path.Dir(h.places.Socket), h.program} {
		if !missing(at) {
			t.Errorf("%s is still there", at)
		}
	}
}

func TestRemoveAndFailures(t *testing.T) {
	h, m := newHelper(t)
	fail := "stop true"
	m.at = func(step string) error {
		if step == fail {
			return errors.New("no")
		}
		return nil
	}
	if h.remove(context.Background()) == nil || missing(path.Join(h.places.State, keyhelper.IdentityFile)) || missing(h.program) {
		t.Error("a running helper lost its files")
	}
	fail = "forget"
	if h.remove(context.Background()) == nil {
		t.Error("the failure was not told")
	}
	if !missing(h.places.State) || !missing(h.program) || !missing(path.Dir(h.places.Allowed)) || !missing(path.Dir(h.places.Socket)) {
		t.Error("one failure kept the rest")
	}
}

// Root only, and one command at a time.
func TestBegin(t *testing.T) {
	h, m := newHelper(t)
	ctx := context.Background()
	calls := map[string]func(helper) error{
		"allow":  func(h helper) error { return h.allow(ctx, "dana") },
		"reset":  func(h helper) error { return h.reset(ctx) },
		"remove": func(h helper) error { return h.remove(ctx) },
	}
	other := h
	other.euid = 1000
	for name, call := range calls {
		if call(other) == nil || !missing(path.Dir(h.places.Allowed)) {
			t.Errorf("%s without being root", name)
		}
	}
	must(t, os.MkdirAll(path.Dir(h.places.Allowed), 0o700))
	lock := path.Join(path.Dir(h.places.Allowed), "lock")
	held, err := filelock.Try(lock)
	must(t, err)
	if about, err := os.Stat(lock); err != nil || about.Mode().Perm() != 0o600 {
		t.Errorf("a program could hold the lock for ever: %v, %v", about, err)
	}
	for name, call := range calls {
		if call(h) == nil {
			t.Errorf("%s beside another command", name)
		}
	}
	if got := m.steps(); got != "" {
		t.Errorf("a refused command did %s", got)
	}
	held.Close()
	must(t, h.allow(ctx, "dana"))
	must(t, h.allow(ctx, "dana")) // the lock was given back
}

func TestOnlyRootMayChangeTheRealOne(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("this is root")
	}
	for name, err := range map[string]error{"allow": Allow("root"), "reset": Reset(), "remove": Remove(context.Background())} {
		if err == nil {
			t.Errorf("%s worked", name)
		}
	}
}

func FuzzParseAllowed(f *testing.F) {
	f.Add("1000\n")
	f.Fuzz(func(t *testing.T, body string) {
		if uid, err := parseAllowed(body); err == nil && strconv.FormatUint(uint64(uid), 10)+"\n" != body {
			t.Errorf("%q read as %d", body, uid)
		}
	})
}
