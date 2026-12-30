package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// previewed tells when the update check looked, in log mode.
type previewed chan struct{}

func (p previewed) Ask(context.Context, string, string) (string, string) { return "ok", "" }

func (p previewed) Request(string, string) []string {
	p <- struct{}{}
	return nil
}

// withPreview replaces the accounts of s by ones whose update check tells
// when it looked: test builds have no key, so theirs never does.
func withPreview(s *Server) previewed {
	looked := make(previewed, 1)
	s.accounts = account.NewService(account.Deps{Store: s.store.Account(), Settings: s.store.Settings(), Clock: kernel.SystemClock{},
		Updates: looked, Config: account.Config{UpdateCheck: account.UpdateCheckLog}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	return looked
}

// A server that listens runs the update check.
func TestRunStartsTheUpdateCheck(t *testing.T) {
	s := newServer(t)
	s.cfg.Addr = "127.0.0.1:0"
	looked := withPreview(s)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	await(t, looked, "the update check did not start")
	cancel()
	awaitRun(t, done)
}

// A server that can't take its address, however often it is started, never
// gets to the update check: nobody could have switched it off.
func TestAServerThatCannotListenHasNoUpdateCheck(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	if err := listenAndServe(&http.Server{Addr: taken.Addr().String()}, func() { t.Error("it says that it listens") }); err == nil { //nolint:gosec // it never serves
		t.Error("the address was free")
	}
	s := newServer(t)
	s.cfg.Addr = taken.Addr().String()
	looked := withPreview(s)
	var banner strings.Builder
	s.ShowBanner(&banner)
	err = s.Run(context.Background())
	_, port, _ := net.SplitHostPort(s.cfg.Addr)
	if err == nil || !strings.Contains(err.Error(), "port "+port) || !strings.Contains(err.Error(), "CADENZA_ADDR") {
		t.Errorf("no advice for the busy port: %v", err)
	}
	if banner.Len() != 0 {
		t.Error("a server that could not listen printed its banner")
	}
	if len(looked) > 0 {
		t.Error("the update check looked")
	}
}

// The update check does not look before the server says that it listens.
func TestTheUpdateCheckWaitsUntilTheServerListens(t *testing.T) {
	s := newServer(t)
	looked := withPreview(s)
	synctest.Test(t, func(t *testing.T) {
		listening := make(chan struct{})
		done := make(chan struct{})
		go func() { defer close(done); s.checkForUpdates(t.Context(), listening) }()
		synctest.Wait()
		if len(looked) > 0 {
			t.Error("it looked before the server listens")
		}
		close(listening)
		<-done
		if len(looked) != 1 {
			t.Error("it did not look once the server listens")
		}
	})
}

// fullDisk stores nothing.
type fullDisk struct{ account.Store }

func (d fullDisk) InTx(ctx context.Context, fn func(account.Repo) error) error {
	return d.Store.InTx(ctx, func(r account.Repo) error { return errors.Join(fn(r), errors.New("disk full")) })
}

// A server with the check off that can't store so does not start.
func TestAServerThatCannotEndTheUpdateCheckDoesNotListen(t *testing.T) {
	s := newServer(t)
	s.serve = func(*http.Server, func()) error { t.Error("it listens"); return http.ErrServerClosed }
	s.accounts = account.NewService(account.Deps{Store: fullDisk{s.store.Account()}, Settings: s.store.Settings(), Clock: kernel.SystemClock{},
		Config: account.Config{UpdateCheck: account.UpdateCheckOff}})
	if err := s.Run(t.Context()); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Errorf("Run ended with %v", err)
	}
}

func TestBadListenAddressNamesTheSetting(t *testing.T) {
	err := listenAndServe(&http.Server{Addr: "127.0.0.1"}, func() { t.Error("listening") }) //nolint:gosec // it never serves
	if err == nil || !strings.Contains(err.Error(), "CADENZA_ADDR") {
		t.Errorf("no setting: %v", err)
	}
}
