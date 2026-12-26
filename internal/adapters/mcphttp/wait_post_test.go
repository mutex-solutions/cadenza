package mcphttp

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A wait on a post that ends before all answers are in leaves the ones it saw
// alone: they stay in the inbox and can be taken back.
func TestWaitPostPicksUpOnlyWhatItReturns(t *testing.T) {
	ctx := context.Background()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	key, a := e.Session(t, e.Machine(t, "vm"), "s1")
	post, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Plan", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}},
		Questions:   []library.PostQuestion{{Text: "One?"}, {Text: "Two?"}}})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := e.Library.Answer(ctx, owner, post.QuestionIDs[0], library.AnswerInput{Text: "yes"})
	if err != nil {
		t.Fatal(err)
	}
	b := &backend{d: Deps{Access: e.Access, Library: e.Library}, key: key, p: &accessdomain.Principal{Owner: owner, SessionID: a.SessionID, MachineID: a.MachineID}}
	naps := 0
	if out, err := b.waitPost(ctx, ctx, post.PostID, time.Now().Add(time.Hour), noPictures, func(string) (int64, bool) { naps++; return 0, false }); out != nil || !kernel.Is(err, kernel.KindUnavailable) || naps != 1 {
		t.Fatalf("%d naps, %+v, %v", naps, out, err)
	}
	if err := e.Library.TakeBack(ctx, owner, rep.ReplyID); err != nil {
		t.Fatalf("an answer the agent never got can't be taken back: %v", err)
	}
	if _, err := e.Library.Answer(ctx, owner, post.QuestionIDs[0], library.AnswerInput{Text: "no"}); err != nil {
		t.Fatal(err)
	}
	// At the deadline the call returns what there is, and that is picked up.
	out, err := b.waitPost(ctx, ctx, post.PostID, time.Now(), noPictures, nil)
	if st, ok := out.(spec.PostAnswers); err != nil || !ok || st.Open != 1 || st.Items[0].Answer == nil {
		t.Fatalf("at the deadline: %+v %v", out, err)
	} else if err := e.Library.TakeBack(ctx, owner, st.Items[0].Answer.ID); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a returned answer is not picked up: %v", err)
	}
}
