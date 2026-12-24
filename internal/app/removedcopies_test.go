package app

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// sweepLog signals when the server logs that a sweep emptied copies.
type sweepLog struct {
	slog.Handler
	swept chan struct{}
}

func (l *sweepLog) Enabled(context.Context, slog.Level) bool { return true }

func (l *sweepLog) Handle(_ context.Context, r slog.Record) error {
	if r.Message == "deleted the content of removed copies" {
		l.swept <- struct{}{}
	}
	return nil
}

// A running server deletes the text of a copy that was removed longer ago than
// the grace period, also when that was before this version.
func TestRunDeletesTheContentOfRemovedCopies(t *testing.T) {
	s := newServer(t)
	s.cfg.Addr = "127.0.0.1:0"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	removed := time.Now().Add(-library.DeleteGrace - time.Hour)
	c, err := sharing.NewCopy("o_1", sharingdomain.AudiencePublic, sharing.CopyContent{Title: "zebra", Version: 1, Summary: "zebra"},
		sharing.CopyOrigin{ArtifactID: "t_1", Version: 1}, removed)
	if err != nil {
		t.Fatal(err)
	}
	c.Remove(removed)
	if err := s.store.Sharing().CreateCopy(ctx, c); err != nil {
		t.Fatal(err)
	}
	log := &sweepLog{Handler: s.log.Handler(), swept: make(chan struct{}, 1)}
	s.log = slog.New(log)
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case <-log.swept:
	case err := <-done:
		t.Fatalf("Run ended before the first sweep: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("the first sweep emptied no copy")
	}
	got, err := s.store.Sharing().GetCopy(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Content.Title != "" || got.Content.Summary != "" {
		t.Fatalf("the host still has the text of a removed copy: %q", got.Content.Summary)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
