package storetest

import (
	"reflect"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testQuestionSets: questions sent with a post keep their order and what
// they say besides the text; an answer keeps its decision, skip and send;
// a send's receipt is found by its id, once, and goes with its artifact.
func testQuestionSets(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "x", t0)
	must(t, r.CreateThread(ctx, th))
	detail := library.QuestionDetail{Key: "d2", Group: "Checkout", At: "rules", Placed: true, Attachment: 1, Block: "rules",
		Recommend: "B", Reason: "cheaper", Proposal: "Rename", ProposalHTML: "<p>Rename</p>", AskHTML: "<p>OK?</p>"}
	// Stored out of order, and one on another post.
	for _, q := range []library.Question{
		{ID: "q_c", PostID: "p_1", Ordinal: 3}, {ID: "q_a", PostID: "p_1", Ordinal: 1}, {ID: "q_b", PostID: "p_1", Ordinal: 2, Detail: detail},
		{ID: "q_other", PostID: "p_2", Ordinal: 1},
	} {
		q.Owner, q.SessionID, q.ThreadID, q.RetryID, q.Text, q.CreatedAt = owner, sID, th.ID, q.ID, "OK?", t0
		must(t, r.CreateQuestion(ctx, &q))
	}
	sessions, err := r.QuestionSessions(ctx, owner, []string{"q_b", "q_other", "missing", "q_b"})
	must(t, err)
	if len(sessions) != 2 || sessions["q_b"] != sID || sessions["q_other"] != sID {
		t.Fatalf("question sessions: %v", sessions)
	}
	if other, err := r.QuestionSessions(ctx, "another", []string{"q_b"}); err != nil || len(other) != 0 {
		t.Fatalf("another account's sessions: %v %v", other, err)
	}
	checkQuestionOrder(t, r, th.ID, detail)
	checkOpenCount(t, s, th.ID, sID)

	rep := &library.Reply{ID: "r_1", Owner: owner, ThreadID: th.ID, SessionID: sID, Kind: librarydomain.ReplyAnswer, QuestionID: "q_b",
		Decision: librarydomain.DecisionChange, Text: "Shorter", Skipped: true, SendID: "send-0001", CreatedAt: t0}
	must(t, r.CreateReply(ctx, rep))
	if got, err := r.GetReply(ctx, owner, "r_1"); err != nil || got.Decision != librarydomain.DecisionChange || !got.Skipped || got.SendID != "send-0001" {
		t.Fatalf("an answer's decision, skip and send: %+v %v", got, err)
	}
	checkReceipts(t, r, th)
}

func checkQuestionOrder(t *testing.T, r library.Store, threadID string, detail library.QuestionDetail) {
	t.Helper()
	qs, err := r.ListPostQuestions(ctx, owner, "p_1")
	must(t, err)
	if len(qs) != 3 || qs[0].ID+qs[1].ID+qs[2].ID != "q_aq_bq_c" {
		t.Fatalf("the post's questions in order: %+v", qs)
	}
	if qs[1].Detail != detail || qs[1].Ordinal != 2 || qs[0].Detail != (library.QuestionDetail{}) {
		t.Fatalf("what a question says besides its text: %+v", qs[1])
	}
	if got, err := r.GetQuestion(ctx, owner, "q_b"); err != nil || got.Detail != detail {
		t.Fatalf("GetQuestion: %+v %v", got, err)
	}
	if all, err := r.ListQuestions(ctx, owner, threadID); err != nil || len(all) != 4 || all[0].ID+all[1].ID+all[2].ID+all[3].ID != "q_aq_bq_cq_other" {
		t.Fatalf("ListQuestions keeps the questions of one version together, in their order: %+v %v", all, err)
	}
	if others, err := r.ListPostQuestions(ctx, "o_someone_else", "p_1"); err != nil || len(others) != 0 {
		t.Fatalf("another account's read: %+v %v", others, err)
	}
}

func checkReceipts(t *testing.T, r library.Store, th *library.Thread) {
	t.Helper()
	threadID := th.ID
	rc := &library.AnswerReceipt{Owner: owner, SendID: "send-0001", ThreadID: threadID, Fingerprint: "f1", Result: `[{"reply":"r_1"}]`, CreatedAt: t0}
	must(t, r.CreateAnswerReceipt(ctx, rc))
	got, err := r.GetAnswerReceipt(ctx, owner, "", "send-0001")
	must(t, err)
	got.CreatedAt = got.CreatedAt.UTC()
	want := *rc
	want.CreatedAt = t0.UTC().Truncate(time.Millisecond)
	if !reflect.DeepEqual(*got, want) {
		t.Fatalf("receipt %+v, want %+v", *got, want)
	}
	if err := r.CreateAnswerReceipt(ctx, rc); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a send id stored twice: %v", err)
	}
	if _, err := r.GetAnswerReceipt(ctx, "o_someone_else", "", "send-0001"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("another account's receipt: %v", err)
	}
	if _, err := r.GetAnswerReceipt(ctx, owner, "", "send-0002"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("an unknown send: %v", err)
	}
	// The same id is another account's own send.
	other := *rc
	other.Owner = "o_someone_else"
	must(t, r.CreateAnswerReceipt(ctx, &other))
	must(t, r.RemoveArtifact(ctx, th, t0.Add(time.Hour)))
	_, err = r.PurgeArtifact(ctx, owner, threadID, library.ContentFiles{})
	must(t, err)
	if _, err := r.GetAnswerReceipt(ctx, owner, "", "send-0001"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the receipt outlived its artifact: %v", err)
	}
	if _, err := r.GetAnswerReceipt(ctx, "o_someone_else", "", "send-0001"); err != nil {
		t.Fatalf("purging took another account's receipt: %v", err)
	}
}

// checkOpenCount: a session's open questions are counted, and only its own.
func checkOpenCount(t *testing.T, s Store, threadID, sID string) {
	t.Helper()
	r := s.Library()
	before, err := r.CountOpenQuestions(ctx, owner, sID)
	must(t, err)
	for i, q := range []library.Question{
		{ID: "q_open1", SessionID: sID, Status: librarydomain.QuestionOpen}, {ID: "q_open2", SessionID: sID, Status: librarydomain.QuestionOpen},
		{ID: "q_done", SessionID: sID, Status: librarydomain.QuestionAnswered}, {ID: "q_theirs", SessionID: "s_other", Status: librarydomain.QuestionOpen},
	} {
		q.Owner, q.ThreadID, q.PostID, q.Ordinal, q.RetryID, q.Text, q.CreatedAt = owner, threadID, "p_3", i+1, q.ID, "OK?", t0
		must(t, r.CreateQuestion(ctx, &q))
	}
	if got, err := r.CountOpenQuestions(ctx, owner, sID); err != nil || got != before+2 {
		t.Fatalf("open questions of the session: %d, want %d (%v)", got, before+2, err)
	}
}
