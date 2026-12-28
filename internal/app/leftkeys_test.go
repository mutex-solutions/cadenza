package app

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A server that starts removes the machines of accounts that no longer exist
// before it takes requests, and logs how many there were.
func TestRunRemovesMachinesWithoutAnAccount(t *testing.T) {
	s := newServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: "o_gone", Name: "vm", KeyHash: "h", CreatedAt: time.Now(), LastSeenAt: time.Now()}
	if err := s.store.Access().CreateMachine(ctx, m); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&log, nil))
	var there error
	s.serve = func(*http.Server, func()) error {
		_, there = s.store.Access().GetMachineByKeyHash(context.WithoutCancel(ctx), "h")
		cancel()
		return http.ErrServerClosed
	}
	_ = s.Run(ctx)
	if !kernel.Is(there, kernel.KindNotFound) {
		t.Fatalf("the machine while the server takes requests: %v", there)
	}
	if want := "machines=1 host_keys=0"; !strings.Contains(log.String(), want) {
		t.Fatalf("the log has no %q:\n%s", want, log.String())
	}
}
