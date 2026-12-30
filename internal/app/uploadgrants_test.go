package app

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// grantLog signals when the server logs that it deleted expired upload grants.
type grantLog struct {
	slog.Handler
	dropped chan struct{}
}

func (l *grantLog) Enabled(context.Context, slog.Level) bool { return true }

func (l *grantLog) Handle(_ context.Context, r slog.Record) error {
	if r.Message == "deleted expired upload grants" {
		l.dropped <- struct{}{}
	}
	return nil
}

// A running server deletes the upload grants no longer counted, also of
// an account that uploads nothing more, and keeps the others.
func TestRunDeletesExpiredUploadGrants(t *testing.T) {
	s := newServer(t)
	s.cfg.Addr = "127.0.0.1:0"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const sha = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	repo, now := s.store.Files(), time.Now()
	for id, at := range map[string]time.Time{"u_old": now.Add(-31 * 24 * time.Hour), "u_new": now.Add(-2 * 24 * time.Hour)} {
		if err := repo.GrantUpload(ctx, "o_1", sha, files.Grant{Size: 1, UploadID: id}, at, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	log := &grantLog{Handler: s.log.Handler(), dropped: make(chan struct{}, 1)}
	s.log = slog.New(log)
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case <-log.dropped:
	case err := <-done:
		t.Fatalf("Run ended before the first sweep: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("the first sweep deleted no grant")
	}
	if left, err := repo.UploadGrants(ctx, "o_1", sha, time.Time{}); err != nil || len(left) != 1 || left[0].UploadID != "u_new" {
		t.Fatalf("grants left: %+v, %v", left, err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
