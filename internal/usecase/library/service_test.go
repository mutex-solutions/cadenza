package library_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

var ctx = context.Background()

type fixture struct {
	*testkit.Env
	owner kernel.OwnerID
	mk    string
	a     library.Actor
}

func setup(t *testing.T) *fixture {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	mk := e.Machine(t, "vm-03")
	_, a := e.Session(t, mk, "session-1")
	return &fixture{Env: e, owner: owner, mk: mk, a: a}
}

func (f *fixture) uiChange(t *testing.T) library.AttachmentInput {
	return f.uiChangeBy(t, f.a)
}

// uiChangeBy is uiChange with files a uploaded.
func (f *fixture) uiChangeBy(t *testing.T, a library.Actor) library.AttachmentInput {
	before := f.UploadAs(t, a, "before.webp", media.TypeWebP, []byte("before-bytes"))
	after := f.UploadAs(t, a, "after.webp", media.TypeWebP, []byte("after-bytes"))
	data, _ := json.Marshal(map[string]any{
		"summary": "Promo field below total; one step instead of two.",
		"before":  map[string]any{"file": before},
		"after":   map[string]any{"file": after},
		"changes": []string{"Promo field moved", "Step 2 removed"},
	})
	return library.AttachmentInput{Template: "ui-change", Data: data}
}

func TestShowCreatesThreadAndIsIdempotent(t *testing.T) {
	f := setup(t)
	sub := f.Bus.Subscribe(10)
	defer sub.Close()
	in := library.ShowInput{Title: "Checkout redesign", Summary: "**Done**", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}}
	out, err := f.Library.Show(ctx, f.a, in)
	if err != nil {
		t.Fatal(err)
	}
	if !kernel.HasPrefix(out.ThreadID, "t") || !kernel.HasPrefix(out.PostID, "p") || out.URL != "https://cadenza.test/a/"+out.ThreadID {
		t.Fatalf("output %+v", out)
	}
	kinds := []string{(<-sub.C).Kind, (<-sub.C).Kind}
	if kinds[0] != eventlogdomain.EventThreadCreated || kinds[1] != eventlogdomain.EventPostAdded {
		t.Fatalf("events %v", kinds)
	}
	again, err := f.Library.Show(ctx, f.a, in)
	if err != nil || !reflect.DeepEqual(again, out) {
		t.Fatalf("retry must return the same result: %+v %v", again, err)
	}
	v, err := f.Library.ThreadView(ctx, f.owner, out.ThreadID)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Posts) != 1 || v.Posts[0].SummaryHTML != "<p>**Done**</p>" || v.Thread.Machine != "vm-03" || v.Thread.Agent != "claude-code" {
		t.Fatalf("view %+v", v)
	}
	att := v.Posts[0].Attachments[0]
	if att.Template != "ui-change" || att.Version != 1 || !strings.Contains(string(att.Data), `"html"`) {
		t.Fatalf("attachment view %+v", att)
	}
}

func TestShowContinuesLatestThreadAndHonoursNew(t *testing.T) {
	f := setup(t)
	first, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Task A", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	// Nothing is guessed from titles: even the same
	// title is a new artifact; naming the artifact adds a version.
	second, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "task a", RetryID: "r2", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if err != nil || second.ThreadID == first.ThreadID {
		t.Fatalf("the same title without --artifact should be a new artifact: %+v %v", second, err)
	}
	other, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Stock report", RetryID: "r2b", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if err != nil || other.ThreadID == first.ThreadID {
		t.Fatalf("unrelated work should be a new artifact: %+v %v", other, err)
	}
	third, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Task B", NewThread: true, RetryID: "r3", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if third.ThreadID == first.ThreadID {
		t.Fatal("--new must start a thread")
	}
	fourth, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "back", ThreadID: first.ThreadID, RetryID: "r4", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if fourth.ThreadID != first.ThreadID {
		t.Fatal("explicit thread id ignored")
	}
	v, _ := f.Library.ThreadView(ctx, f.owner, first.ThreadID)
	if len(v.Posts) != 2 || v.Posts[1].Seq != 2 || v.Thread.Title != "Task A" {
		t.Fatalf("posts %+v", v.Posts)
	}
	if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", ThreadID: first.ThreadID, NewThread: true, RetryID: "r5", Attachments: []library.AttachmentInput{f.uiChange(t)}}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("thread id with --new accepted")
	}
}

func TestShowValidation(t *testing.T) {
	f := setup(t)
	file := f.UploadAs(t, f.a, "report.html", media.TypeHTML, []byte("<!doctype html><p>hi"))
	missing := media.FileRef{SHA256: strings.Repeat("c", 64), Size: 5, Type: media.TypePDF, Name: "x.pdf"}
	cases := map[string]library.ShowInput{
		"no title":       {RetryID: "r", Attachments: []library.AttachmentInput{{File: &file}}},
		"no retry":       {Title: "x", Attachments: []library.AttachmentInput{{File: &file}}},
		"no attachments": {Title: "x", RetryID: "r"},
		"both kinds":     {Title: "x", RetryID: "r", Attachments: []library.AttachmentInput{{Template: "ui-change", File: &file}}},
		"empty":          {Title: "x", RetryID: "r", Attachments: []library.AttachmentInput{{}}},
		"bad template":   {Title: "x", RetryID: "r", Attachments: []library.AttachmentInput{{Template: "ui-change", Data: json.RawMessage(`{}`)}}},
		"not uploaded":   {Title: "x", RetryID: "r", Attachments: []library.AttachmentInput{{File: &missing}}},
		"long title":     {Title: strings.Repeat("x", library.MaxTitle+1), RetryID: "r", Attachments: []library.AttachmentInput{{File: &file}}},
	}
	for name, in := range cases {
		if _, err := f.Library.Show(ctx, f.a, in); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: want invalid, got %v", name, err)
		}
	}
	if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r", Attachments: []library.AttachmentInput{{Template: "nope", Data: json.RawMessage(`{}`)}}}); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("unknown template: %v", err)
	}
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Perf report", RetryID: "ok", Attachments: []library.AttachmentInput{{File: &file}}})
	if err != nil {
		t.Fatalf("plain file post: %v", err)
	}
	v, _ := f.Library.ThreadView(ctx, f.owner, out.ThreadID)
	if v.Posts[0].Attachments[0].File == nil || v.Posts[0].Attachments[0].File.Name != "report.html" {
		t.Fatal("file attachment lost")
	}
}

func TestOptionsTemplateAsksAQuestion(t *testing.T) {
	f := setup(t)
	data := json.RawMessage(`{"question":"Which layout?","options":[{"title":"Single column","text":"simpler"},{"title":"Two columns","text":"denser"}],"recommendation":{"tone":"info","text":"Single column"}}`)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Layout", RetryID: "r1", Attachments: []library.AttachmentInput{{Template: "options", Data: data}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.Snapshot(ctx, f.owner, out.ThreadID, 0); !kernel.Is(err, kernel.KindConflict) {
		t.Errorf("question snapshot: %v", err)
	}
	if out.QuestionID == "" {
		t.Fatal("options post must create a question")
	}
	again, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Layout", RetryID: "r1", Attachments: []library.AttachmentInput{{Template: "options", Data: data}}})
	if again.QuestionID != out.QuestionID {
		t.Fatal("retry must return the same question")
	}
	st, _, _ := f.Library.QuestionState(ctx, f.a, out.QuestionID)
	if st.Status != librarydomain.QuestionOpen {
		t.Fatal("question not open")
	}
	v, _ := f.Library.ThreadView(ctx, f.owner, out.ThreadID)
	if !v.Posts[0].QuestionOnly {
		t.Error("options post not marked as a question")
	}
	item := f.page(t, library.Query{}).Items[0]
	if item.QuestionOnly == nil || !*item.QuestionOnly {
		t.Error("options row not marked as a question")
	}
	if len(v.Questions) != 1 || len(v.Questions[0].Choices) != 2 || v.Questions[0].PostID != out.PostID {
		t.Fatalf("question %+v", v.Questions)
	}
}

func TestAskAnswerWaitResponsesAck(t *testing.T) {
	f := setup(t)
	show, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{PostID: show.PostID, Text: "Keep promo visible?", Choices: []string{"yes", "no"}, Waiting: true, RetryID: "q1"})
	if err != nil || ask.ThreadID != show.ThreadID {
		t.Fatalf("ask: %+v %v", ask, err)
	}
	if again, _ := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Keep promo visible?", RetryID: "q1"}); again.QuestionID != ask.QuestionID {
		t.Fatal("ask retry made a duplicate")
	}
	st, _, err := f.Library.QuestionState(ctx, f.a, ask.QuestionID)
	if err != nil || st.Status != librarydomain.QuestionOpen || st.Answer != nil {
		t.Fatalf("open state %+v %v", st, err)
	}
	photo := f.Upload("photo.webp", media.TypeWebP, []byte("photo"))
	if err := f.Files.Confirm(ctx, f.owner, []media.FileRef{photo}); err != nil {
		t.Fatal(err)
	}
	photo.Name = "promo.webp" // the reply's own name for bytes stored under another
	if _, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Choice: "maybe"}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("answer outside choices accepted")
	}
	if _, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Choice: "yes", Text: "and make it bold", Files: []media.FileRef{photo}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Choice: "no"}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatal("answering twice")
	}
	st, _, _ = f.Library.QuestionState(ctx, f.a, ask.QuestionID)
	if st.Status != librarydomain.QuestionAnswered || st.Answer == nil || st.Answer.Choice != "yes" || st.Answer.Question != "Keep promo visible?" ||
		len(st.Answer.Files) != 1 || st.Answer.Files[0].URL != "https://blobs.test/get/"+photo.SHA256+"/promo.webp" {
		t.Fatalf("answered state %+v", st.Answer)
	}
	resp, err := f.Library.Responses(ctx, f.a)
	if err != nil || len(resp.Items) != 1 || resp.Items[0].Kind != librarydomain.ReplyAnswer || !strings.HasPrefix(resp.NextStep, "Use the answers") {
		t.Fatalf("responses %+v %v", resp, err)
	}
	// Not acknowledged yet: still there.
	if again, _ := f.Library.Responses(ctx, f.a); len(again.Items) != 1 {
		t.Fatal("responses must stay until acknowledged")
	}
	if err := f.Library.Ack(ctx, f.a, resp.Cursor); err != nil {
		t.Fatal(err)
	}
	if err := f.Library.Ack(ctx, f.a, resp.Cursor-1); err != nil {
		t.Fatal("acknowledging an older cursor is a no-op")
	}
	after, _ := f.Library.Responses(ctx, f.a)
	if len(after.Items) != 0 || !strings.HasPrefix(after.NextStep, "Nothing new") {
		t.Fatalf("after ack %+v", after)
	}
	v, _ := f.Library.ThreadView(ctx, f.owner, show.ThreadID)
	if !v.Replies[0].Delivered {
		t.Fatal("reply not marked delivered")
	}
}

func TestReplaceAndDismiss(t *testing.T) {
	f := setup(t)
	q1, _ := f.Library.Ask(ctx, f.a, library.AskInput{Title: "Task", Text: "Use Postgres?", RetryID: "q1"})
	q2, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Use Postgres 17?", Replaces: q1.QuestionID, RetryID: "q2"})
	if err != nil || q2.ThreadID != q1.ThreadID {
		t.Fatalf("replace: %+v %v", q2, err)
	}
	st, _, _ := f.Library.QuestionState(ctx, f.a, q1.QuestionID)
	if st.Status != librarydomain.QuestionReplaced || st.ReplacedBy != q2.QuestionID {
		t.Fatalf("replaced state %+v", st)
	}
	if err := f.Library.Dismiss(ctx, f.owner, q2.QuestionID); err != nil {
		t.Fatal(err)
	}
	st, _, _ = f.Library.QuestionState(ctx, f.a, q2.QuestionID)
	if st.Status != librarydomain.QuestionDismissed {
		t.Fatal("dismiss lost")
	}
	if _, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "x", Replaces: q2.QuestionID, RetryID: "q3"}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("replacing a closed question: %v", err)
	}
	if _, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "x", Choices: []string{"a", "a"}, RetryID: "q4"}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("duplicate choices accepted")
	}
}

// At the default level another machine sees the thread is listed (it answers
// "ask", forbidden) but can neither continue it nor reach its questions.
func TestOtherMachinesCannotSeeThreads(t *testing.T) {
	f := setup(t)
	show, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	ask, _ := f.Library.Ask(ctx, f.a, library.AskInput{Text: "q?", RetryID: "q1"})
	otherMK := f.Machine(t, "vm-04")
	_, other := f.Session(t, otherMK, "session-x")
	if _, err := f.Library.Show(ctx, other, library.ShowInput{Title: "x", ThreadID: show.ThreadID, RetryID: "r9", Attachments: []library.AttachmentInput{{Template: "progress", Data: json.RawMessage(`{"summary":"x"}`)}}}); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatal("another machine posted to the thread")
	}
	if _, _, err := f.Library.QuestionState(ctx, other, ask.QuestionID); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatal("another machine read the question")
	}
	if _, err := f.Library.Done(ctx, other, show.ThreadID, ""); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatal("another machine finished the thread")
	}
	list, _ := f.Library.AgentThreads(ctx, other)
	if len(list.Threads) != 0 {
		t.Fatal("another machine listed the thread")
	}
}

func TestAdoptionMovesUndeliveredReplies(t *testing.T) {
	f := setup(t)
	show, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if _, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: show.PostID, Kind: librarydomain.ReplyNote, Text: "looks good"}); err != nil {
		t.Fatal(err)
	}
	// Another session on the same machine while the holder is live: it may
	// not take the thread over, and the note stays with the holder.
	_, next := f.Session(t, f.mk, "session-2")
	if list, _ := f.Library.AgentThreads(ctx, next); len(list.Threads) != 0 {
		t.Fatal("a live session's thread is not another session's to continue")
	}
	round2 := library.ShowInput{Title: "round 2", ThreadID: show.ThreadID, RetryID: "r2", Attachments: []library.AttachmentInput{f.uiChange(t)}}
	if _, err := f.Library.Show(ctx, next, round2); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("posting into a live session's thread: %v", err)
	}
	if r, _ := f.Library.Responses(ctx, f.a); len(r.Items) != 1 {
		t.Fatal("undelivered replies stay with a live session")
	}
	// After /clear, however long the first session is idle: the same
	// agent's new session is another session. Nothing is its to continue,
	// and nothing that waited moves to it.
	f.Clock.Advance(24 * time.Hour)
	if list, _ := f.Library.AgentThreads(ctx, next); len(list.Threads) != 0 {
		t.Fatal("a new session lists the first one's thread as its own")
	}
	if _, err := f.Library.Show(ctx, next, round2); !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "--edit") {
		t.Fatalf("posting into the first session's thread: %v", err)
	}
	if r, _ := f.Library.Responses(ctx, next); len(r.Items) != 0 {
		t.Fatalf("the new session received what waited for the first: %+v", r)
	}
	if old, _ := f.Library.Responses(ctx, f.a); len(old.Items) != 1 || old.Items[0].Text != "looks good" {
		t.Fatalf("the note stays with the session it was for: %+v", old)
	}
}

func TestVerdictsCommentsAndAgentReply(t *testing.T) {
	f := setup(t)
	show, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	c, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: show.PostID, Kind: librarydomain.ReplyComment, Text: "move left", Spot: &library.Spot{Attachment: 0, X: 0.2, Y: 0.4}})
	if err != nil {
		t.Fatal(err)
	}
	bad := map[string]library.ReplyInput{
		"comment without spot": {PostID: show.PostID, Kind: librarydomain.ReplyComment, Text: "x"},
		"spot out of range":    {PostID: show.PostID, Kind: librarydomain.ReplyComment, Text: "x", Spot: &library.Spot{Attachment: 5}},
		"empty note":           {PostID: show.PostID, Kind: librarydomain.ReplyNote},
		"bad verdict":          {PostID: show.PostID, Kind: librarydomain.ReplyVerdict, Verdict: "meh"},
		"bad kind":             {PostID: show.PostID, Kind: librarydomain.ReplyAnswer, Text: "x"},
		"bad extra":            {PostID: show.PostID, Kind: librarydomain.ReplyNote, Text: "x", Extra: json.RawMessage(`{`)},
	}
	for name, in := range bad {
		if _, err := f.Library.AddReply(ctx, f.owner, in); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: want invalid, got %v", name, err)
		}
	}
	if _, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: show.PostID, Kind: librarydomain.ReplyVerdict, Verdict: librarydomain.VerdictRequestChanges}); err != nil {
		t.Fatal(err)
	}
	v, _ := f.Library.ThreadView(ctx, f.owner, show.ThreadID)
	if v.Thread.Status != librarydomain.ThreadChangesRequested {
		t.Fatalf("status %s", v.Thread.Status)
	}
	resp, _ := f.Library.Responses(ctx, f.a)
	if len(resp.Items) != 2 || !strings.HasPrefix(resp.NextStep, "Changes requested") || resp.Items[0].Spot == nil {
		t.Fatalf("responses %+v", resp)
	}
	if err := f.Library.AgentReply(ctx, f.a, c.ReplyID, "fixed in round 2"); err != nil {
		t.Fatal(err)
	}
	if err := f.Library.AgentReply(ctx, f.a, c.ReplyID, ""); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("empty agent reply accepted")
	}
	if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", ThreadID: show.ThreadID, RetryID: "r2", Attachments: []library.AttachmentInput{f.uiChange(t)}}); err != nil {
		t.Fatal(err)
	}
	v, _ = f.Library.ThreadView(ctx, f.owner, show.ThreadID)
	if v.Thread.Status != librarydomain.ThreadActive || v.Replies[0].AgentReply != "fixed in round 2" {
		t.Fatalf("after round 2: %s %+v", v.Thread.Status, v.Replies[0])
	}
	if _, err := f.Library.Done(ctx, f.a, "", "all fixed"); err != nil { // the session's latest thread
		t.Fatal(err)
	}
	if err := f.Library.SetThreadStatus(ctx, f.owner, show.ThreadID, library.ThreadStatusInput{Status: librarydomain.ThreadArchived}); err != nil {
		t.Fatal(err)
	}
	inbox, _ := f.Library.Inbox(ctx, f.owner, false)
	all, _ := f.Library.Inbox(ctx, f.owner, true)
	if len(inbox.Threads) != 0 || len(all.Threads) != 1 || all.Threads[0].Status != librarydomain.ThreadArchived {
		t.Fatal("archive")
	}
	if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", ThreadID: show.ThreadID, RetryID: "r3", Attachments: []library.AttachmentInput{f.uiChange(t)}}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatal("posting to an archived thread")
	}
	// Without an explicit thread, the agent starts a new one.
	next, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Next task", RetryID: "r4", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if err != nil || next.ThreadID == show.ThreadID {
		t.Fatal("archived thread must not be continued implicitly")
	}
}

func TestMarkRead(t *testing.T) {
	f := setup(t)
	show, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	inbox, _ := f.Library.Inbox(ctx, f.owner, false)
	if !inbox.Threads[0].Unread {
		t.Fatal("new thread must be unread")
	}
	f.Clock.Advance(time.Second)
	if err := f.Library.MarkRead(ctx, f.owner, show.ThreadID); err != nil {
		t.Fatal(err)
	}
	inbox, _ = f.Library.Inbox(ctx, f.owner, false)
	if inbox.Threads[0].Unread {
		t.Fatal("marked read")
	}
	f.Clock.Advance(time.Second)
	if _, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "q?", RetryID: "q1"}); err != nil {
		t.Fatal(err)
	}
	inbox, _ = f.Library.Inbox(ctx, f.owner, false)
	if !inbox.Threads[0].Unread {
		t.Fatal("a new question makes it unread again")
	}
	if err := f.Library.MarkRead(ctx, f.owner, "t_missing"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal("unknown thread")
	}
}

// Reading tells the owner's other devices once, with the time it was read, and
// with no thread: an app that doesn't know the event asks for nothing again.
func TestReadingTellsTheOwnersOtherDevices(t *testing.T) {
	f := setup(t)
	show, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if err != nil {
		t.Fatal(err)
	}
	f.Clock.Advance(time.Second)
	sub := f.Bus.Subscribe(8)
	defer sub.Close()
	for range 2 {
		if err := f.Library.MarkRead(ctx, f.owner, show.ThreadID); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case e := <-sub.C:
		if e.Kind != eventlogdomain.EventDeviceChanged || e.RefID != show.ThreadID || e.ThreadID != "" || e.Owner != f.owner || !e.At.Equal(f.Clock.Now()) {
			t.Fatalf("event %+v", e)
		}
	default:
		t.Fatal("the other devices are not told")
	}
	select {
	case e := <-sub.C:
		t.Fatalf("reading what is read already must record nothing, got %+v", e)
	default:
	}
}

func TestNotificationTitlesAreOneLine(t *testing.T) {
	f := setup(t)
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Keep promo?", Notify: "Keep\n\u202epromo?", RetryID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	info, err := f.Library.Describe(ctx, eventlogdomain.Event{Owner: f.owner, Kind: eventlogdomain.EventQuestionAsked, ThreadID: ask.ThreadID, RefID: ask.QuestionID})
	if err != nil || info.Title != "Keep promo?" {
		t.Errorf("notification title %q: %v", info.Title, err)
	}
}

func TestDescribe(t *testing.T) {
	f := setup(t)
	show, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout redesign", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	ask, _ := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Keep promo?", Notify: "keep promo field visible?", Waiting: true, RetryID: "q1"})
	info, err := f.Library.Describe(ctx, eventlogdomain.Event{Owner: f.owner, Kind: eventlogdomain.EventQuestionAsked, ThreadID: ask.ThreadID, RefID: ask.QuestionID})
	if err != nil || info.Agent != library.AgentWho("claude-code") || info.Machine != "vm-03" || info.Title != "keep promo field visible?" || !info.Waiting {
		t.Fatalf("describe question %+v %v", info, err)
	}
	info, _ = f.Library.Describe(ctx, eventlogdomain.Event{Owner: f.owner, Kind: eventlogdomain.EventPostAdded, ThreadID: show.ThreadID, RefID: show.PostID})
	if !info.FirstPost || info.Title != "Checkout redesign" {
		t.Fatalf("describe post %+v", info)
	}
}

func TestStorageDownFailsClearly(t *testing.T) {
	f := setup(t)
	att := f.uiChange(t)
	f.Blobs.Down = true
	f.Clock.Advance(time.Second)
	if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r1", Attachments: []library.AttachmentInput{att}}); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("want unavailable, got %v", err)
	}
}

func TestTemplateImagePreviewsAreRecorded(t *testing.T) {
	f := setup(t)
	preview := f.UploadAs(t, f.a, "p.webp", media.TypeWebP, []byte("preview"))
	after := f.UploadAs(t, f.a, "after.webp", media.TypeWebP, []byte("after"))
	after.PreviewSHA256 = preview.SHA256
	data, _ := json.Marshal(map[string]any{"summary": "x", "after": map[string]any{"file": after}})
	if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r1", Attachments: []library.AttachmentInput{{Template: "ui-change", Data: data}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Files.DownloadURL(ctx, f.owner, preview.SHA256, ""); err != nil {
		t.Fatalf("the preview of a template image must be downloadable: %v", err)
	}
	missing := after
	missing.PreviewSHA256 = strings.Repeat("e", 64)
	data, _ = json.Marshal(map[string]any{"summary": "x", "after": map[string]any{"file": missing}})
	if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r2", Attachments: []library.AttachmentInput{{Template: "ui-change", Data: data}}}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a missing preview must be refused: %v", err)
	}
}

func TestAckSpecificReplies(t *testing.T) {
	f := setup(t)
	ask, _ := f.Library.Ask(ctx, f.a, library.AskInput{Title: "T", Text: "q?", Choices: []string{"a", "b"}, RetryID: "q1"})
	out, _ := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Choice: "a"})
	show, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if _, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: show.PostID, Kind: librarydomain.ReplyNote, Text: "later note"}); err != nil {
		t.Fatal(err)
	}
	_, other := f.Session(t, f.mk, "session-other")
	if err := f.Library.AckReplies(ctx, other, 0, []string{out.ReplyID}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("another session acknowledged the reply: %v", err)
	}
	sub := f.Bus.Subscribe(10)
	defer sub.Close()
	if err := f.Library.AckReplies(ctx, f.a, 0, []string{out.ReplyID}); err != nil {
		t.Fatal(err)
	}
	if ev := <-sub.C; ev.Kind != eventlogdomain.EventReplyDelivered || ev.ThreadID != ask.ThreadID {
		t.Fatalf("the delivery event must name the thread, so the app shows it at once: %+v", ev)
	}
	if err := f.Library.AckReplies(ctx, f.a, 0, []string{out.ReplyID}); err != nil {
		t.Fatal("acknowledging twice is fine")
	}
	resp, _ := f.Library.Responses(ctx, f.a)
	if len(resp.Items) != 1 || resp.Items[0].Text != "later note" {
		t.Fatalf("only the unacknowledged note should remain: %+v", resp.Items)
	}
	if err := f.Library.AckReplies(ctx, f.a, 0, make([]string, 2001)); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("too many ids accepted")
	}
}

// Over 200 replies fit in one acknowledgement, and one that is gone leaves all
// of them unread.
func TestAckManyRepliesIsAllOrNone(t *testing.T) {
	const many = 201
	f := setup(t)
	show, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	mustOK(t, err)
	ids := make([]string, many)
	for i := range ids {
		rep, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: show.PostID, Kind: librarydomain.ReplyNote, Text: fmt.Sprintf("note %d", i)})
		mustOK(t, err)
		ids[i] = rep.ReplyID
	}
	if err := f.Library.AckReplies(ctx, f.a, 0, append(slices.Clone(ids), "r_gone")); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("an acknowledgement with a reply that is gone: %v", err)
	}
	if resp, err := f.Library.Responses(ctx, f.a); err != nil || len(resp.Items) == 0 || resp.Items[0].ID != ids[0] {
		t.Fatalf("the first reply is marked as read: %+v %v", resp.Items, err)
	}
	mustOK(t, f.Library.AckReplies(ctx, f.a, 0, ids))
	if resp, err := f.Library.Responses(ctx, f.a); err != nil || len(resp.Items) != 0 {
		t.Fatalf("still unread: %+v %v", resp.Items, err)
	}
}
