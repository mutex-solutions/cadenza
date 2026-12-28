package main

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

// spied are commands that only note what was called.
func spied(fails error) (commands, *[]string) {
	var called []string
	note := func(name string) error {
		called = append(called, name)
		return fails
	}
	return commands{
		serve:   func(context.Context) error { return note("serve") },
		recheck: func() error { return note("recheck") },
		allow:   func(user string) error { return note("allow " + user) },
		reset:   func() error { return note("reset") },
		remove:  func(context.Context) error { return note("remove") },
		words: func() (string, [8]string, error) {
			return "dana", [8]string{"one", "two", "three", "four", "five", "six", "seven", "eight"}, note("words")
		},
	}, &called
}

func TestEverySubcommandDoesItsOwn(t *testing.T) {
	for args, want := range map[string][]string{
		"serve": {"serve"}, "recheck": {"recheck"}, "allow dana": {"words", "allow dana", "words"}, "reset": {"reset"}, "remove": {"remove"}, "words": {"words"},
	} {
		c, called := spied(nil)
		var out, errs strings.Builder
		if code := run(t.Context(), c, strings.Fields(args), &out, &errs); code != 0 || !slices.Equal(*called, want) || errs.Len() != 0 {
			t.Errorf("%s: exit %d, called %q, said %q", args, code, *called, errs.String())
		}
		c, _ = spied(errors.New("the disk is full"))
		out.Reset()
		if code := run(t.Context(), c, strings.Fields(args), &out, &errs); code != 1 || out.Len() != 0 || !strings.Contains(errs.String(), "the disk is full") {
			t.Errorf("%s fails: exit %d, said %q and %q", args, code, out.String(), errs.String())
		}
	}
}

func TestAnUnknownCallDoesNothing(t *testing.T) {
	for _, args := range []string{"", "allow", "allow dana eve", "serve now", "reset --yes", "help", "Serve"} {
		c, called := spied(nil)
		var out, errs strings.Builder
		if code := run(t.Context(), c, strings.Fields(args), &out, &errs); code != 2 || len(*called) != 0 || !strings.HasPrefix(errs.String(), "usage: ") {
			t.Errorf("%q: exit %d, called %q, said %q", args, code, *called, errs.String())
		}
	}
}

func TestWordsNameTheUserAndTheComputer(t *testing.T) {
	c, _ := spied(nil)
	var out, errs strings.Builder
	computer, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	run(t.Context(), c, []string{"words"}, &out, &errs)
	if want := "User:     dana\nComputer: " + computer + "\nWords:    one two three four five six seven eight\n"; out.String() != want {
		t.Errorf("printed %q, want %q", out.String(), want)
	}
	c, _ = spied(fs.ErrNotExist)
	if code := run(t.Context(), c, []string{"words"}, &out, &errs); code != 1 || !strings.Contains(errs.String(), "isn't paired yet") {
		t.Errorf("before it is paired: exit %d, said %q", code, errs.String())
	}
}

// The person compared words that name the first user, so the helper stays with
// that one until it is reset.
func TestAllowSaysWhenTheHelperIsAnotherUsers(t *testing.T) {
	c, called := spied(nil)
	var out, errs strings.Builder
	if code := run(t.Context(), c, []string{"allow", "eve"}, &out, &errs); code != 1 || !strings.Contains(errs.String(), "paired for the user dana; for eve, an admin of this computer runs") || out.Len() != 0 {
		t.Errorf("exit %d, said %q and %q", code, out.String(), errs.String())
	}
	// Changed first and refused later, the helper would be started for eve
	// again and again, until the system starts it for nobody.
	if slices.Contains(*called, "allow eve") {
		t.Errorf("refused, and the helper was changed: %q", *called)
	}
	// It is paired for dana while eve is let in.
	paired := false
	c.words = func() (string, [8]string, error) {
		if !paired {
			return "", [8]string{}, fs.ErrNotExist
		}
		return "dana", [8]string{}, nil
	}
	c.allow = func(string) error { paired = true; return nil }
	errs.Reset()
	if code := run(t.Context(), c, []string{"allow", "eve"}, &out, &errs); code != 1 || !strings.Contains(errs.String(), "paired for the user dana") || out.Len() != 0 {
		t.Errorf("paired meanwhile: exit %d, said %q and %q", code, out.String(), errs.String())
	}
	c, _ = spied(nil)
	c.words = func() (string, [8]string, error) { return "", [8]string{}, fs.ErrNotExist }
	errs.Reset()
	if code := run(t.Context(), c, []string{"allow", "eve"}, &out, &errs); code != 0 || errs.Len() != 0 {
		t.Errorf("before it is paired: exit %d, said %q", code, errs.String())
	}
}

// What only root may do is done by the parts themselves, not by a stand-in.
func TestTheCommandsAreTheRealOnes(t *testing.T) {
	const parts = "github.com/mutex-solutions/cadenza/internal/keyhelper/"
	c := commandsOf(system{})
	for want, f := range map[string]any{"adminfacts.Write": c.recheck, "lifecycle.Allow": c.allow, "lifecycle.Reset": c.reset, "lifecycle.Remove": c.remove} {
		if got := runtime.FuncForPC(reflect.ValueOf(f).Pointer()).Name(); got != parts+want {
			t.Errorf("%s stands where %s belongs", got, want)
		}
	}
	for want, f := range map[string]any{"adminfacts.Check": thisSystem().facts, "lifecycle.Allowed": thisSystem().allowed, "control.Listener": thisSystem().listener} {
		if got := runtime.FuncForPC(reflect.ValueOf(f).Pointer()).Name(); got != parts+want {
			t.Errorf("%s stands where %s belongs", got, want)
		}
	}
	places, _ := keyhelper.PlacesOn(runtime.GOOS)
	if s := thisSystem(); s.state != places.State || s.self != os.Geteuid() {
		t.Errorf("the state is in %q and the account %d", s.state, s.self)
	}
}

// The key goes to a public address only, whatever the name leads to.
func TestTheServiceHasAPublicAddress(t *testing.T) {
	c, err := thisSystem().dial(t.Context(), "tcp", "127.0.0.1:443")
	if err == nil {
		c.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "not on the public internet") {
		t.Errorf("this computer as the service: %v, want a refusal", err)
	}
}

// A proxy that somebody named never sees what the helper says, and a server
// can't fill the helper's memory with a header or hold it for long.
func TestTheServerIsReachedDirectlyAndWithLimits(t *testing.T) {
	hc := serverClient()
	how, ok := hc.Transport.(*http.Transport)
	if !ok || how.Proxy != nil || how.DialContext == nil || how.TLSHandshakeTimeout != reachTime {
		t.Errorf("reached by %+v", hc.Transport)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Long", strings.Repeat("a", 2*maxHeader))
	}))
	defer server.Close()
	defer hc.CloseIdleConnections()
	q, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := hc.Do(q); err == nil {
		r.Body.Close()
		t.Error("a header of 32 KiB is taken")
	}
}

// It is unfinished, so nothing that is built or installed for people names it.
func TestNoReleaseHasTheHelper(t *testing.T) {
	for _, file := range []string{".goreleaser.yml", "Dockerfile", "web.Dockerfile", "Makefile", "install.sh", "install-server.sh", "install-docker.sh", "install.ps1"} {
		b, err := os.ReadFile("../../" + file)
		if err != nil || !strings.Contains(string(b), "cadenza") || strings.Contains(string(b), "keyhelper") {
			t.Errorf("%s names the key helper, or isn't there: %v", file, err)
		}
	}
}
