package library_test

// A wait that reads while the owner deletes the artifact and undoes it: the
// question is there again, so the wait goes on.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// undoneStore has the owner delete the artifact and undo it between a wait's
// looks at the store: around the read of the artifact and the check whether it
// was deleted, or around the read of what the session may do.
type undoneStore struct {
	library.Store
	beforeThread, beforeCheck func()
	beforePolicy, afterPolicy func()
}

func (s *undoneStore) GetThread(ctx context.Context, owner kernel.OwnerID, id string) (*library.Thread, error) {
	runOnce(&s.beforeThread)
	return s.Store.GetThread(ctx, owner, id)
}

func (s *undoneStore) WasDeleted(ctx context.Context, owner kernel.OwnerID, id string) (bool, error) {
	runOnce(&s.beforeCheck)
	return s.Store.WasDeleted(ctx, owner, id)
}

func (s *undoneStore) SessionPolicy(ctx context.Context, owner kernel.OwnerID, sessionID, artifactID string, used time.Time) (*permissiondomain.Policy, error) {
	runOnce(&s.beforePolicy)
	p, err := s.Store.SessionPolicy(ctx, owner, sessionID, artifactID, used)
	runOnce(&s.afterPolicy)
	return p, err
}

// undonePermissions is undoneStore for the permission service's own read.
type undonePermissions struct {
	library.Permissions
	store *undoneStore
}

func (p undonePermissions) Policy(ctx context.Context, v permissiondomain.Viewer, ids ...string) (*permissiondomain.Policy, error) {
	runOnce(&p.store.beforePolicy)
	out, err := p.Permissions.Policy(ctx, v, ids...)
	runOnce(&p.store.afterPolicy)
	return out, err
}

// waits are the two waits of an agent, by what they say of an open question.
var waits = map[string]func(s *library.Service, a library.Actor, post library.ShowOutput) (string, error){
	"a question": func(s *library.Service, a library.Actor, post library.ShowOutput) (string, error) {
		out, _, err := s.QuestionState(ctx, a, post.QuestionIDs[0])
		return out.Status, err
	},
	"a post": func(s *library.Service, a library.Actor, post library.ShowOutput) (string, error) {
		out, err := s.PostAnswers(ctx, a, post.PostID)
		return out.Status, err
	},
}

func askOnPost(t *testing.T, f *fixture, a library.Actor, in library.ShowInput) library.ShowOutput {
	t.Helper()
	in.Attachments = note("x")
	in.Questions = []library.PostQuestion{{Text: "Go on?"}}
	post, err := f.Library.Show(ctx, a, in)
	mustOK(t, err)
	return post
}

func TestAWaitGoesOnWhenADeleteIsUndoneWhileItReads(t *testing.T) {
	for name, wait := range waits {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			post := askOnPost(t, f, f.a, library.ShowInput{Title: "Plan", RetryID: "r1"})
			remove := func() { mustOK(t, f.Library.Delete(ctx, f.owner, post.ThreadID)) }
			undo := func() { mustOK(t, f.Library.Restore(ctx, f.owner, post.ThreadID)) }
			s := serviceWithStore(f, &undoneStore{Store: f.Store.Library(), beforeThread: remove, beforeCheck: undo})
			if status, err := wait(s, f.a, post); err != nil || status != librarydomain.QuestionOpen {
				t.Fatalf("deleted and brought back: %q, %v", status, err)
			}

			s = serviceWithStore(f, &undoneStore{Store: f.Store.Library(), beforeThread: remove})
			if _, err := wait(s, f.a, post); !kernel.Is(err, kernel.KindNotFound) || !kernel.HasReason(err, kernel.ReasonDeleted) || !strings.Contains(err.Error(), "owner deleted the artifact") {
				t.Fatalf("deleted for good: %v", err)
			}
		})
	}
}

// The permission to edit goes with the artifact and comes back with it: a
// wait that read it in between isn't told that the owner took it away. Nor
// when the undo comes only after the wait's second read: a third one settles it.
func TestAnEditorsWaitGoesOnWhenADeleteIsUndoneWhileItReads(t *testing.T) {
	for name, wait := range waits {
		for when, undoAt := range map[string]func(*undoneStore) *func(){
			"after the first read": func(s *undoneStore) *func() { return &s.afterPolicy },
			"after the second read": func(s *undoneStore) *func() {
				var undo func()
				s.beforeCheck = func() { s.beforeCheck = func() { runOnce(&undo) } }
				return &undo
			},
		} {
			t.Run(name+" "+when, func(t *testing.T) {
				f := setupTogether(t)
				f.allowEdit(t, f.ed)
				post := askOnPost(t, f.fixture, f.ed, library.ShowInput{Title: "Plan", ThreadID: f.art, RetryID: "r2", BaseVersion: 1})
				store := &undoneStore{Store: f.Store.Library(), beforePolicy: func() { mustOK(t, f.Library.Delete(ctx, f.owner, f.art)) }}
				undo := undoAt(store)
				*undo = func() { mustOK(t, f.Library.Restore(ctx, f.owner, f.art)) }
				s := library.NewService(library.Deps{Store: store, Files: f.Files, Templates: f.Catalog, Renderer: testkit.Markdown{},
					Clock: f.Clock, Publisher: f.Bus, Permissions: undonePermissions{f.Permission, store}, Sessions: f.Access,
					Quota: f.Accounts, BaseURL: f.BaseURL})
				if status, err := wait(s, f.ed, post); err != nil || status != librarydomain.QuestionOpen {
					t.Fatalf("deleted and brought back: %q, %v", status, err)
				}
				if *undo != nil {
					t.Fatal("the wait never got to the undo")
				}
			})
		}
	}
}
