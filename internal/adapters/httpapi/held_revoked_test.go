package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A session the person revokes while its call is held doesn't learn what
// happened to its question, whether it waits on the question or on its post.
func TestARevokedSessionsHeldCallGetsNoAnswer(t *testing.T) {
	for _, on := range []string{"question", "post"} {
		t.Run(on, func(t *testing.T) {
			h := newHarness(t)
			owner, _ := h.Owner(t)
			key, agent := h.Session(t, h.Machine(t, "vm0"), "agent-1")
			post, err := h.Library.Show(t.Context(), agent, library.ShowInput{Title: "Plan", RetryID: "r1",
				Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}},
				Questions:   []library.PostQuestion{{Text: "Ship?"}}})
			if err != nil {
				t.Fatal(err)
			}
			path := "/api/v1/questions/" + post.QuestionIDs[0] + "/wait"
			if on == "post" {
				path = "/api/v1/posts/" + post.PostID + "/answers"
			}
			type result struct {
				code int
				said string
			}
			ended := make(chan result, 1)
			go func() {
				var out json.RawMessage
				code, body := h.call(t, "GET", path+"?timeout=20", key, nil, &out)
				ended <- result{code, string(out) + body.Message}
			}()
			waitSubscribers(h.Bus, 1)
			if err := h.Access.RevokeSession(t.Context(), owner, agent.SessionID); err != nil {
				t.Fatal(err)
			}
			if err := h.Library.Dismiss(t.Context(), owner, post.QuestionIDs[0]); err != nil {
				t.Fatal(err)
			}
			if got := <-ended; got.code != http.StatusUnauthorized || strings.Contains(got.said, "dismissed") {
				t.Fatalf("the revoked session's call: %+v", got)
			}
		})
	}
}

// revokedAfterRead revokes the session once a read has found that it may have
// the answer, before the call gives it.
type revokedAfterRead struct {
	library.Store
	revoke func(ctx context.Context, owner kernel.OwnerID, sessionID string) error
}

func (s revokedAfterRead) SessionPolicy(ctx context.Context, owner kernel.OwnerID, sessionID, artifactID string, used time.Time) (*permissiondomain.Policy, error) {
	p, err := s.Store.SessionPolicy(ctx, owner, sessionID, artifactID, used)
	if err == nil {
		err = s.revoke(ctx, owner, sessionID)
	}
	return p, err
}

func (s revokedAfterRead) MadeBy(ctx context.Context, owner kernel.OwnerID, sessionID string, ids []string, used time.Time) (map[string]bool, bool, error) {
	made, live, err := s.Store.MadeBy(ctx, owner, sessionID, ids, used)
	if err == nil {
		err = s.revoke(ctx, owner, sessionID)
	}
	return made, live, err
}

func (s revokedAfterRead) WaitedAnswer(ctx context.Context, owner kernel.OwnerID, questionID string, used time.Time) (*library.WaitedAnswer, error) {
	ans, err := s.Store.WaitedAnswer(ctx, owner, questionID, used)
	if err == nil {
		err = s.revoke(ctx, owner, ans.SessionID)
	}
	return ans, err
}

// The answer was there before the session ended, which happens while the held
// call is about to give it.
func TestASessionRevokedAsItsHeldCallAnswersGetsNothing(t *testing.T) {
	for _, on := range []string{"question", "post"} {
		t.Run(on, func(t *testing.T) {
			e := testkit.New(t)
			h := harnessFor(t, e, func(d *httpapi.Deps) {
				d.Library = library.NewService(library.Deps{Store: revokedAfterRead{e.Store.Library(), e.Access.RevokeSession}, Files: e.Files, Templates: e.Catalog,
					Renderer: testkit.Markdown{}, Clock: e.Clock, Publisher: e.Bus, Permissions: e.Permission, Sessions: e.Access, Quota: e.Accounts, BaseURL: e.BaseURL})
			})
			owner, _ := h.Owner(t)
			key, agent := h.Session(t, h.Machine(t, "vm0"), "agent-1")
			post, err := e.Library.Show(t.Context(), agent, library.ShowInput{Title: "Plan", RetryID: "r1",
				Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}},
				Questions:   []library.PostQuestion{{Text: "Ship?"}}})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.Library.Answer(t.Context(), owner, post.QuestionIDs[0], library.AnswerInput{Text: "ship it"}); err != nil {
				t.Fatal(err)
			}
			path := "/api/v1/questions/" + post.QuestionIDs[0] + "/wait"
			if on == "post" {
				path = "/api/v1/posts/" + post.PostID + "/answers"
			}
			var out json.RawMessage
			if code, body := h.call(t, "GET", path+"?timeout=20", key, nil, &out); code != http.StatusUnauthorized {
				t.Fatalf("the revoked session's call: %d %s%s", code, out, body.Message)
			}
		})
	}
}
