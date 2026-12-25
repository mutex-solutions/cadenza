package mcphttp

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// policyRead calls after once a read has found what the session may do.
type policyRead struct {
	library.Store
	after func()
}

func (s policyRead) SessionPolicy(ctx context.Context, owner kernel.OwnerID, sessionID, artifactID string, used time.Time) (*permissiondomain.Policy, error) {
	p, err := s.Store.SessionPolicy(ctx, owner, sessionID, artifactID, used)
	s.after()
	return p, err
}

func (s policyRead) MadeBy(ctx context.Context, owner kernel.OwnerID, sessionID string, ids []string, used time.Time) (map[string]bool, bool, error) {
	made, live, err := s.Store.MadeBy(ctx, owner, sessionID, ids, used)
	s.after()
	return made, live, err
}

// One of a post's two questions is answered when the session ends: its wait
// says that the session ended and gives nothing, however it finds out.
func TestASessionEndedWithOneAnswerInGetsNothing(t *testing.T) {
	never := func(string) bool { t.Error("the wait went on"); return false }
	for name, wait := range map[string]func(b *backend, post, question string, afterRead *func(), revoke func()) (any, error){
		"the wait is stopped": func(b *backend, post, _ string, _ *func(), revoke func()) (any, error) {
			return b.waitPost(t.Context(), t.Context(), post, time.Now().Add(time.Hour), func(string) bool { revoke(); return false })
		},
		"at the time-out": func(b *backend, post, _ string, afterRead *func(), revoke func()) (any, error) {
			*afterRead = revoke
			return b.waitPost(t.Context(), t.Context(), post, time.Now(), never)
		},
		"before the next read": func(b *backend, post, _ string, _ *func(), revoke func()) (any, error) {
			return b.waitPost(t.Context(), t.Context(), post, time.Now().Add(time.Hour), func(string) bool { revoke(); return true })
		},
		"a wait on the question": func(b *backend, _, question string, _ *func(), revoke func()) (any, error) {
			revoke()
			return b.Wait(t.Context(), question, time.Hour)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := testkit.New(t)
			owner, _ := e.Owner(t)
			key, a := e.Session(t, e.Machine(t, "vm"), "s1")
			post, err := e.Library.Show(t.Context(), a, library.ShowInput{Title: "Plan", RetryID: "r1",
				Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}},
				Questions:   []library.PostQuestion{{Text: "One?"}, {Text: "Two?"}}})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.Library.Answer(t.Context(), owner, post.QuestionIDs[0], library.AnswerInput{Text: "yes"}); err != nil {
				t.Fatal(err)
			}
			afterRead := func() {}
			lib := library.NewService(library.Deps{Store: policyRead{e.Store.Library(), func() { afterRead() }}, Files: e.Files, Templates: e.Catalog, Renderer: testkit.Markdown{},
				Clock: e.Clock, Publisher: e.Bus, Permissions: e.Permission, Sessions: e.Access, Quota: e.Accounts, BaseURL: e.BaseURL})
			b := &backend{d: Deps{Access: e.Access, Library: lib, Bus: e.Bus}, client: t.Context(), key: key,
				p: &accessdomain.Principal{Owner: owner, SessionID: a.SessionID, MachineID: a.MachineID}}
			out, err := wait(b, post.PostID, post.QuestionIDs[0], &afterRead, func() {
				if err := e.Access.RevokeSession(t.Context(), owner, a.SessionID); err != nil {
					t.Fatal(err)
				}
			})
			if !kernel.Is(err, kernel.KindUnauthorized) {
				t.Fatalf("the ended session got %+v, %v", out, err)
			}
		})
	}
}
