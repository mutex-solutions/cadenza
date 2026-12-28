package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestPostReceiptPreservesEarlierOwnerInvitation(t *testing.T) {
	for _, level := range []string{"edit", "off"} {
		t.Run(level, func(t *testing.T) {
			f := setup(t)
			f.previously(t, f.bao, false)
			must(t, f.Sharing.SetMentionLevel(ctx, f.ana, level))
			posts, err := f.Store.Library().ListPosts(ctx, f.ana, f.artifact)
			must(t, err)
			_, err = f.Library.AddReply(ctx, f.ana, library.ReplyInput{PostID: posts[0].ID, Kind: "note", Text: "Hello @bao"})
			must(t, err)
			post := f.mentionPost(t, "Review @bao")
			got := f.Sharing.PostMentions(ctx, f.agent, post)
			if len(got) != 1 || got[0].State != "pending" {
				t.Errorf("want pending behind the owner's mention, got %+v", got)
			}
			qs := f.mentionQuestions(t)
			rows, err := f.Store.Sharing().ListSharePeople(ctx, f.ana, f.artifact)
			must(t, err)
			if len(qs) != 0 || len(rows) != 1 || rows[0].Person != f.bao || rows[0].Role != "view" {
				t.Fatalf("want one view invitation; questions=%d, people=%+v", len(qs), rows)
			}
		})
	}
}

func TestRepeatedMentionReportsCurrentMember(t *testing.T) {
	f := setup(t)
	f.gives(t, "@bao", "view")
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	first := f.mentionPost(t, "Hello @bao")
	check := func(post library.ShowOutput) {
		t.Helper()
		got := f.Sharing.PostMentions(ctx, f.agent, post)
		if len(got) != 1 || got[0].Handle != "bao" || got[0].State != "already_in" {
			t.Errorf("%s: want already_in, got %+v", post.PostID, got)
		}
	}
	check(first)
	f.mentionPost(t, "No names here")
	again := f.mentionPost(t, "Again @bao")
	check(again)
	if qs := f.mentionQuestions(t); len(qs) != 0 {
		t.Errorf("unexpected questions: %+v", qs)
	}
	check(again)
	check(first)
	rows, err := f.Store.Sharing().ListMentions(ctx, f.ana, f.artifact)
	must(t, err)
	if len(rows) != 1 || rows[0].Place != first.PostID {
		t.Fatalf("first decision changed: %+v", rows)
	}
}

func TestWorkerKeepsMemberReceiptSeparateFromInvitation(t *testing.T) {
	f := setup(t)
	f.previously(t, f.bao, false)
	invite := f.mentionPost(t, "Welcome @bao")
	must(t, f.Sharing.ProcessMentions(ctx))
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	f.mentionPost(t, "No names here")
	again := f.mentionPost(t, "Again @bao")
	must(t, f.Sharing.ProcessMentions(ctx))
	_, err := f.Sharing.SetSharePerson(ctx, library.Caller{Account: f.ana}, f.artifact, string(f.bao), sharing.PersonSet{Removed: true})
	must(t, err)
	for _, tc := range []struct {
		post library.ShowOutput
		want string
	}{{invite, "invited"}, {again, "already_in"}} {
		got := f.Sharing.PostMentions(ctx, f.agent, tc.post)
		if len(got) != 1 || got[0].State != tc.want {
			t.Errorf("want %s on retry, got %+v", tc.want, got)
		}
	}
}

func TestOwnerMentionKeepsAgentReceiptAfterRemoval(t *testing.T) {
	f := setup(t)
	f.previously(t, f.bao, false)
	post := f.mentionPost(t, "Welcome @bao")
	must(t, f.Sharing.ProcessMentions(ctx))
	c := library.Caller{Account: f.ana}
	_, err := f.Sharing.SetSharePerson(ctx, c, f.artifact, string(f.bao), sharing.PersonSet{Removed: true})
	must(t, err)
	_, err = f.Library.AddReply(ctx, f.ana, library.ReplyInput{PostID: post.PostID, Kind: "note", Text: "Check @bao again"})
	must(t, err)
	if qs := f.mentionQuestions(t); len(qs) != 1 {
		t.Fatal("no owner question")
	}
	check := func() {
		got := f.Sharing.PostMentions(ctx, f.agent, post)
		if len(got) != 1 || got[0].State != "invited" {
			t.Errorf("owner question changed the earlier agent receipt: %+v", got)
		}
	}
	check()
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
	if len(f.mentionQuestions(t)) != 1 {
		t.Fatal("the question went with the block, which the owner is not told of")
	}
	must(t, f.Sharing.DecideMention(ctx, c, f.artifact, string(f.bao), true))
	wants(t, "the owner reads", f.listed(t), []string{"@bao view invited"})
	wants(t, "who blocked them has", f.originals(t, f.bao), []string{})
	check()
}

func TestOwnerMentionReplacesOnlyAnOpenPrompt(t *testing.T) {
	f := setup(t)
	c := library.Caller{Account: f.ana}
	remove := func() {
		_, err := f.Sharing.SetSharePerson(ctx, c, f.artifact, string(f.bao), sharing.PersonSet{Removed: true})
		must(t, err)
	}
	f.gives(t, "@bao", "view")
	remove()
	posts, err := f.Store.Library().ListPosts(ctx, f.ana, f.artifact)
	must(t, err)
	write := func(text string) {
		_, err := f.Library.AddReply(ctx, f.ana, library.ReplyInput{PostID: posts[0].ID, Kind: "note", Text: text})
		must(t, err)
		if qs := f.mentionQuestions(t); len(qs) != 1 || qs[0].Excerpt != text {
			t.Fatalf("expected one current prompt: %+v", qs)
		}
	}
	write("First @bao")
	write("Again @bao")
	must(t, f.Sharing.DecideMention(ctx, c, f.artifact, string(f.bao), false))
	if len(f.mentionQuestions(t)) != 0 || len(f.listed(t)) != 0 {
		t.Fatal("Not now invited or kept asking")
	}
	write("Ask @bao")
	f.gives(t, "@bao", "view")
	remove()
	if len(f.mentionQuestions(t)) != 0 {
		t.Fatal("direct invitation left a stale prompt")
	}
}
