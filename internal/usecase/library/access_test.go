package library_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// countingPermissions counts policy loads of the real permission service.
type countingPermissions struct {
	*permission.Service
	loads int
}

func (c *countingPermissions) Policy(ctx context.Context, v permissiondomain.Viewer, ids ...string) (*permissiondomain.Policy, error) {
	c.loads++
	return c.Service.Policy(ctx, v, ids...)
}

// A session continuing its own thread needs no policy load; another thread,
// or a missing one, is decided by the policy (and both cost the same).
func TestOwnWorkSkipsThePolicy(t *testing.T) {
	f := setup(t)
	perms := &countingPermissions{Service: f.Permission}
	lib := library.NewService(library.Deps{Store: f.Store.Library(), Files: f.Files, Templates: f.Catalog, Renderer: testkit.Markdown{},
		Clock: f.Clock, Publisher: f.Bus, Permissions: perms, Sessions: f.Access})
	show, err := lib.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Show(ctx, f.a, library.ShowInput{Title: "y", ThreadID: show.ThreadID, RetryID: "r2",
		Attachments: []library.AttachmentInput{f.uiChange(t)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Done(ctx, f.a, show.ThreadID, ""); err != nil {
		t.Fatal(err)
	}
	if perms.loads != 0 {
		t.Fatalf("own work loaded the policy %d times", perms.loads)
	}
	_, other := f.Session(t, f.mk, "session-2")
	if _, err := lib.Done(ctx, other, show.ThreadID, ""); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("level 2: another live session may read the thread, not finish it: %v", err)
	}
	if _, err := lib.Done(ctx, other, "t_missing", ""); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("missing: %v", err)
	}
	if perms.loads != 2 {
		t.Fatalf("another session's thread and a missing one each load the policy once, got %d", perms.loads)
	}
	f.Clock.Advance(24 * time.Hour)
	if _, err := lib.Done(ctx, other, show.ThreadID, ""); !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "--edit") {
		t.Fatalf("however long the first session is idle, another one has to ask: %v", err)
	}
}
