// A failure after the first reply has reached storage must roll back the receipt and events too.
package httpapi_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type failSecondReply struct {
	library.Store
	writes int
}

func (s *failSecondReply) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(ctx, func(r library.Repo) error { return fn(replyFault{Repo: r, s: s}) })
}

type replyFault struct {
	library.Repo
	s *failSecondReply
}

func (r replyFault) CreateReply(ctx context.Context, x *library.Reply) error {
	r.s.writes++
	if r.s.writes == 2 {
		return kernel.Unavailable("second reply failed")
	}
	return r.Repo.CreateReply(ctx, x)
}

func TestQuestionQueueFailureAfterFirstWrite(t *testing.T) {
	d := newQuestionDesk(t)
	p, first, last := d.pair(t)
	fault := &failSecondReply{Store: d.Store.Library()}
	lib := library.NewService(library.Deps{Store: fault, Files: d.Files, Templates: d.Catalog, Renderer: testkit.Markdown{},
		Clock: d.Clock, Publisher: d.Bus, Permissions: d.Permission, Sessions: d.Access, Quota: d.Accounts, BaseURL: d.BaseURL})
	broken := d
	broken.api = questionAPI(t, d.Env, lib)
	before := d.seq(t)
	body := questionFields{"send_id": "s_disk_error", "answers": []questionFields{{"question_id": first, "text": "Wide"}, {"question_id": last, "text": "Tall"}}}
	if code := broken.call(t, d.owner, "threads/"+p.ThreadID+"/answers", body, nil); code != 503 || fault.writes != 2 {
		t.Fatalf("got %d after %d writes, want failure at second reply", code, fault.writes)
	}
	if v := d.view(t, p.ThreadID); v.Thread.Open != 2 || len(v.Replies) != 0 || len(d.inbox(t).Items) != 0 || d.seq(t) != before {
		t.Fatalf("partial commit: %+v", v)
	}
	retry := d.send(t, p.ThreadID, body)
	if retry.Replayed || retry.Open != 0 || len(retry.Replies) != 2 || len(d.inbox(t).Items) != 2 {
		t.Fatalf("retry after failure: %+v", retry)
	}
}
