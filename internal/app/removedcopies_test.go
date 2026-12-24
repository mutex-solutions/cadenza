package app

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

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
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := s.store.Sharing().GetCopy(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Content.Title == "" && got.Content.Summary == "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the host still has the text of a copy removed %s ago: %q", library.DeleteGrace+time.Hour, got.Content.Summary)
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
