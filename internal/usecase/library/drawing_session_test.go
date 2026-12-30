package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A drawing an agent changes is not stored once its session ended, also when
// that happens while the change is being made.
func TestADrawingIsNotSavedAfterItsSessionEnded(t *testing.T) {
	f := setup(t)
	scene := f.UploadAs(t, f.a, "plan.excalidraw", media.TypeOctetStream, []byte(`{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"Plan"}]}`))
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", NewThread: true, RetryID: "r", Attachments: []library.AttachmentInput{{File: &scene}}})
	mustOK(t, err)
	change := library.DrawInput{BaseVersion: 1, Add: []map[string]any{{"id": "b", "type": "text", "text": "Quay"}}}
	lib := serviceWithStore(f, &savedBeforeLock{Store: f.Store.Library(), save: func() { mustOK(t, f.Access.RevokeSession(ctx, f.owner, f.a.SessionID)) }})
	if _, err := lib.Draw(ctx, f.a, out.ThreadID, change); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Errorf("the change: %v; want it refused", err)
	}
	posts, err := f.Store.Library().ListPosts(ctx, f.owner, out.ThreadID)
	mustOK(t, err)
	same(t, "versions", len(posts), 1)
}
