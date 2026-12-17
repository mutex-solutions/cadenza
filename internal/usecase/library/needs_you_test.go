package library_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// The badge count is read at the current time: an access request whose
// expiry passed no longer needs the owner.
func TestNeedsYouIgnoresExpiredAccessRequests(t *testing.T) {
	f := setup(t)
	show, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r1",
		Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if err != nil {
		t.Fatal(err)
	}
	now := f.Clock.Now()
	req := &permission.Request{ID: kernel.NewID("ar"), Owner: f.owner, ArtifactID: show.ThreadID, SessionID: "s_ask",
		MachineID: f.mk, Status: permissiondomain.RequestOpen, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	if err := f.Store.Permission().CreateRequest(ctx, req); err != nil {
		t.Fatal(err)
	}
	if n, err := f.Library.NeedsYou(ctx, f.owner); err != nil || n != 1 {
		t.Fatalf("active request: %d %v", n, err)
	}
	f.Clock.Advance(2 * time.Hour)
	if n, err := f.Library.NeedsYou(ctx, f.owner); err != nil || n != 0 {
		t.Fatalf("expired request still counted: %d %v", n, err)
	}
}
