package httpapi_test

// A held call that reads between a delete and its undo.

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// undoneAtCheck deletes an artifact before a held call first reads it and
// undoes that before the call asks whether it was deleted.
type undoneAtCheck struct {
	library.Store
	removed, undone *sync.Once
	change          *library.Service
	fail            func(error)
}

func (s undoneAtCheck) GetThread(ctx context.Context, owner kernel.OwnerID, id string) (*library.Thread, error) {
	s.removed.Do(func() { s.fail(s.change.Delete(ctx, owner, id)) })
	return s.Store.GetThread(ctx, owner, id)
}

func (s undoneAtCheck) WasDeleted(ctx context.Context, owner kernel.OwnerID, id string) (bool, error) {
	s.undone.Do(func() { s.fail(s.change.Restore(ctx, owner, id)) })
	return s.Store.WasDeleted(ctx, owner, id)
}

func TestAHeldCallGoesOnWhenADeleteIsUndoneWhileItReads(t *testing.T) {
	for _, on := range []string{"question", "post"} {
		t.Run(on, func(t *testing.T) {
			e := testkit.New(t)
			store := undoneAtCheck{e.Store.Library(), new(sync.Once), new(sync.Once), e.Library, func(err error) {
				if err != nil {
					t.Error(err)
				}
			}}
			h := harnessFor(t, e, func(d *httpapi.Deps) {
				d.Library = library.NewService(library.Deps{Store: store, Files: e.Files, Templates: e.Catalog,
					Renderer: testkit.Markdown{}, Clock: e.Clock, Publisher: e.Bus, Permissions: e.Permission, Sessions: e.Access, Quota: e.Accounts, BaseURL: e.BaseURL})
			})
			key, agent := h.Session(t, h.Machine(t, "vm0"), "agent-1")
			post, err := e.Library.Show(t.Context(), agent, library.ShowInput{Title: "Plan", RetryID: "r1",
				Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}},
				Questions:   []library.PostQuestion{{Text: "Ship?"}}})
			if err != nil {
				t.Fatal(err)
			}
			path, open := "/api/v1/questions/"+post.QuestionIDs[0]+"/wait", spec.QuestionOpen
			if on == "post" {
				path, open = "/api/v1/posts/"+post.PostID+"/answers", spec.AnswersOpen
			}
			var out struct {
				Status string `json:"status"`
			}
			if code, body := h.call(t, "GET", path+"?timeout=0", key, nil, &out); code != http.StatusOK || out.Status != open {
				t.Fatalf("deleted and brought back: %d %q %+v", code, out.Status, body)
			}
			store.undone.Do(func() { t.Error("the call never asked whether the artifact was deleted") })
		})
	}
}
