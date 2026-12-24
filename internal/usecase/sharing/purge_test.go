package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// After a removed copy's content is gone, its page, its sender and the server
// that sent it are told the same as before.
func TestAPurgedCopyStillAnswersAsRemoved(t *testing.T) {
	h := newHostSide(t)
	c, _, slug := h.link(t)
	must(t, h.Sharing.RemoveCopy(ctx, h.ana, c.ID))
	sent := h.receive(t, "@bao", 1)
	h.decide(t, sent.ID, sharingdomain.ShareAcceptOnce)
	must(t, h.Sharing.ReceiveRemove(ctx, h.key, sent.ID))
	h.Clock.Advance(library.DeleteGrace)
	n, err := h.Sharing.Sweep(ctx)
	must(t, err)
	if n != 2 {
		t.Fatalf("emptied %d copies, want 2", n)
	}

	_, err = h.Sharing.PublicCopy(ctx, slug)
	wantKind(t, err, kernel.KindNotFound, "the page")
	h.wantRemoved(t, c.ID)
	must(t, h.Sharing.RemoveCopy(ctx, h.ana, c.ID))
	wantKind(t, h.Sharing.ReceiveRemove(ctx, h.key, sent.ID), kernel.KindNotFound, "removing it again")
	_, err = h.Sharing.ReceiveUpdate(ctx, h.key, sent.ID, h.copyOf("@bao", 2))
	wantKind(t, err, kernel.KindNotFound, "updating it")
	if left := h.shared(t, h.bao); len(left) != 0 {
		t.Fatalf("still shared: %+v", left)
	}
	// The original on this server has the same file.
	if _, err := h.Files.DownloadURL(ctx, h.ana, h.file.SHA256, ""); err != nil {
		t.Fatalf("the original's file: %v", err)
	}
}
