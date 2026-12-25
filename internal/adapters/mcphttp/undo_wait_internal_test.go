package mcphttp

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// undoneAtCheck deletes an artifact before a wait first reads it and undoes
// that before the wait asks whether it was deleted.
type undoneAtCheck struct {
	library.Store
	remove, undo func()
}

func (s *undoneAtCheck) GetThread(ctx context.Context, owner kernel.OwnerID, id string) (*library.Thread, error) {
	if remove := s.remove; remove != nil {
		s.remove = nil
		remove()
	}
	return s.Store.GetThread(ctx, owner, id)
}

func (s *undoneAtCheck) WasDeleted(ctx context.Context, owner kernel.OwnerID, id string) (bool, error) {
	if undo := s.undo; undo != nil {
		s.undo = nil
		undo()
	}
	return s.Store.WasDeleted(ctx, owner, id)
}

// The owner deletes the artifact and undoes it while a wait reads: the wait
// finds the question open, not gone.
func TestAWaitGoesOnWhenADeleteIsUndoneWhileItReads(t *testing.T) {
	for _, on := range []string{"question", "post"} {
		t.Run(on, func(t *testing.T) {
			e := testkit.New(t)
			owner, _ := e.Owner(t)
			key, a := e.Session(t, e.Machine(t, "vm"), "s1")
			post, err := e.Library.Show(t.Context(), a, library.ShowInput{Title: "Plan", RetryID: "r1",
				Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}},
				Questions:   []library.PostQuestion{{Text: "One?"}}})
			if err != nil {
				t.Fatal(err)
			}
			do := func(change func(context.Context, kernel.OwnerID, string) error) func() {
				return func() {
					if err := change(t.Context(), owner, post.ThreadID); err != nil {
						t.Error(err)
					}
				}
			}
			store := &undoneAtCheck{Store: e.Store.Library(), remove: do(e.Library.Delete), undo: do(e.Library.Restore)}
			lib := library.NewService(library.Deps{Store: store, Files: e.Files, Templates: e.Catalog, Renderer: testkit.Markdown{},
				Clock: e.Clock, Publisher: e.Bus, Permissions: e.Permission, Sessions: e.Access, Quota: e.Accounts, BaseURL: e.BaseURL})
			b := &backend{d: Deps{Access: e.Access, Library: lib, Bus: e.Bus}, client: t.Context(), key: key,
				p: &accessdomain.Principal{Owner: owner, SessionID: a.SessionID, MachineID: a.MachineID}}
			id := post.QuestionIDs[0]
			if on == "post" {
				id = post.PostID
			}
			out, err := b.Wait(t.Context(), id, 0, noPictures)
			if err != nil {
				t.Fatalf("deleted and brought back: %v", err)
			}
			status := ""
			switch x := out.(type) {
			case spec.WaitOutput:
				status = x.Status
			case spec.PostAnswers:
				status = x.Status
			}
			if status != spec.QuestionOpen || store.undo != nil {
				t.Fatalf("the wait found %+v", out)
			}
		})
	}
}
